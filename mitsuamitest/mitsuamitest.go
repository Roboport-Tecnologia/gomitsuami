// Package mitsuamitest drives an app in a test as its user would, through the
// platform's accessibility and input (mitsuami's extension MIMI_ROP_testing).
//
//	func TestMain(m *testing.M) { mitsuamitest.Main(m) }
//
//	func TestCounts(t *testing.T) {
//		mitsuamitest.Run(t, mitsuamitest.Options{}, build, func(ui *mitsuamitest.UI) {
//			ui.Find(mitsuamitest.Text("Click me")).Activate()
//			ui.Find(mitsuamitest.Text("Clicked 1 times"))
//		})
//	}
//
// The app has the main goroutine and the test its own: what a test does with
// nodes itself goes in [UI.Do]. Finding waits: a [UI.Find] goes on until there's
// one such node, so a test needs no sleeps. A test that fails in any call here
// ends there.
//
// It needs a display. On Linux, run tests on a private one so that no window
// opens on the desktop: GDK_BACKEND=broadway with gtk4-broadwayd for GTK, and
// QT_QPA_PLATFORM=offscreen for Kirigami.
package mitsuamitest

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Roboport-Tecnologia/gomitsuami"
	"github.com/Roboport-Tecnologia/gomitsuami/internal/bridge"
	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

var apps = make(chan func())

// Main is a test package's TestMain: it keeps the main goroutine for the tests'
// apps, and runs the tests on another.
func Main(m *testing.M) {
	done := make(chan int)
	go func() { done <- m.Run() }()
	for {
		select {
		case run := <-apps:
			run()
		case code := <-done:
			os.Exit(code)
		}
	}
}

// Options is how [Run] runs a test's app.
type Options struct {
	// App is the app's own. An empty ID and Name are filled in, and the testing
	// extension enabled.
	App mitsuami.App
	// Scripted has the test answer for the platform's services, in place of its
	// dialogs, clipboard, notifications, menu bar and tray: see [UI.Request].
	Scripted bool
	// Timeout is how long finding waits; 0 is 5 seconds.
	Timeout time.Duration
}

// UI is a test's app.
type UI struct {
	t       testing.TB
	timeout time.Duration
	ended   chan struct{} // Closed once Run returned, with err set.
	err     error
}

// Run runs an app through a test: build makes its windows on the app's
// goroutine, then test drives it, then the app ends. A panic in a handler, or an
// app that can't start, fails the test.
func Run(t testing.TB, options Options, build func(), test func(ui *UI)) {
	t.Helper()
	ui := start(t, options, build)
	defer func() {
		t.Helper()
		_ = mitsuami.Do(mitsuami.Exit) // Ended already, there's no more to end.
		<-ui.ended
		if ui.err != nil && !t.Failed() {
			t.Error(ui.err)
		}
	}()
	test(ui)
}

// start waits until the app is ready.
func start(t testing.TB, options Options, build func()) *UI {
	t.Helper()
	ready := make(chan struct{})
	ui := launch(t, options, func() {
		build()
		close(ready)
	})
	select {
	case <-ready:
	case <-ui.ended:
		if ui.err == nil {
			ui.err = errors.New("the app ended before it was ready")
		}
		t.Fatal(ui.err)
	}
	return ui
}

func launch(t testing.TB, options Options, build func()) *UI {
	t.Helper()
	app := options.App
	if app.ID == "" {
		app.ID = "com.example.Test"
	}
	if app.Name == "" {
		app.Name = "Test"
	}
	if !slices.Contains(app.Extensions, mimi.ROPTestingExtensionName) {
		app.Extensions = append(slices.Clone(app.Extensions), mimi.ROPTestingExtensionName)
	}
	if created := app.OnCreated; options.Scripted {
		app.OnCreated = func(instance mimi.Instance) {
			bridge.Check(mimi.UseScriptedServicesROP(instance), "mimiUseScriptedServicesROP")
			if created != nil {
				created(instance)
			}
		}
	}
	ui := &UI{t: t, timeout: options.Timeout, ended: make(chan struct{})}
	if ui.timeout == 0 {
		ui.timeout = 5 * time.Second
	}
	apps <- func() {
		defer close(ui.ended)
		defer func() {
			if r := recover(); r != nil {
				if err, ok := r.(error); ok {
					ui.err = err
				} else {
					ui.err = fmt.Errorf("%v", r)
				}
			}
		}()
		ui.err = mitsuami.Run(app, build)
	}
	return ui
}

