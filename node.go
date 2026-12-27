package mitsuami

import (
	"slices"
	"unsafe"

	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

// Node is a node of the tree: a widget or a window. Every kind's type is one,
// and so is a type of the app's that embeds one.
type Node interface {
	// Base is what every kind has.
	Base() *NodeBase
}

// NodeBase is what every kind of node has. Each kind's type embeds it.
type NodeBase struct {
	handle   mimi.Node
	kind     mimi.NodeKind
	self     Node // The kind's own type, which has this in it.
	handlers map[mimi.StructureType][]*handler
	events   map[mimi.StructureType]*signal[*mimi.EventDataBaseHeader] // Extensions'.
	menus    *menus
	rows     rowsView // A list's, table's or tree's.
	draw     func(*Canvas, Size)
	tweak    func(native uintptr)
	tweaking mimi.UserData
	content  *Container // A scroll view's.
	sections []SidebarSection
	dead     bool
}

type handler struct{ call any }

// Base is the node's base: itself.
func (n *NodeBase) Base() *NodeBase { return n }

// Handle is the C API's node, for package mimi's calls.
func (n *NodeBase) Handle() mimi.Node { return n.handle }

// Destroyed says whether it's gone: every call on it panics then. It's so as
// soon as what it's in is destroyed, before OnDestroyed's handlers hear it.
func (n *NodeBase) Destroyed() bool {
	if n.dead || n.handle == 0 || !Running() {
		return true
	}
	verify()
	return !mimi.IsNodeValid(n.handle).Bool()
}

// create makes the node of a kind that mimiCreateNode makes.
func (n *NodeBase) create(self Node, kind mimi.NodeKind, text string) {
	instance := verify()
	var c mimi.Arena
	defer c.Free()
	var handle mimi.Node
	check(mimi.CreateNode(instance, &mimi.NodeCreateInfo{
		Type: mimi.TypeNodeCreateInfo, Kind: kind, Text: optional(&c, text),
	}, &handle), "mimiCreateNode")
	n.made(self, kind, handle)
}

func (n *NodeBase) made(self Node, kind mimi.NodeKind, handle mimi.Node) {
	n.self, n.kind, n.handle = self, kind, handle
	current.nodes[handle] = n
}

// Adopt gives the node with a handle: the one there is, or for one the library
// or an extension made, a new one of its kind's type. nil for no handle.
func Adopt(handle mimi.Node) Node {
	if handle == 0 {
		return nil
	}
	verify()
	if n := current.nodes[handle]; n != nil {
		return n.self
	}
	var kind mimi.NodeKind
	check(mimi.GetNodeKind(handle, &kind), "mimiGetNodeKind")
	node := newOfKind(kind)
	node.Base().made(node, kind, handle)
	return node
}

func handleOf(node Node) mimi.Node {
	if node == nil {
		return 0
	}
	return node.Base().handle
}

// gone is its NODE_DESTROYED: the last heard of it.
func (n *NodeBase) gone() {
	n.emit(mimi.TypeEventDataNodeDestroyed)
	delete(current.nodes, n.handle)
	n.dead = true
	n.menus.forget()
	n.handlers, n.events, n.menus, n.draw, n.tweak, n.sections = nil, nil, nil, nil, nil, nil
	if n.tweaking != 0 {
		unlisten(n.tweaking)
		n.tweaking = 0
	}
}

// ── Handlers ────────────────────────────────────────────────────────────────

// on adds a handler for an event. enabler is the property that has the node
// send it (0: it does by itself), on while there's a handler.
func (n *NodeBase) on(event mimi.StructureType, enabler mimi.BoolProperty, f any) (remove func()) {
	verify()
	if enabler != 0 && len(n.handlers[event]) == 0 {
		check(mimi.SetBoolProperty(n.handle, enabler, mimi.True), "mimiSetBoolProperty")
	}
	h := &handler{f}
	if n.handlers == nil {
		n.handlers = map[mimi.StructureType][]*handler{}
	}
	// A new list each time, so an event goes to those there as it came.
	old := n.handlers[event]
	n.handlers[event] = append(slices.Clip(old), h)
	return func() {
		before := len(n.handlers[event])
		if before == 0 {
			return
		}
		n.handlers[event] = without(n.handlers[event], h)
		if enabler != 0 && before == 1 && len(n.handlers[event]) == 0 && !n.Destroyed() {
			check(mimi.SetBoolProperty(n.handle, enabler, mimi.False), "mimiSetBoolProperty")
		}
	}
}

func (n *NodeBase) emit(event mimi.StructureType) {
	for _, h := range n.handlers[event] {
		h.call.(func())()
	}
}

// OnDestroyed: it's gone, with its parent, its window or by Destroy. Its
// properties can't be read any more.
//
// It adds a handler, and gives what takes it away again.
func (n *NodeBase) OnDestroyed(handler func()) (remove func()) {
	return n.on(mimi.TypeEventDataNodeDestroyed, 0, handler)
}

// dispatchByHand gives the events that need more than their handlers.
func (n *NodeBase) dispatchByHand(event *mimi.EventDataBaseHeader) {
	switch event.Type {
	case mimi.TypeEventDataKeyPressed:
		e := (*mimi.EventDataKeyPressed)(unsafe.Pointer(event))
		handlers := n.handlers[event.Type]
		if len(handlers) == 0 {
			return
		}
		if keys := n.keys(); int(e.Index) < len(keys) {
			for _, h := range handlers {
				h.call.(func(Shortcut))(keys[e.Index])
			}
		}
	case mimi.TypeEventDataFilesDropped:
		e := (*mimi.EventDataFilesDropped)(unsafe.Pointer(event))
		paths := mimi.GoStrings(e.Paths, e.PathCount)
		for _, h := range n.handlers[event.Type] {
			h.call.(func([]string))(paths)
		}
	case mimi.TypeEventDataFileDropHoverChanged:
		e := (*mimi.EventDataFileDropHoverChanged)(unsafe.Pointer(event))
		hovering := e.Hovering.Bool()
		for _, h := range n.handlers[event.Type] {
			h.call.(func(bool))(hovering)
		}
	case mimi.TypeEventDataMenuItemChosen:
		e := (*mimi.EventDataMenuItemChosen)(unsafe.Pointer(event))
		if n.menus != nil {
			n.menus.choose(MenuTarget(e.Menu), e.ItemId)
		}
	case mimi.TypeEventDataMenuOpening:
		e := (*mimi.EventDataMenuOpening)(unsafe.Pointer(event))
		n.menuOpening(MenuTarget(e.Menu))
	default:
		if n.rows != nil {
			n.rows.rowEvent(event)
		}
	}
}

// ── The tree ────────────────────────────────────────────────────────────────

func handles(nodes []Node) []mimi.Node {
	out := make([]mimi.Node, len(nodes))
	for i, node := range nodes {
		if out[i] = handleOf(node); out[i] == 0 {
			panic("mitsuami: a nil node among the children")
		}
	}
	return out
}

func pointer[T any](list []T) *T {
	if len(list) == 0 {
		return nil
	}
	return &list[0]
}

// host is the node that takes its children: a scroll view's content.
func (n *NodeBase) host() mimi.Node {
	if n.content != nil {
		return n.content.handle
	}
	return n.handle
}

func (n *NodeBase) addChildren(children []Node) {
	if len(children) == 0 {
		return
	}
	list := handles(children)
	check(mimi.AppendChildren(n.host(), uint32(len(list)), pointer(list)), "mimiAppendChildren")
}

func (n *NodeBase) setChildren(children []Node) {
	list := handles(children)
	check(mimi.SetChildren(n.host(), uint32(len(list)), pointer(list)), "mimiSetChildren")
}

func (n *NodeBase) clearChildren() {
	old := n.children()
	n.setChildren(nil) // At once, then each goes on its own.
	for _, child := range old {
		child.Base().Destroy()
	}
}

func (n *NodeBase) insertChild(index int, child Node) {
	list := handles([]Node{child})
	check(mimi.InsertChild(n.host(), list[0], uint32(index)), "mimiInsertChild")
}

func (n *NodeBase) children() []Node {
	list := twoCall("mimiEnumerateChildren", func(capacity uint32, count *uint32, p *mimi.Node) mimi.Result {
		return mimi.EnumerateChildren(n.host(), capacity, count, p)
	})
	out := make([]Node, len(list))
	for i, handle := range list {
		out[i] = Adopt(handle)
	}
	return out
}

// Parent is the node it's in, or nil. A list's row has none while it's built.
func (n *NodeBase) Parent() Node {
	var parent mimi.Node
	check(mimi.GetParent(n.handle, &parent), "mimiGetParent")
	return Adopt(parent)
}

// Window is the window it's in, or nil.
func (n *NodeBase) Window() *Window {
	for node := n.self; node != nil; node = node.Base().Parent() {
		if w, ok := node.(*Window); ok {
			return w
		}
	}
	return nil
}

// Detach takes it out of its parent, to put it somewhere else later. It's in no
// tree then, and lives until Destroy or the app's end.
func (n *NodeBase) Detach() { check(mimi.DetachNode(n.handle), "mimiDetachNode") }

// Destroy ends it, with all that's in it. Destroying a node that's gone does
// nothing.
func (n *NodeBase) Destroy() {
	if n.Destroyed() {
		return
	}
	check(mimi.DestroyNode(n.handle), "mimiDestroyNode")
}

// With sets a node up where it's made, and gives it back:
//
//	mitsuami.NewRow(
//		mitsuami.With(mitsuami.NewTextInput(""), func(t *mitsuami.TextInput) { t.SetGrow(1) }),
//		mitsuami.NewButton("Go"),
//	)
func With[N Node](node N, set func(N)) N {
	set(node)
	return node
}

// Lay lays a node out where it's made, and gives it back:
//
//	mitsuami.Lay(mitsuami.NewRow(label, field), mitsuami.Layout{Gap: mitsuami.SpacingMd})
func Lay[N Node](node N, layout Layout) N {
	node.Base().SetLayout(layout)
	return node
}

// ── Properties ──────────────────────────────────────────────────────────────

// twoCall is the C API's idiom for what it gives a buffer of: once for how much
// there is, and again for it.
func twoCall[T any](function string, call func(capacity uint32, count *uint32, buffer *T) mimi.Result) []T {
	var count uint32
	check(call(0, &count, nil), function)
	if count == 0 {
		return nil
	}
	buffer := make([]T, count)
	check(call(count, &count, &buffer[0]), function)
	return buffer[:count]
}

func twoCallString(function string, call func(capacity uint32, count *uint32, buffer *byte) mimi.Result) string {
	return textOf(twoCall(function, call))
}

// textOf is a buffer's string, without its NUL.
func textOf(buffer []byte) string {
	for i, b := range buffer {
		if b == 0 {
			return string(buffer[:i])
		}
	}
	return string(buffer)
}

// first is a property's value, where whether it was set doesn't matter.
func first[T any](value T, _ bool) T { return value }

func (n *NodeBase) getText(p mimi.TextProperty) string {
	return twoCallString("mimiGetTextProperty", func(capacity uint32, count *uint32, b *byte) mimi.Result {
		return mimi.GetTextProperty(n.handle, p, capacity, count, b)
	})
}

// A set of what's there already is left out: some platforms reset a control's
// state (a field's caret) on any.
func (n *NodeBase) setText(p mimi.TextProperty, value string) {
	if n.getText(p) == value {
		return
	}
	var c mimi.Arena
	defer c.Free()
	check(mimi.SetTextProperty(n.handle, p, c.String(value)), "mimiSetTextProperty")
}

// setPath is setText for a path.
func (n *NodeBase) setPath(p mimi.TextProperty, value string) {
	mustNotNUL("mimiSetTextProperty", value)
	n.setText(p, value)
}

func (n *NodeBase) getBool(p mimi.BoolProperty) (bool, bool) {
	var set, value mimi.Bool32
	check(mimi.GetBoolProperty(n.handle, p, &set, &value), "mimiGetBoolProperty")
	return value.Bool(), set.Bool()
}

func (n *NodeBase) setBool(p mimi.BoolProperty, value bool) {
	if old, set := n.getBool(p); !set || old != value {
		check(mimi.SetBoolProperty(n.handle, p, mimi.FromBool(value)), "mimiSetBoolProperty")
	}
}

func (n *NodeBase) getNumber(p mimi.NumberProperty) (float64, bool) {
	var set mimi.Bool32
	var value float64
	check(mimi.GetNumberProperty(n.handle, p, &set, &value), "mimiGetNumberProperty")
	return value, set.Bool()
}

func (n *NodeBase) setNumber(p mimi.NumberProperty, value float64) {
	if old, set := n.getNumber(p); !set || old != value {
		check(mimi.SetNumberProperty(n.handle, p, value), "mimiSetNumberProperty")
	}
}

func getEnum[E ~int32](n *NodeBase, p mimi.EnumProperty) (E, bool) {
	var set mimi.Bool32
	var value int32
	check(mimi.GetEnumProperty(n.handle, p, &set, &value), "mimiGetEnumProperty")
	return E(value), set.Bool()
}

func setEnum[E ~int32](n *NodeBase, p mimi.EnumProperty, value E) {
	if old, set := getEnum[E](n, p); !set || old != value {
		check(mimi.SetEnumProperty(n.handle, p, int32(value)), "mimiSetEnumProperty")
	}
}

func (n *NodeBase) getColor(p mimi.ColorProperty) (Color, bool) {
	var set mimi.Bool32
	var value mimi.Color
	check(mimi.GetColorProperty(n.handle, p, &set, &value), "mimiGetColorProperty")
	return colorFrom(value), set.Bool()
}

func (n *NodeBase) setColor(p mimi.ColorProperty, value Colorer) {
	check(mimi.SetColorProperty(n.handle, p, value.Color().c()), "mimiSetColorProperty")
}

func (n *NodeBase) getStrings(p mimi.StringsProperty) []string {
	var count, size uint32
	check(mimi.GetStringsProperty(n.handle, p, 0, &count, 0, &size, nil), "mimiGetStringsProperty")
	out := make([]string, count)
	for i := range out {
		out[i] = twoCallString("mimiGetStringsProperty", func(capacity uint32, size *uint32, b *byte) mimi.Result {
			return mimi.GetStringsProperty(n.handle, p, uint32(i), &count, capacity, size, b)
		})
	}
	return out
}

func (n *NodeBase) setStrings(p mimi.StringsProperty, values []string) {
	var c mimi.Arena
	defer c.Free()
	check(mimi.SetStringsProperty(n.handle, p, uint32(len(values)), c.Strings(values)), "mimiSetStringsProperty")
}

func (n *NodeBase) getIndex(p mimi.IndexProperty) (int, bool) {
	var set mimi.Bool32
	var index int32
	check(mimi.GetIndexProperty(n.handle, p, &set, &index), "mimiGetIndexProperty")
	return int(index), set.Bool()
}

//nolint:unparam // The registry has one such property so far: the generator names it.
func (n *NodeBase) setIndex(p mimi.IndexProperty, index int) {
	if old, set := n.getIndex(p); !set || old != index {
		check(mimi.SetIndexProperty(n.handle, p, int32(index)), "mimiSetIndexProperty")
	}
}

// ── Layout ──────────────────────────────────────────────────────────────────

func (n *NodeBase) layout() mimi.LayoutInfo {
	info := mimi.LayoutInfo{Type: mimi.TypeLayoutInfo}
	check(mimi.GetLayout(n.handle, &info), "mimiGetLayout")
	return info
}

func (n *NodeBase) setLayout(info mimi.LayoutInfo) {
	info.Type, info.Next = mimi.TypeLayoutInfo, nil
	check(mimi.SetLayout(n.handle, &info), "mimiSetLayout")
}

func (n *NodeBase) gridTracks(axis mimi.LayoutFlags) []Track {
	tracks := twoCall("mimiGetGridTracks", func(capacity uint32, count *uint32, p *mimi.Track) mimi.Result {
		return mimi.GetGridTracks(n.handle, axis, capacity, count, p)
	})
	out := make([]Track, len(tracks))
	for i, t := range tracks {
		out[i] = Track{lengthFrom(t.Min), lengthFrom(t.Max)}
	}
	return out
}
