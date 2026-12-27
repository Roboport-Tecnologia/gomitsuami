package generator

// features are methods written here whose types are the registry's: each goes
// on the types of the kinds its call takes (kinds on its node parameter), so a
// method is only where the library would take the call.
var features = []struct{ command, code string }{
	{"mimiAppendChildren", `
// Add puts nodes last in this one, from wherever they were.
func (n $T) Add(children ...Node) { n.addChildren(children) }

// Children is its children, in order.
func (n $T) Children() []Node { return n.children() }
`},
	{"mimiSetChildren", `
// SetChildren gives it exactly these children, in order, from wherever they
// were. Those it had that aren't among them are in no tree then, as
// [NodeBase.Detach] leaves them.
func (n $T) SetChildren(children ...Node) { n.setChildren(children) }

// Clear destroys every child.
func (n $T) Clear() { n.clearChildren() }
`},
	{"mimiInsertChild", `
// Insert puts a node at an index among this one's children.
func (n $T) Insert(index int, child Node) { n.insertChild(index, child) }
`},
	{"mimiGetNodeFrame", `
// Frame is where it was laid out, in points from its parent's top left, as of the
// last layout: in a scroll view from its content's, in a tab view from its page's.
// [NodeBase.VisibleRect] is in its window's coordinates.
func (n $T) Frame() Rect {
	var r mimi.Rect2Df
	check(mimi.GetNodeFrame(n.handle, &r), "mimiGetNodeFrame")
	return rectFrom(r)
}
`},
	{"mimiGetVisibleRect", `
// VisibleRect is the part of it that shows, in its window's coordinates.
func (n $T) VisibleRect() Rect {
	var r mimi.Rect2Df
	check(mimi.GetVisibleRect(n.handle, &r), "mimiGetVisibleRect")
	return rectFrom(r)
}
`},
	{"mimiSetNodeDebugName", `
// SetDebugName names it for the library's messages, which then say which node
// they're about.
func (n $T) SetDebugName(name string) {
	var c mimi.Arena
	defer c.Free()
	check(mimi.SetNodeDebugName(n.handle, c.String(name)), "mimiSetNodeDebugName")
}
`},
	{"mimiSetA11yRole", `
// A11yRole is what it is to assistive technology.
func (n $T) A11yRole() A11yRole {
	var role mimi.A11yRole
	check(mimi.GetA11yRole(n.handle, &role), "mimiGetA11yRole")
	return A11yRole(role)
}

// SetA11yRole says what it is to assistive technology, for a control made of
// others.
func (n $T) SetA11yRole(role A11yRole) {
	check(mimi.SetA11yRole(n.handle, mimi.A11yRole(role)), "mimiSetA11yRole")
}
`},
	{"mimiSetA11yLabelledBy", `
// LabelledBy is the node whose text names this one to assistive technology, or
// nil.
func (n $T) LabelledBy() Node {
	var label mimi.Node
	check(mimi.GetA11yLabelledBy(n.handle, &label), "mimiGetA11yLabelledBy")
	return Adopt(label)
}

// SetLabelledBy names it to assistive technology by another node's text, or
// with nil by its own.
func (n $T) SetLabelledBy(label Node) {
	check(mimi.SetA11yLabelledBy(n.handle, handleOf(label)), "mimiSetA11yLabelledBy")
}
`},
	{"mimiSetTabIndex", `
// SetTabIndex gives it a place ahead in the Tab order, lowest first; -1 is in
// the tree's order.
func (n $T) SetTabIndex(index int) {
	check(mimi.SetTabIndex(n.handle, int32(index)), "mimiSetTabIndex")
}
`},
	{"mimiFocusNode", `
// Focus gives it the keyboard focus, at the end of the turn.
func (n $T) Focus() { check(mimi.FocusNode(n.handle), "mimiFocusNode") }
`},
	{"mimiSelectText", `
// SelectText focuses a text field and selects its text from start to end, in
// characters as people see them ([CountGraphemes]).
func (n $T) SelectText(start, end int) {
	check(mimi.SelectText(n.handle, uint32(start), uint32(end)), "mimiSelectText")
}
`},
	{"mimiScrollIntoView", `
// ScrollIntoView scrolls what holds it just enough to show it.
func (n $T) ScrollIntoView() { check(mimi.ScrollIntoView(n.handle), "mimiScrollIntoView") }
`},
	{"mimiSetNumberRange", `
// Range is its least and most value, and its step (0: the platform's).
func (n $T) Range() (least, most, step float64) {
	check(mimi.GetNumberRange(n.handle, nil, &least, &most, &step), "mimiGetNumberRange")
	return least, most, step
}

// SetRange sets its least and most value, and its step (0: the platform's). Set
// it before the value, which it clamps.
func (n $T) SetRange(least, most, step float64) {
	check(mimi.SetNumberRange(n.handle, least, most, step), "mimiSetNumberRange")
}
`},
	{"mimiScrollTo", `
// ScrollTo scrolls to an offset of its content, in points.
func (n $T) ScrollTo(offset Point) { check(mimi.ScrollTo(n.handle, offset.c()), "mimiScrollTo") }
`},
	{"mimiGetScrollOffset", `
// ScrollOffset is how far it's scrolled, in points.
func (n $T) ScrollOffset() Point {
	var offset mimi.Offset2Df
	check(mimi.GetScrollOffset(n.handle, &offset), "mimiGetScrollOffset")
	return pointFrom(offset)
}
`},
	{"mimiGetFocusedNode", `
// FocusedNode is the control with the keyboard focus in it, or nil.
func (n $T) FocusedNode() Node {
	var focused mimi.Node
	check(mimi.GetFocusedNode(n.handle, &focused), "mimiGetFocusedNode")
	return Adopt(focused)
}
`},
	{"mimiSetSuggestions", `
// Suggestions is what it suggests for its text.
func (n $T) Suggestions() []Suggestion { return n.suggestions() }

// SetSuggestions says what it suggests for its text.
func (n $T) SetSuggestions(suggestions ...Suggestion) { n.setSuggestions(suggestions) }
`},
	{"mimiSetImagePixels", `
// SetPixels shows pixels, which are copied.
func (n $T) SetPixels(pixels Pixels) {
	pixels.with(func(c *mimi.ImagePixels) {
		check(mimi.SetImagePixels(n.handle, c), "mimiSetImagePixels")
	})
}
`},
	{"mimiSetCursorImage", `
// SetCursorImage shows an image of the app's as the cursor over it. The hotspot
// is the point that points, in points from its top left.
func (n $T) SetCursorImage(pixels Pixels, hotspot Point) {
	pixels.with(func(c *mimi.ImagePixels) {
		check(mimi.SetCursorImage(n.handle, c, hotspot.c()), "mimiSetCursorImage")
	})
}
`},
	{"mimiSetVectorIcon", `
// SetVectorIcon shows SVG path data as its icon, in the text's colour. The view
// box is the path's own.
func (n $T) SetVectorIcon(pathData string, viewBox Rect) {
	var c mimi.Arena
	defer c.Free()
	box := viewBox.c()
	check(mimi.SetVectorIcon(n.handle, c.String(pathData), &box), "mimiSetVectorIcon")
}
`},
	{"mimiAcquireSurface", `
// Acquire takes its native surface, once it's ready ([GPUSurface.OnReady]), for
// a renderer of the app's choice. Release it once what was made on it is gone.
// Its platform's surface extension must be enabled: see [SurfaceExtensions].
//
// Its size may still be 0 by 0 then, as on WinUI: draw once OnResized, or
// [NativeSurface.Size], gives one.
func (n $T) Acquire() (*NativeSurface, error) { return acquireSurface(n.handle) }
`},
	{"mimiSetTextCursor", `
// SetTextCursor says where its caret is, in points from its top left, so that an
// input method's candidates open by it; nil is nowhere.
func (n $T) SetTextCursor(rect *Rect) {
	if rect == nil {
		check(mimi.SetTextCursor(n.handle, nil), "mimiSetTextCursor")
		return
	}
	r := rect.c()
	check(mimi.SetTextCursor(n.handle, &r), "mimiSetTextCursor")
}
`},
	{"mimiGetWindowSize", `
// ContentSize is its content's size, in points.
func (n $T) ContentSize() Size {
	var size mimi.Extent2Df
	check(mimi.GetWindowSize(n.handle, &size), "mimiGetWindowSize")
	return sizeFrom(size)
}
`},
	{"mimiSetWindowSize", `
// SetContentSize sets [Window.ContentSize].
func (n $T) SetContentSize(size Size) {
	check(mimi.SetWindowSize(n.handle, size.c()), "mimiSetWindowSize")
}
`},
	{"mimiSetWindowMinSize", `
// SetMinSize sets the least size the user can resize its content to.
func (n $T) SetMinSize(size Size) {
	check(mimi.SetWindowMinSize(n.handle, size.c()), "mimiSetWindowMinSize")
}
`},
	{"mimiGetWindowFrame", `
// RestoredFrame is the frame to restore it to: keep it, for
// [Window.RestoreFrame] later. hasPosition is false where the platform can't
// say where it is.
func (n $T) RestoredFrame() (frame Rect, hasPosition bool) {
	var rect mimi.Rect2Df
	var has mimi.Bool32
	check(mimi.GetWindowFrame(n.handle, &rect, &has), "mimiGetWindowFrame")
	return rectFrom(rect), has.Bool()
}
`},
	{"mimiSetWindowFrame", `
// RestoreFrame puts it where a frame [Window.RestoredFrame] gave says.
func (n $T) RestoreFrame(frame Rect, hasPosition bool) {
	check(mimi.SetWindowFrame(n.handle, frame.c(), mimi.FromBool(hasPosition)), "mimiSetWindowFrame")
}
`},
	{"mimiPresentWindow", `
// Present brings it forward and makes it the active window.
func (n $T) Present() { check(mimi.PresentWindow(n.handle), "mimiPresentWindow") }
`},
	{"mimiCenterWindow", `
// Center centres it on its screen.
func (n $T) Center() { check(mimi.CenterWindow(n.handle), "mimiCenterWindow") }
`},
	{"mimiSetWindowModal", `
// SetModal makes it modal, before it shows: blocking its owner, or the app. The
// owner may be nil.
func (n $T) SetModal(owner *Window, modality Modality) {
	var handle mimi.Node
	if owner != nil {
		handle = owner.handle
	}
	check(mimi.SetWindowModal(n.handle, handle, mimi.Modality(modality)), "mimiSetWindowModal")
}
`},
	{"mimiCaptureWindow", `
// Capture writes its content, as the platform draws it offscreen, to a PNG at
// path, for tests and tools.
func (n $T) Capture(path string) *Request[struct{}] { return captureWindow(n.handle, path) }
`},
	{"mimiSetKeys", `
// Keys is the keys it takes.
func (n $T) Keys() []Shortcut { return n.keys() }

// SetKeys says the keys it takes while it or something in it has the focus and
// the focused control doesn't use them. Each pressed calls OnKeyPressed's
// handlers.
func (n $T) SetKeys(keys ...Shortcut) { n.setKeys(keys) }

// OnKeyPressed: one of its keys was pressed.
//
// It adds a handler, and gives what takes it away again.
func (n $T) OnKeyPressed(handler func(key Shortcut)) (remove func()) {
	return n.on(mimi.TypeEventDataKeyPressed, 0, handler)
}
`},
	{"mimiSetFileDrop", `
// AcceptFiles takes files dropped on it from the file manager: those with one of
// the extensions (without the dot), any file with [FileDropAnyFile], folders
// with [FileDropFolders].
func (n $T) AcceptFiles(flags FileDropFlags, extensions ...string) { n.acceptFiles(flags, extensions) }

// RefuseFiles stops taking dropped files.
func (n $T) RefuseFiles() { check(mimi.SetFileDrop(n.handle, nil), "mimiSetFileDrop") }

// OnFilesDropped: files were dropped on it.
//
// It adds a handler, and gives what takes it away again.
func (n $T) OnFilesDropped(handler func(paths []string)) (remove func()) {
	return n.on(mimi.TypeEventDataFilesDropped, 0, handler)
}

// OnFileDropHoverChanged: files it takes are dragged over it, or left.
//
// It adds a handler, and gives what takes it away again.
func (n $T) OnFileDropHoverChanged(handler func(hovering bool)) (remove func()) {
	return n.on(mimi.TypeEventDataFileDropHoverChanged, 0, handler)
}
`},
	{"mimiSetDrawnSize", `
// SetNaturalSize changes its natural size, as what it shows changed.
func (n $T) SetNaturalSize(size Size) {
	check(mimi.SetDrawnSize(n.handle, size.c()), "mimiSetDrawnSize")
}
`},
	{"mimiRedraw", `
// Redraw has it drawn again before the next frame, as what it shows changed.
func (n $T) Redraw() { check(mimi.Redraw(n.handle), "mimiRedraw") }
`},
	{"mimiSetSidebarSections", `
// SetSections gives it its items, in sections. SelectedIndex counts the items
// across sections.
func (n $T) SetSections(sections ...SidebarSection) { n.setSections(sections) }
`},
}

// featureDocs is what the calls the docs name are here.
var featureDocs = map[string]string{
	"mimiSetMenuBar": "SetMenuBar", "mimiSetTray": "SetTray", "mimiShowAlert": "ShowAlert",
	"mimiSetLocales": "SetLocales", "mimiSetLanguage": "SetLanguage", "mimiTranslate": "Translate",
	"mimiGetPlatformMetrics": "GetPlatformMetrics", "mimiCountGraphemes": "CountGraphemes",
	"mimiRunInstance": "Run", "mimiCreateInstance": "Run", "mimiRequestExit": "Exit",
}