// Do calls f on the app's goroutine, and waits for it. A panic in it fails the
// test.
func (ui *UI) Do(f func()) {
	ui.t.Helper()
	if err := ui.do(f); err != nil {
		ui.t.Fatal(err)
	}
}

// do gives what f panicked with, which doesn't end the app.
func (ui *UI) do(f func()) error {
	var failure error
	err := mitsuami.Do(func() {
		defer func() {
			switch r := recover().(type) {
			case nil:
			case error:
				failure = r
			default:
				failure = fmt.Errorf("%v", r)
			}
		}()
		f()
	})
	if err != nil {
		<-ui.ended
		if ui.err != nil {
			return ui.err
		}
		return err
	}
	return failure
}

// Until waits until done says true, on the app's goroutine: what it waits for is
// in the failure.
func (ui *UI) Until(what string, done func() bool) {
	ui.t.Helper()
	ui.wait(func() string {
		if done() {
			return ""
		}
		return "waited for " + what
	})
}

// wait asks again and again until there's nothing missing.
func (ui *UI) wait(missing func() string) {
	ui.t.Helper()
	deadline := time.Now().Add(ui.timeout)
	for pause := time.Millisecond; ; pause = min(2*pause, 50*time.Millisecond) {
		why := ""
		if err := ui.do(func() { why = missing() }); err != nil {
			ui.t.Fatal(err)
		}
		if why == "" {
			return
		}
		if time.Now().After(deadline) {
			ui.t.Fatalf("%s, for %v", why, ui.timeout)
		}
		time.Sleep(pause)
	}
}

// ── Finding ─────────────────────────────────────────────────────────────────

// Query says which node to find, as a screen reader would.
type Query struct {
	kind mimi.NodeQueryKindROP
	role mitsuami.A11yRole
	text string
}

// Text finds a text, a heading, a button, a checkbox or a switch by its text.
// Other controls are found by their [Label].
func Text(text string) Query { return Query{kind: mimi.NodeQueryKindTextROP, text: text} }

// Label finds a node by its accessible name.
func Label(label string) Query { return Query{kind: mimi.NodeQueryKindLabelROP, text: label} }

// TestID finds a node by the id SetTestID gave it, if assistive technology reads
// it: a container with no role of its own isn't one. [UI.Element] takes any node.
func TestID(id string) Query { return Query{kind: mimi.NodeQueryKindTestIdROP, text: id} }

// Role finds a node by its role and its accessible name; "" is any name.
func Role(role mitsuami.A11yRole, name string) Query {
	return Query{kind: mimi.NodeQueryKindRoleROP, role: role, text: name}
}

func (q Query) String() string {
	switch q.kind {
	case mimi.NodeQueryKindTextROP:
		return fmt.Sprintf("Text(%q)", q.text)
	case mimi.NodeQueryKindLabelROP:
		return fmt.Sprintf("Label(%q)", q.text)
	case mimi.NodeQueryKindTestIdROP:
		return fmt.Sprintf("TestID(%q)", q.text)
	}
	return fmt.Sprintf("Role(%v, %q)", q.role, q.text)
}

// Element is a node a test found.
type Element struct {
	ui    *UI
	node  mitsuami.Node
	query string
}

func windows() []mimi.Node {
	return list(func(capacity uint32, count *uint32, p *mimi.Node) mimi.Result {
		return mimi.EnumerateWindowsROP(mitsuami.Instance(), capacity, count, p)
	}, "mimiEnumerateWindowsROP")
}

func list[T any](call func(uint32, *uint32, *T) mimi.Result, function string) []T {
	var count uint32
	bridge.Check(call(0, &count, nil), function)
	if count == 0 {
		return nil
	}
	out := make([]T, count)
	bridge.Check(call(count, &count, &out[0]), function)
	return out[:count]
}

func text(call func(uint32, *uint32, *byte) mimi.Result, function string) string {
	s, result := mimi.ReadString(call)
	bridge.Check(result, function)
	return s
}

func find(q Query) []mimi.Node {
	var c mimi.Arena
	defer c.Free()
	query := mimi.NodeQueryROP{Type: mimi.TypeNodeQueryROP, Kind: q.kind, Role: mimi.A11yRole(q.role)}
	if q.text != "" {
		query.Text = c.String(q.text)
	}
	var out []mimi.Node
	for _, window := range windows() {
		out = append(out, list(func(capacity uint32, count *uint32, p *mimi.Node) mimi.Result {
			return mimi.QueryNodesROP(window, &query, capacity, count, p)
		}, "mimiQueryNodesROP")...)
	}
	return out
}

// Find waits until one node matches in the app's windows, and gives it.
func (ui *UI) Find(q Query) *Element {
	ui.t.Helper()
	e := &Element{ui: ui, query: q.String()}
	ui.wait(func() string {
		found := find(q)
		if len(found) == 1 {
			e.node = mitsuami.Adopt(found[0])
			return ""
		}
		return fmt.Sprintf("%d nodes are %v, not one", len(found), q)
	})
	return e
}

// Count waits until this many nodes match.
func (ui *UI) Count(q Query, want int) {
	ui.t.Helper()
	ui.wait(func() string {
		if n := len(find(q)); n != want {
			return fmt.Sprintf("%d nodes are %v, not %d", n, q, want)
		}
		return ""
	})
}

// Element is a node the test has, to act on as the user would.
func (ui *UI) Element(node mitsuami.Node) *Element {
	return &Element{ui: ui, node: node, query: fmt.Sprintf("%T", node)}
}

// Window waits for the window with a title.
func (ui *UI) Window(title string) *Element {
	ui.t.Helper()
	e := &Element{ui: ui, query: fmt.Sprintf("Window(%q)", title)}
	ui.wait(func() string {
		var titles []string
		for _, handle := range windows() {
			w, ok := mitsuami.Adopt(handle).(*mitsuami.Window)
			if ok && w.Title() == title {
				e.node = w
				return ""
			}
			if ok {
				titles = append(titles, w.Title())
			}
		}
		return fmt.Sprintf("no window is titled %q: there are %q", title, titles)
	})
	return e
}

// Node is the node itself, for [UI.Do].
func (e *Element) Node() mitsuami.Node { return e.node }

// ── Reading ─────────────────────────────────────────────────────────────────

// State is a node as assistive technology hears it.
type State struct {
	Flags mitsuami.A11yStateFlags
	Role  mitsuami.A11yRole
	Level int // A heading's or a tree row's.
	Frame mitsuami.Rect

	Name, Description, Value string
}

// Has says whether all these flags are set.
func (s State) Has(flags mitsuami.A11yStateFlags) bool { return s.Flags&flags == flags }

// State reads its state now.
func (e *Element) State() State {
	e.ui.t.Helper()
	var s State
	e.do(func(node mimi.Node) {
		c := mimi.A11yStateROP{Type: mimi.TypeA11yStateROP}
		bridge.Check(mimi.GetA11yStateROP(node, &c), "mimiGetA11yStateROP")
		s.Flags, s.Role, s.Level = mitsuami.A11yStateFlags(c.Flags), mitsuami.A11yRole(c.Role), int(c.Level)
		s.Frame = mitsuami.Rect{
			X: float64(c.Frame.Offset.X), Y: float64(c.Frame.Offset.Y),
			Width: float64(c.Frame.Extent.Width), Height: float64(c.Frame.Extent.Height),
		}
		for which, to := range map[mimi.A11yTextROP]*string{
			mimi.A11yTextNameROP: &s.Name, mimi.A11yTextDescriptionROP: &s.Description, mimi.A11yTextValueROP: &s.Value,
		} {
			*to = text(func(capacity uint32, count *uint32, b *byte) mimi.Result {
				return mimi.GetA11yTextROP(node, which, capacity, count, b)
			}, "mimiGetA11yTextROP")
		}
	})
	return s
}

// ── Acting ──────────────────────────────────────────────────────────────────

func (e *Element) do(f func(node mimi.Node)) {
	e.ui.t.Helper()
	if err := e.ui.do(func() { f(e.node.Base().Handle()) }); err != nil {
		e.ui.t.Fatalf("%s: %v", e.query, err)
	}
}

func (e *Element) act(action mimi.A11yActionROP, index int, value *string) {
	e.ui.t.Helper()
	e.do(func(node mimi.Node) {
		var c mimi.Arena
		defer c.Free()
		var v *byte
		if value != nil {
			v = c.String(*value)
		}
		bridge.Check(mimi.PerformA11yActionROP(node, action, uint32(index), v), "mimiPerformA11yActionROP")
	})
}

// Activate presses it as assistive technology does: a button, a row, a tab. A box
// that hears clicks takes [Element.Click].
func (e *Element) Activate() { e.ui.t.Helper(); e.act(mimi.A11yActionActivateROP, 0, nil) }

// Focus gives it the keyboard focus.
func (e *Element) Focus() { e.ui.t.Helper(); e.act(mimi.A11yActionFocusROP, 0, nil) }

// SetValue enters a value: a field's text, a number, an option by its title.
func (e *Element) SetValue(value string) {
	e.ui.t.Helper()
	e.act(mimi.A11yActionSetValueROP, 0, &value)
}

// Increment steps a value up.
func (e *Element) Increment() { e.ui.t.Helper(); e.act(mimi.A11yActionIncrementROP, 0, nil) }

// Decrement steps a value down.
func (e *Element) Decrement() { e.ui.t.Helper(); e.act(mimi.A11yActionDecrementROP, 0, nil) }

// ScrollIntoView scrolls to it.
func (e *Element) ScrollIntoView() { e.ui.t.Helper(); e.act(mimi.A11yActionScrollIntoViewROP, 0, nil) }

// Expand opens a tree's row.
func (e *Element) Expand() { e.ui.t.Helper(); e.act(mimi.A11yActionExpandROP, 0, nil) }

// Collapse closes a tree's row.
func (e *Element) Collapse() { e.ui.t.Helper(); e.act(mimi.A11yActionCollapseROP, 0, nil) }

// Select selects a row, in place of those that were.
func (e *Element) Select() { e.ui.t.Helper(); e.act(mimi.A11yActionSelectROP, 0, nil) }

// AddToSelection selects a row with those that are.
func (e *Element) AddToSelection() {
	e.ui.t.Helper()
	e.act(mimi.A11yActionAddToSelectionROP, 0, nil)
}

// PressHeader presses a table's column's header.
func (e *Element) PressHeader(column int) {
	e.ui.t.Helper()
	e.act(mimi.A11yActionPressHeaderROP, column, nil)
}

// CloseTab presses a document tab's cross.
func (e *Element) CloseTab(index int) { e.ui.t.Helper(); e.act(mimi.A11yActionCloseTabROP, index, nil) }

// ChooseSuggestion chooses one of a search field's suggestions.
func (e *Element) ChooseSuggestion(index int) {
	e.ui.t.Helper()
	e.act(mimi.A11yActionChooseSuggestionROP, index, nil)
}

// ChooseMenuItem chooses an item of a menu button's or a split button's menu.
func (e *Element) ChooseMenuItem(title string) {
	e.ui.t.Helper()
	e.choose(mimi.A11yActionMenuItemROP, mimi.MenuTargetButtonMenu, "", title)
}

// ChooseContextMenuItem chooses an item of its context menu.
func (e *Element) ChooseContextMenuItem(title string) {
	e.ui.t.Helper()
	e.choose(mimi.A11yActionContextMenuItemROP, mimi.MenuTargetContextMenu, "", title)
}

// ChooseSidebarMenuItem chooses an item of the menu of one of a sidebar's items.
func (e *Element) ChooseSidebarMenuItem(item, title string) {
	e.ui.t.Helper()
	e.choose(mimi.A11yActionSidebarItemMenuItemROP, mimi.MenuTargetSidebarItem, item, title)
}

func (e *Element) choose(action mimi.A11yActionROP, target mimi.MenuTarget, item, title string) {
	e.ui.t.Helper()
	e.do(func(node mimi.Node) {
		id, ok := bridge.MenuItemID(node, target, item, title)
		if !ok {
			panic(fmt.Errorf("its menu has no item %q", title))
		}
		bridge.Check(mimi.PerformA11yActionROP(node, action, id, nil), "mimiPerformA11yActionROP")
	})
}

// PressKey presses a key as the keyboard does, at what has the focus in it.
func (e *Element) PressKey(key mitsuami.Shortcut) {
	e.ui.t.Helper()
	e.do(func(node mimi.Node) {
		bridge.Check(mimi.PressKeyROP(node, &mimi.Shortcut{
			Key: mimi.Key(key.Key), Character: uint32(key.Character),
			Modifiers: mimi.ShortcutModifierFlags(key.Modifiers),
		}), "mimiPressKeyROP")
	})
}

// Type types text in a field, at its caret.
func (e *Element) Type(text string) {
	e.ui.t.Helper()
	e.do(func(node mimi.Node) {
		var c mimi.Arena
		defer c.Free()
		bridge.Check(mimi.TypeTextROP(node, c.String(text)), "mimiTypeTextROP")
	})
}

// ScrollBy turns the wheel over it, in points.
func (e *Element) ScrollBy(dx, dy float64) {
	e.ui.t.Helper()
	e.do(func(node mimi.Node) {
		bridge.Check(mimi.ScrollByROP(node, float32(dx), float32(dy)), "mimiScrollByROP")
	})
}

// Hover puts the pointer over it, or takes it away.
func (e *Element) Hover(over bool) {
	e.ui.t.Helper()
	e.do(func(node mimi.Node) {
		bridge.Check(mimi.SetPointerOverROP(node, mimi.FromBool(over)), "mimiSetPointerOverROP")
	})
}

// ClickAt clicks a drawn view at a point in it.
func (e *Element) ClickAt(at mitsuami.Point) {
	e.ui.t.Helper()
	e.do(func(node mimi.Node) {
		bridge.Check(mimi.ClickAtROP(node, float32(at.X), float32(at.Y)), "mimiClickAtROP")
	})
}

// Click clicks a container or a group that has an OnClicked handler, as the
// pointer does. A control takes [Element.Activate].
func (e *Element) Click() {
	e.ui.t.Helper()
	e.do(func(node mimi.Node) { bridge.Check(mimi.ClickROP(node), "mimiClickROP") })
}

// DoubleClick double clicks it.
func (e *Element) DoubleClick() {
	e.ui.t.Helper()
	e.do(func(node mimi.Node) { bridge.Check(mimi.DoubleClickROP(node), "mimiDoubleClickROP") })
}

// DragFiles drags files over it, away from it again, or drops them on it.
func (e *Element) DragFiles(drag mitsuami.FileDrag, paths ...string) {
	e.ui.t.Helper()
	e.do(func(node mimi.Node) {
		var c mimi.Arena
		defer c.Free()
		bridge.Check(mimi.DragFilesROP(node, mimi.FileDragROP(drag), uint32(len(paths)), c.Strings(paths)), "mimiDragFilesROP")
	})
}

// RequestClose closes a window as its user does: the app may refuse.
func (e *Element) RequestClose() {
	e.ui.t.Helper()
	e.do(func(node mimi.Node) {
		bridge.Check(mimi.RequestWindowCloseROP(node), "mimiRequestWindowCloseROP")
	})
}

// ── Scripted services ───────────────────────────────────────────────────────

// Request is something the app asked of the user or the platform, which the test
// answers.
type Request struct {
	ui     *UI
	handle mimi.ScriptedRequestROP
	Kind   mitsuami.ScriptedRequestKind
	Flags  mitsuami.ScriptedRequestFlags

	Title, Message string
	Style          mitsuami.AlertStyle
	Buttons        []string
	Name           string   // The name a save dialog suggests.
	StartFolder    string   // Where a file dialog starts.
	Paths          []string // What's launched, or goes to the trash.
	URL            string   // What's launched.
}

// Request waits for the app to ask for something of a kind, with
// [Options.Scripted].
func (ui *UI) Request(kind mitsuami.ScriptedRequestKind) *Request {
	ui.t.Helper()
	r := &Request{ui: ui, Kind: kind}
	ui.wait(func() string {
		instance := mitsuami.Instance()
		var waiting uint32
		bridge.Check(mimi.GetScriptedRequestCountROP(instance, &waiting), "mimiGetScriptedRequestCountROP")
		if waiting == 0 {
			return fmt.Sprintf("the app made no request (%v)", kind)
		}
		bridge.Check(mimi.TakeScriptedRequestROP(instance, mimi.ScriptedRequestKindROP(kind), &r.handle), "mimiTakeScriptedRequestROP")
		if r.handle == 0 {
			return fmt.Sprintf("the app made no request (%v), but %d others", kind, waiting)
		}
		c := mimi.ScriptedRequestInfoROP{Type: mimi.TypeScriptedRequestInfoROP}
		bridge.Check(mimi.GetScriptedRequestInfoROP(instance, r.handle, &c), "mimiGetScriptedRequestInfoROP")
		r.Flags = mitsuami.ScriptedRequestFlags(c.Flags)
		r.Title, r.Message = mimi.GoString(c.Title), mimi.GoString(c.Message)
		r.Style = mitsuami.AlertStyle(c.Style)
		r.Buttons = mimi.GoStrings(c.Buttons, c.ButtonCount)
		r.Name, r.StartFolder = mimi.GoString(c.DefaultName), mimi.GoString(c.StartFolder)
		r.Paths, r.URL = mimi.GoStrings(c.Paths, c.PathCount), mimi.GoString(c.Url)
		return ""
	})
	return r
}

func (r *Request) answer(function string, call func(instance mimi.Instance, c *mimi.Arena) mimi.Result) {
	r.ui.t.Helper()
	r.ui.Do(func() {
		var c mimi.Arena
		defer c.Free()
		bridge.Check(call(mitsuami.Instance(), &c), function)
	})
}

// Choose presses an alert's button, by its title.
func (r *Request) Choose(button string) {
	r.ui.t.Helper()
	index := slices.Index(r.Buttons, button)
	if index < 0 {
		r.ui.t.Fatalf("the alert has no button %q: it has %q", button, r.Buttons)
	}
	r.answer("mimiAnswerAlertROP", func(instance mimi.Instance, _ *mimi.Arena) mimi.Result {
		return mimi.AnswerAlertROP(instance, r.handle, uint32(index))
	})
}

// Open answers an open dialog with files: none is as the user cancelled.
func (r *Request) Open(paths ...string) {
	r.ui.t.Helper()
	r.answer("mimiAnswerOpenFileROP", func(instance mimi.Instance, c *mimi.Arena) mimi.Result {
		return mimi.AnswerOpenFileROP(instance, r.handle, uint32(len(paths)), c.Strings(paths))
	})
}

// Save answers a save dialog with a path: "" is as the user cancelled.
func (r *Request) Save(path string) {
	r.ui.t.Helper()
	r.answer("mimiAnswerSaveFileROP", func(instance mimi.Instance, c *mimi.Arena) mimi.Result {
		var p *byte
		if path != "" {
			p = c.String(path)
		}
		return mimi.AnswerSaveFileROP(instance, r.handle, p)
	})
}

// Finish ends a launch or a move to the trash, with why if it failed.
func (r *Request) Finish(outcome mitsuami.RequestOutcome, message string) {
	r.ui.t.Helper()
	r.answer("mimiAnswerScriptedRequestROP", func(instance mimi.Instance, c *mimi.Arena) mimi.Result {
		return mimi.AnswerScriptedRequestROP(instance, r.handle, mimi.RequestOutcome(outcome), c.String(message))
	})
}

// Clipboard is the scripted clipboard's text.
func (ui *UI) Clipboard() string {
	ui.t.Helper()
	var out string
	ui.Do(func() {
		out = text(func(capacity uint32, count *uint32, b *byte) mimi.Result {
			var has mimi.Bool32
			return mimi.GetScriptedClipboardTextROP(mitsuami.Instance(), &has, capacity, count, b)
		}, "mimiGetScriptedClipboardTextROP")
	})
	return out
}

// SetClipboard puts text on the scripted clipboard, as another app would.
func (ui *UI) SetClipboard(text string) {
	ui.t.Helper()
	ui.Do(func() {
		var c mimi.Arena
		defer c.Free()
		bridge.Check(mimi.SetScriptedClipboardTextROP(mitsuami.Instance(), c.String(text)), "mimiSetScriptedClipboardTextROP")
	})
}

// Notifications is the scripted notifications that show.
func (ui *UI) Notifications() []mitsuami.Notification {
	ui.t.Helper()
	var out []mitsuami.Notification
	ui.Do(func() {
		instance := mitsuami.Instance()
		var count uint32
		bridge.Check(mimi.EnumerateScriptedNotificationsROP(instance, 0, &count, nil), "mimiEnumerateScriptedNotificationsROP")
		if count == 0 {
			return
		}
		shown := make([]mimi.ScriptedNotificationROP, count)
		for i := range shown {
			shown[i].Type = mimi.TypeScriptedNotificationROP
		}
		bridge.Check(mimi.EnumerateScriptedNotificationsROP(instance, count, &count, &shown[0]), "mimiEnumerateScriptedNotificationsROP")
		for _, n := range shown[:count] {
			out = append(out, mitsuami.Notification{ID: mimi.GoString(n.Id), Title: mimi.GoString(n.Title), Body: mimi.GoString(n.Body)})
		}
	})
	return out
}

// ClickNotification clicks a scripted notification.
func (ui *UI) ClickNotification(id string) {
	ui.t.Helper()
	ui.Do(func() {
		var c mimi.Arena
		defer c.Free()
		bridge.Check(mimi.ClickScriptedNotificationROP(mitsuami.Instance(), c.String(id)), "mimiClickScriptedNotificationROP")
	})
}

// ChooseMenuBarItem chooses an item of the scripted menu bar.
func (ui *UI) ChooseMenuBarItem(title string) {
	ui.t.Helper()
	ui.choose(mimi.MenuTargetMenuBar, title)
}

// ChooseTrayItem chooses an item of the scripted tray's menu.
func (ui *UI) ChooseTrayItem(title string) { ui.t.Helper(); ui.choose(mimi.MenuTargetTray, title) }

func (ui *UI) choose(target mimi.MenuTarget, title string) {
	ui.t.Helper()
	ui.Do(func() {
		id, ok := bridge.MenuItemID(0, target, "", title)
		if !ok {
			panic(fmt.Errorf("no item %q in the %s", title, strings.ToLower(mitsuami.MenuTarget(target).String())))
		}
		bridge.Check(mimi.ChooseMenuItemROP(mitsuami.Instance(), target, id), "mimiChooseMenuItemROP")
	})
}

// MenuItem is an item of the scripted menu bar or tray, as the platform has it.
type MenuItem struct {
	Title string
	Flags mitsuami.ScriptedMenuItemFlags
}

// MenuBarItem reads an item of the scripted menu bar.
func (ui *UI) MenuBarItem(title string) MenuItem {
	ui.t.Helper()
	return ui.item(mimi.MenuTargetMenuBar, title)
}

// TrayItem reads an item of the scripted tray's menu.
func (ui *UI) TrayItem(title string) MenuItem {
	ui.t.Helper()
	return ui.item(mimi.MenuTargetTray, title)
}

func (ui *UI) item(target mimi.MenuTarget, title string) MenuItem {
	ui.t.Helper()
	var out MenuItem
	ui.Do(func() {
		id, ok := bridge.MenuItemID(0, target, "", title)
		if !ok {
			panic(fmt.Errorf("no item %q", title))
		}
		c := mimi.ScriptedMenuItemROP{Type: mimi.TypeScriptedMenuItemROP}
		bridge.Check(mimi.GetScriptedMenuItemROP(mitsuami.Instance(), target, id, &c), "mimiGetScriptedMenuItemROP")
		out = MenuItem{mimi.GoString(c.Title), mitsuami.ScriptedMenuItemFlags(c.Flags)}
	})
	return out
}

// Panics runs an app that a panic, or a failure to start, is to end, and gives
// what it was: nil, once Options.Timeout is over, if nothing ended it.
func Panics(t testing.TB, options Options, build func()) error {
	t.Helper()
	timeout := options.Timeout
	if timeout == 0 {
		timeout = 5 * time.Second
	}
	ui := launch(t, options, build)
	select {
	case <-ui.ended:
	case <-time.After(timeout):
		_ = mitsuami.Do(mitsuami.Exit)
		<-ui.ended
	}
	return ui.err
}
