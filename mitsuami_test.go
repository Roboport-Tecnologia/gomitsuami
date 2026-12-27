package mitsuami_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
	"github.com/Roboport-Tecnologia/gomitsuami/extras"
	"github.com/Roboport-Tecnologia/gomitsuami/internal/bridge"
	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
	mt "github.com/Roboport-Tecnologia/gomitsuami/mitsuamitest"
)

func TestMain(m *testing.M) { mt.Main(m) }

func equal[T any](t *testing.T, what string, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: %v, not %v", what, got, want)
	}
}

// refused gives the panic of a call the library or the binding refuses.
func refused(f func()) (r any) {
	defer func() { r = recover() }()
	f()
	return nil
}

func TestProperties(t *testing.T) {
	mt.Run(t, mt.Options{}, func() {
		b := mi.NewButton("Save")
		w := mi.NewWindow("Test", mi.NewColumn(b))
		equal(t, "text", b.Text(), "Save")
		equal(t, "enabled", b.Enabled(), true)
		equal(t, "role", b.Role(), mi.ButtonRoleNormal)
		equal(t, "shrink", b.Shrink(), 1)
		if _, set := b.TextColor(); set {
			t.Error("a colour nobody set is set")
		}
		b.SetText("Ação")
		b.SetEnabled(false)
		b.SetRole(mi.ButtonRoleCancel)
		b.SetTextColor(mi.SemanticColorError)
		b.SetTestID("save")
		equal(t, "text", b.Text(), "Ação")
		equal(t, "enabled", b.Enabled(), false)
		equal(t, "role", b.Role(), mi.ButtonRoleCancel)
		color, set := b.TextColor()
		equal(t, "colour", color, mi.Color{Semantic: mi.SemanticColorError})
		equal(t, "colour set", set, true)

		tabs := mi.NewTabs(mi.NewColumn(), mi.NewColumn())
		tabs.SetTabTitles("One", "Dois")
		tabs.SetSelected(1)
		equal(t, "titles", tabs.TabTitles(), []string{"One", "Dois"})
		equal(t, "selected", tabs.Selected(), 1)

		s := mi.NewSlider()
		s.SetRange(0, 10, 2)
		s.SetValue(4)
		least, most, step := s.Range()
		equal(t, "range", []float64{least, most, step, s.Value()}, []float64{0, 10, 2, 4})
		w.Children()[0].Base().Detach()
		w.Add(mi.NewColumn(tabs, s))
	}, func(*mt.UI) {})
}

func TestLayout(t *testing.T) {
	mt.Run(t, mt.Options{}, func() {
		n := mi.NewGrid([]mi.Tracker{mi.Fr(1), mi.MaxContent, mi.Track{Min: mi.Points(10).Length(), Max: mi.Fr(2).Length()}})
		mi.NewWindow("Test", n)
		n.SetGap(mi.SpacingMd)
		n.SetPadding(mi.Symmetric(mi.Points(4), mi.Em(2)))
		n.SetInset(mi.Points(7))
		n.SetPosition(mi.PositionAbsolute)
		n.SetGridRow(mi.GridPlacement{Start: 2, Span: 3})
		equal(t, "gap", n.Gap(), mi.SpacingMd.Length())
		equal(t, "padding", n.Padding(), mi.Edges{
			Top: mi.Points(4).Length(), Bottom: mi.Points(4).Length(), Start: mi.Em(2).Length(), End: mi.Em(2).Length(),
		})
		// They share a bit: setting one keeps the other.
		equal(t, "inset", n.Inset(), mi.Points(7).Edges())
		equal(t, "position", n.Position(), mi.PositionAbsolute)
		equal(t, "row", n.GridRow(), mi.GridPlacement{Start: 2, Span: 3})
		equal(t, "display", n.Display(), mi.DisplayGrid)
		equal(t, "columns", n.GridColumns(), []mi.Track{
			mi.Fr(1).Track(), mi.MaxContent.Track(), {Min: mi.Points(10).Length(), Max: mi.Fr(2).Length()},
		})

		// Several at once: what's zero stays, a field of a shared bit too.
		n.SetLayout(mi.Layout{Gap: mi.Points(3), Grow: 2, Inset: mi.Points(1), GridRows: []mi.Tracker{mi.Points(5)}})
		equal(t, "gap", n.Gap(), mi.Points(3).Length())
		equal(t, "grow", n.Grow(), 2)
		equal(t, "inset", n.Inset(), mi.Points(1).Edges())
		equal(t, "position", n.Position(), mi.PositionAbsolute)
		equal(t, "rows", n.GridRows(), []mi.Track{mi.Points(5).Track()})
		equal(t, "columns kept", len(n.GridColumns()), 3)
		equal(t, "padding kept", n.Padding().Top, mi.Points(4).Length())
		row := mi.Lay(mi.NewRow(), mi.Layout{Hidden: true})
		equal(t, "hidden", row.Hidden(), true)
		equal(t, "direction kept", row.Direction(), mi.LayoutDirectionRow)
		n.Add(row)
	}, func(*mt.UI) {})
}

type labelled struct {
	*mi.Container
	field *mi.TextInput
}

func TestTree(t *testing.T) {
	framed := false
	mt.Run(t, mt.Options{}, func() {
		a, b := mi.NewText("a"), mi.NewText("b")
		own := &labelled{field: mi.NewTextInput("")}
		own.Container = mi.NewRow(own.field)
		column := mi.NewColumn(a, own)
		w := mi.NewWindow("Test", column)
		column.Insert(1, b)
		equal(t, "children", column.Children(), []mi.Node{a, b, own.Container})
		equal(t, "parent", a.Parent(), mi.Node(column))
		equal(t, "window", own.field.Window(), w)
		if mi.Adopt(b.Handle()) != mi.Node(b) {
			t.Error("a handle isn't its own node")
		}
		b.Detach()
		equal(t, "detached", b.Parent() == nil && b.Window() == nil && !b.Destroyed(), true)
		column.Add(b)

		gone := 0
		for _, n := range []*mi.NodeBase{a.Base(), b.Base(), own.field.Base()} {
			n.OnDestroyed(func() { gone++ })
		}
		column.Clear()
		_ = mi.Post(func() {
			equal(t, "destroyed", gone, 3)
			equal(t, "a destroyed", a.Destroyed(), true)
			a.Destroy() // Again: nothing.
			err, _ := refused(func() { a.SetText("again") }).(*mi.Error)
			if err == nil || err.Result != mi.ErrorHandleInvalid || err.Message == "" {
				t.Errorf("a destroyed node's set gives %v", err)
			}
		})

		scroll := mi.NewScrollView(mi.NewText("in"))
		column.Add(scroll)
		equal(t, "a scroll view's child", scroll.Children()[0].Base().Parent(), mi.Node(scroll.Content()))
		inner := mi.NewText("inner")
		column.Add(mi.Lay(mi.NewColumn(mi.Lay(mi.NewColumn(inner), mi.Layout{Padding: mi.Points(10)})), mi.Layout{Padding: mi.Points(10)}))
		mi.After(50*time.Millisecond, func() {
			// Its frame is its parent's, and what shows of it its window's.
			frame, visible := inner.Frame(), inner.VisibleRect()
			equal(t, "frame", mi.Point{X: frame.X, Y: frame.Y}, mi.Point{X: 10, Y: 10})
			equal(t, "visible from", visible.X, 20)
			framed = true
		})
		if r := refused(func() { column.Add(nil) }); r == nil {
			t.Error("a nil child was taken")
		}
	}, func(ui *mt.UI) { ui.Until("the frame", func() bool { return framed }) })
}

// What's on a tab that isn't chosen doesn't show, until it is.
func TestVisibleOnTabs(t *testing.T) {
	var one, two *mi.Text
	var tabs *mi.Tabs
	mt.Run(t, mt.Options{}, func() {
		one, two = mi.NewText("one"), mi.NewText("two")
		tabs = mi.NewTabs(mi.NewColumn(one), mi.NewColumn(two))
		tabs.SetTabTitles("One", "Two")
		mi.NewWindow("Test", tabs)
	}, func(ui *mt.UI) {
		shows := func(n *mi.Text) bool { return n.VisibleRect() != mi.Rect{} }
		ui.Until("the first page alone", func() bool { return shows(one) && !shows(two) })
		ui.Do(func() { tabs.SetSelected(1) })
		ui.Until("the second page alone", func() bool { return shows(two) && !shows(one) })
	})
}

func TestEvents(t *testing.T) {
	var events []string
	log := func(format string, args ...any) { events = append(events, fmt.Sprintf(format, args...)) }
	var field *mi.TextInput
	var box *mi.Container
	var remove func()
	mt.Run(t, mt.Options{}, func() {
		field = mi.NewTextInput("")
		field.SetA11yLabel("Name")
		field.OnTextChanged(func(text string) { log("text %s", text) })
		field.OnSubmitted(func() { log("submitted") })
		check := mi.NewCheckbox("Agree")
		check.OnToggled(func(checked bool) { log("checked %v %v", checked, check.Checked()) })
		choice := mi.NewSelect()
		choice.SetOptions("Red", "Blue")
		choice.SetA11yLabel("Colour")
		choice.OnSelectionChanged(func(index int) { log("chose %d", index) })
		box = mi.NewColumn(mi.NewText("box"))
		remove = box.OnDoubleClicked(func() { log("box") })
		box.OnHoverChanged(func(over bool) { log("over %v", over) })
		box.SetKeys(mi.Shortcut{Character: 'k', Modifiers: mi.ShortcutModifierPrimary}, mi.FunctionKey(2, 0))
		equal(t, "keys", box.Keys()[1], mi.FunctionKey(2, 0))
		mi.NewWindow("Test", mi.NewColumn(field, check, choice, box))
	}, func(ui *mt.UI) {
		until := func(want string) {
			t.Helper()
			ui.Until(want, func() bool { return slices.Contains(events, want) })
		}
		name := ui.Find(mt.Label("Name"))
		name.Focus()
		name.Type("Ada")
		until("text Ada")
		ui.Do(func() { equal(t, "typed", field.Text(), "Ada") })
		name.PressKey(mi.Shortcut{Key: mi.KeyEnter})
		until("submitted")
		ui.Find(mt.Text("Agree")).Activate()
		until("checked true true")
		ui.Find(mt.Label("Colour")).SetValue("Blue")
		until("chose 1")
		box := ui.Element(box)
		box.Hover(true)
		until("over true")
		box.DoubleClick()
		until("box")
		ui.Do(func() {
			remove()
			remove() // Again: nothing.
		})
	})
}

func TestWindowCloses(t *testing.T) {
	asked := false
	mt.Run(t, mt.Options{}, func() {
		mi.NewWindow("Kept").OnCloseRequested(func() { asked = true })
		mi.NewWindow("Closed")
	}, func(ui *mt.UI) {
		kept := ui.Window("Kept")
		closed := ui.Window("Closed")
		kept.RequestClose()
		ui.Until("the window to ask", func() bool { return asked })
		closed.RequestClose()
		ui.Until("the window to close", func() bool { return closed.Node().Base().Destroyed() })
		ui.Do(func() { equal(t, "kept", kept.Node().Base().Destroyed(), false) })
	})
}

func TestMenus(t *testing.T) {
	var chosen []string
	choose := func(name string) func() { return func() { chosen = append(chosen, name) } }
	wrap, recent := false, []string{"a.txt"}
	mt.Run(t, mt.Options{Scripted: true}, func() {
		button := mi.NewMenuButton("More")
		button.SetMenu(
			mi.MenuItem{Title: "Rename", Action: choose("rename")},
			mi.MenuSeparator{},
			mi.Submenu{Title: "Move", Items: []mi.MenuEntry{mi.MenuItem{Title: "Up", Action: choose("up")}}},
		)
		text := mi.NewText("Right-click me")
		text.BuildContextMenu(func() []mi.MenuEntry {
			return []mi.MenuEntry{mi.MenuItem{Title: fmt.Sprint(len(chosen), " chosen"), Action: choose("built")}}
		})
		side := mi.NewSidebar()
		side.SetTestID("side")
		side.SetSections(mi.SidebarSection{Title: "Folders", Items: []mi.SidebarItem{
			{Title: "One", Menu: []mi.MenuEntry{mi.MenuItem{Title: "Open", Action: choose("one")}}},
			{Title: "Two", Menu: []mi.MenuEntry{mi.MenuItem{Title: "Open", Action: choose("two")}}},
		}})
		mi.SetMenuBar(mi.Submenu{Title: "View", Items: []mi.MenuEntry{
			mi.MenuItem{
				Title: "Wrap", Action: func() { wrap = !wrap },
				Update: func(m *mi.MenuItem) { m.Check = mi.Checked(wrap) },
			},
			mi.Submenu{Title: "Recent", Update: func(m *mi.Submenu) {
				m.Items = nil
				for _, name := range recent {
					m.Items = append(m.Items, mi.MenuItem{Title: name, Action: choose(name)})
				}
			}},
		}})
		mi.SetTray(mi.Tray{Title: "Test", Menu: []mi.MenuEntry{mi.MenuItem{Title: "Quit", Action: choose("quit")}}})
		mi.NewWindow("Test", side, mi.NewColumn(button, text))
	}, func(ui *mt.UI) {
		until := func(want string) {
			t.Helper()
			ui.Until(want, func() bool { return slices.Contains(chosen, want) })
		}
		button := ui.Find(mt.Label("More"))
		button.ChooseMenuItem("Rename")
		until("rename")
		button.ChooseMenuItem("Up")
		until("up")
		ui.Find(mt.Text("Right-click me")).ChooseContextMenuItem("2 chosen")
		until("built")
		ui.ChooseTrayItem("Quit")
		until("quit")

		equal(t, "unchecked", ui.MenuBarItem("Wrap").Flags&mi.ScriptedMenuItemChecked, 0)
		ui.ChooseMenuBarItem("Wrap")
		ui.Until("wrap", func() bool { return wrap })
		equal(t, "checked", ui.MenuBarItem("Wrap").Flags&mi.ScriptedMenuItemChecked, mi.ScriptedMenuItemChecked)
		ui.Do(func() { recent = append(recent, "b.txt") })
		ui.ChooseMenuBarItem("b.txt")
		until("b.txt")
	})
}

// A menu follows what the user typed, with no handler that heard it, and one
// that's gone isn't read any more.
func TestMenuFollowsTyping(t *testing.T) {
	var field *mi.TextInput
	var button *mi.MenuButton
	reads, sent := 0, false
	mt.Run(t, mt.Options{}, func() {
		field = mi.NewTextInput("")
		button = mi.NewMenuButton("More")
		button.SetMenu(mi.MenuItem{Title: "Send", Action: func() { sent = true }, Update: func(m *mi.MenuItem) {
			reads++
			m.Disabled = field.Text() == ""
		}})
		mi.NewWindow("Test", mi.NewColumn(field, button))
	}, func(ui *mt.UI) {
		e := ui.Element(field)
		e.Focus()
		e.Type("a")
		ui.Until("the text", func() bool { return field.Text() == "a" })
		ui.Element(button).ChooseMenuItem("Send")
		ui.Until("the item", func() bool { return sent })
		ui.Do(func() { button.Destroy() })
		ui.Do(func() {})
		before := 0
		ui.Do(func() { before = reads })
		ui.Do(func() {})
		ui.Do(func() { equal(t, "reads of a gone menu", reads, before) })
	})
}

// A page's menu that reads the page is taken away as the page goes: it isn't read
// between, though the nodes it reads are gone at once. A window's menus and the
// app's are told apart.
func TestMenuOutlivesPage(t *testing.T) {
	var window *mi.Window
	var page *mi.Container
	var chosen []string
	mt.Run(t, mt.Options{Scripted: true}, func() {
		field := mi.NewTextInput("page")
		page = mi.NewColumn(field)
		window = mi.NewWindow("Test", page)
		item := func(title string) mi.MenuItem {
			return mi.MenuItem{Title: title, Action: func() { chosen = append(chosen, title) }}
		}
		mi.SetMenuBar(mi.Submenu{Title: "File", Items: []mi.MenuEntry{item("App's")}})
		window.SetMenuBar(mi.Submenu{Title: "Page", Items: []mi.MenuEntry{mi.MenuItem{
			Title:  "Window's",
			Action: item("Window's").Action, Update: func(m *mi.MenuItem) { m.Disabled = field.Text() == "" },
		}}})
		page.OnDestroyed(func() {
			if field.Destroyed() != true || window.Destroyed() {
				t.Error("the field isn't gone with its page, or the window is")
			}
			window.SetMenuBar()
		})
	}, func(ui *mt.UI) {
		for _, title := range []string{"Window's", "App's"} {
			ui.ChooseMenuBarItem(title)
			ui.Until(title, func() bool { return slices.Contains(chosen, title) })
		}
		ui.Do(func() {
			field := page.Children()[0].Base()
			page.Destroy()
			equal(t, "a gone page's field is destroyed", field.Destroyed(), true)
		})
		ui.Do(func() {})
	})
}

type person struct {
	id   int
	name string
}

func TestList(t *testing.T) {
	var list *mi.ListView[person]
	var activated []person
	built := map[int]int{}
	mt.Run(t, mt.Options{}, func() {
		list = mi.NewListView(mi.ListOptions[person]{
			Key: func(p person) any { return p.id },
			Build: func(p person) mi.Node {
				built[p.id]++
				return mi.NewText(p.name)
			},
		}, person{1, "Ada"}, person{2, "Alan"})
		list.SetGrow(1)
		list.OnActivated(func(p person) { activated = append(activated, p) })
		mi.NewWindowWith(mi.WindowOptions{Title: "Test", Size: mi.Size{Width: 300, Height: 300}}, list)
	}, func(ui *mt.UI) {
		ui.Find(mt.Text("Ada"))
		ui.Do(func() {
			list.InsertItems(1, person{3, "Grace"})
			list.AppendItems(person{4, "Edsger"})
			list.RemoveItems(person{id: 1})
			equal(t, "items", list.Items(), []person{{3, "Grace"}, {2, "Alan"}, {4, "Edsger"}})
			list.SetSelected(person{id: 2})
			equal(t, "selected", list.Selected(), []person{{2, "Alan"}})
			if refused(func() { list.AppendItems(person{4, "twice"}) }) == nil {
				t.Error("an item was added twice")
			}
			if refused(func() { list.SetSelected(person{id: 9}) }) == nil {
				t.Error("an item not in the list was selected")
			}
			// The newest value for the same item, whose row stays.
			list.SetItems(person{2, "Alan T."}, person{3, "Grace"})
			equal(t, "still selected", list.Selected(), []person{{2, "Alan T."}})
			equal(t, "builds of Alan", built[2], 1)
		})
		ui.Find(mt.Text("Grace"))
		ui.Count(mt.Text("Ada"), 0)
		ui.Find(mt.Role(mi.A11yRoleListItem, "Grace")).Activate()
		ui.Until("the row to activate", func() bool { return slices.Contains(activated, person{3, "Grace"}) })
	})
}

func TestTable(t *testing.T) {
	var table *mi.TableView[string]
	var sorts []mi.TableSort
	mt.Run(t, mt.Options{}, func() {
		table = mi.NewTableView(mi.TableOptions[string]{
			Columns: []mi.TableColumn{{Title: "Name", Width: 120, Flags: mi.TableColumnSortable}, {Title: "Length"}},
			Build: func(s string, column int) mi.Node {
				if column == 0 {
					return mi.NewText(s)
				}
				return mi.NewText(fmt.Sprint(len(s), " long"))
			},
		}, "pear", "fig")
		table.SetGrow(1)
		table.SetTestID("table")
		table.OnSortChanged(func(s mi.TableSort) { sorts = append(sorts, s) })
		_, sorted := table.Sort()
		equal(t, "sorted", sorted, false)
		mi.NewWindowWith(mi.WindowOptions{Title: "Test", Size: mi.Size{Width: 300, Height: 300}}, table)
	}, func(ui *mt.UI) {
		ui.Find(mt.Text("3 long"))
		ui.Element(table).PressHeader(0)
		ui.Until("a sort", func() bool { return len(sorts) == 1 })
		ui.Do(func() {
			equal(t, "sort", sorts[0], mi.TableSort{Column: 0, Order: mi.SortOrderAscending})
			s, sorted := table.Sort()
			equal(t, "sort now", s, sorts[0])
			equal(t, "sorted", sorted, true)
		})
	})
}

func TestTreeView(t *testing.T) {
	children := map[string][]string{"/": {"etc", "home"}, "home": {"ada"}}
	var tree *mi.TreeView[string]
	var opened []string
	mt.Run(t, mt.Options{}, func() {
		tree = mi.NewTreeView(mi.TreeOptions[string]{
			Build:    func(s string) mi.Node { return mi.NewText(s) },
			Children: func(s string) []string { return children[s] },
		}, "/")
		tree.SetGrow(1)
		tree.OnExpandedChanged(func(e mi.TreeItemExpanded[string]) { opened = append(opened, fmt.Sprint(e.Item, e.Expanded)) })
		mi.NewWindowWith(mi.WindowOptions{Title: "Test", Size: mi.Size{Width: 300, Height: 300}}, tree)
	}, func(ui *mt.UI) {
		ui.Find(mt.Text("/"))
		ui.Do(func() { tree.SetExpanded("/") })
		ui.Find(mt.Text("etc"))
		ui.Do(func() {
			equal(t, "expanded", tree.Expanded(), []string{"/"})
			children["/"] = []string{"home", "usr"}
			tree.Refresh("/")
			if refused(func() { tree.ScrollToItem("etc") }) == nil {
				t.Error("an item that went is still in the tree")
			}
		})
		ui.Find(mt.Text("usr"))
		ui.Count(mt.Text("etc"), 0)
	})
}

func TestRequests(t *testing.T) {
	// A name that isn't UTF-8, as each platform can have one: any bytes on Unix,
	// and on Windows, whose paths are WTF-8 here, a lone surrogate.
	odd := "/ç\xff"
	if runtime.GOOS == "windows" {
		odd = "/ç\xed\xa0\x80"
	}
	var answers []string
	mt.Run(t, mt.Options{Scripted: true}, func() {
		w := mi.NewWindow("Test")
		mi.ShowAlert(mi.Alert{Title: "Delete?", Buttons: mi.Buttons("Delete", "Keep"), Window: w}).
			Then(func(button int, err error) { answers = append(answers, fmt.Sprintf("alert %d %v", button, err)) })
		mi.SaveFile(mi.SaveDialog{Name: "a.txt"}).
			Then(func(path string, err error) { answers = append(answers, fmt.Sprintf("save %q %v", path, err)) })
	}, func(ui *mt.UI) {
		until := func(want string) {
			t.Helper()
			ui.Until(want, func() bool { return slices.Contains(answers, want) })
		}
		ui.Request(mi.ScriptedRequestKindAlert).Choose("Keep")
		until("alert 1 <nil>")
		save := ui.Request(mi.ScriptedRequestKindSaveFile)
		equal(t, "name", save.Name, "a.txt")
		save.Save("")
		until(`save "" <nil>`)

		// Another goroutine, this one, asks and waits.
		ctx := context.Background()
		open := mi.OpenFiles(mi.OpenDialog{
			Flags:   mi.OpenFileDialogMultiple,
			Filters: []mi.FileFilter{{Name: "Text", Extensions: []string{"txt"}}},
		})
		ui.Request(mi.ScriptedRequestKindOpenFile).Open("/a b", odd)
		paths, err := open.Wait(ctx)
		equal(t, "paths", paths, []string{"/a b", odd})
		equal(t, "error", err, nil)

		if _, err := mi.SetClipboardText("copied").Wait(ctx); err != nil {
			t.Error(err)
		}
		equal(t, "clipboard", ui.Clipboard(), "copied")
		text, err := mi.ClipboardText().Wait(ctx)
		equal(t, "clipboard's text", text, "copied")
		equal(t, "error", err, nil)

		trash := mi.MoveToTrash([]string{"/x"}, nil)
		ui.Request(mi.ScriptedRequestKindTrash).Finish(mi.RequestOutcomeFailed, "it's locked")
		var failed *mi.RequestError
		if _, err := trash.Wait(ctx); !errors.As(err, &failed) || failed.Message != "it's locked" {
			t.Errorf("the trash gives %v", err)
		}

		short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
		defer cancel()
		alert := mi.ShowAlert(mi.Alert{Title: "Slow"})
		if _, err := alert.Wait(short); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("a wait too long gives %v", err)
		}
		if _, err := alert.Wait(ctx); !errors.Is(err, mi.ErrCancelled) {
			t.Errorf("a cancelled alert gives %v", err)
		}
		ui.Do(func() {
			if refused(func() { _, _ = alert.Wait(ctx) }) == nil {
				t.Error("the app's goroutine waited for itself")
			}
		})

		clicked := make(chan string, 1)
		defer mi.OnNotificationActivated(func(id string) { clicked <- id })()
		if _, err := mi.ShowNotification(mi.Notification{ID: "n", Title: "Done"}).Wait(ctx); err != nil {
			t.Error(err)
		}
		equal(t, "notifications", ui.Notifications(), []mi.Notification{{ID: "n", Title: "Done"}})
		ui.ClickNotification("n")
		equal(t, "clicked", <-clicked, "n")
	})
}

// A request the app never answered ends as the app does.
func TestRequestOpenAtExit(t *testing.T) {
	var open *mi.Request[int]
	mt.Run(t, mt.Options{Scripted: true}, func() {
		mi.NewWindow("Test")
		open = mi.ShowAlert(mi.Alert{Title: "Open"})
	}, func(*mt.UI) {})
	select {
	case <-open.Done():
	default:
		t.Error("the request still waits")
	}
}

func TestGoroutines(t *testing.T) {
	if err := mi.Post(func() {}); !errors.Is(err, mi.ErrNotRunning) {
		t.Errorf("Post with no app gives %v", err)
	}
	r := refused(func() { mi.NewText("") })
	if err, _ := r.(error); !errors.Is(err, mi.ErrNotRunning) {
		t.Errorf("a node with no app gives %v", r)
	}
	var label *mi.Text
	var fired atomic.Int32
	mt.Run(t, mt.Options{}, func() {
		label = mi.NewText("0")
		mi.NewWindow("Test", label)
		mi.After(time.Millisecond, func() { fired.Add(100) })
		var every *mi.Timer
		every = mi.Every(time.Millisecond, func() {
			if fired.Add(1)%100 == 3 {
				every.Stop()
			}
		})
	}, func(ui *mt.UI) {
		err, _ := refused(func() { label.SetText("wrong") }).(*mi.Error)
		if err == nil || err.Result != mi.ErrorWrongThread || !strings.Contains(err.Error(), "mitsuami.Do") {
			t.Errorf("a call on another goroutine gives %v", err)
		}
		done := make(chan struct{})
		sum := 0 // Only the app's goroutine touches it.
		for range 8 {
			go func() {
				for range 200 {
					if err := mi.Do(func() { sum++ }); err != nil {
						t.Error(err)
					}
				}
				done <- struct{}{}
			}()
		}
		for range 8 {
			<-done
		}
		ui.Do(func() { equal(t, "sum", sum, 1600) })
		ui.Until("the timers", func() bool { return fired.Load() == 103 })
		time.Sleep(10 * time.Millisecond)
		equal(t, "fired after it stopped", fired.Load(), 103)
	})
}

// A panic never unwinds into the library: Run panics with it, from each kind of
// callback.
func TestPanics(t *testing.T) {
	boom := errors.New("boom")
	view := func(n mi.Node) {
		n.Base().SetGrow(1)
		mi.NewWindowWith(mi.WindowOptions{Title: "Test", Size: mi.Size{Width: 200, Height: 200}}, n)
	}
	for name, build := range map[string]func(){
		"ready": func() { panic(boom) },
		"event": func() {
			view(mi.NewText(""))
			mi.NewText("").OnDestroyed(func() {})
			n := mi.NewText("")
			n.OnDestroyed(func() { panic(boom) })
			n.Destroy()
		},
		"posted":  func() { view(mi.NewText("")); _ = mi.Post(func() { panic(boom) }) },
		"timer":   func() { view(mi.NewText("")); mi.After(time.Millisecond, func() { panic(boom) }) },
		"request": func() { view(mi.NewText("")); mi.ClipboardText().Then(func(string, error) { panic(boom) }) },
		"draw": func() {
			view(mi.NewDrawnView(mi.Size{Width: 50, Height: 50}, 0, func(*mi.Canvas, mi.Size) { panic(boom) }))
		},
		"row": func() {
			view(mi.NewListView(mi.ListOptions[int]{Build: func(int) mi.Node { panic(boom) }}, 1))
		},
		"cell": func() {
			view(mi.NewTableView(mi.TableOptions[int]{
				Columns: []mi.TableColumn{{Title: "A"}},
				Build:   func(int, int) mi.Node { panic(boom) },
			}, 1))
		},
		"tweak": func() {
			n := mi.NewButton("tweaked")
			n.SetNativeTweak(mi.RunningToolkit(), func(uintptr) { panic(boom) })
			view(n)
		},
		"native view": func() {
			n, err := mi.NewNativeView(func() uintptr { panic(boom) })
			if err != nil {
				panic(err)
			}
			view(n)
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := mt.Panics(t, mt.Options{App: mi.App{Extensions: mi.NativeExtensions()}, Scripted: name == "request"}, build)
			var p *mi.PanicError
			if !errors.As(err, &p) || !errors.Is(err, boom) || !strings.Contains(string(p.Stack), "mitsuami_test.go") {
				t.Errorf("Run panicked with %v", err)
			}
		})
	}
}

func TestOnPanic(t *testing.T) {
	var caught atomic.Value
	mt.Run(t, mt.Options{App: mi.App{OnPanic: func(p *mi.PanicError) { caught.Store(p.Value) }}}, func() {
		b := mi.NewButton("Fail")
		b.OnClicked(func() { panic("handled") })
		mi.NewWindow("Test", b)
	}, func(ui *mt.UI) {
		ui.Find(mt.Text("Fail")).Activate()
		ui.Until("the panic", func() bool { return caught.Load() == "handled" })
		ui.Find(mt.Text("Fail")) // The app goes on.
	})
}

func TestStartFails(t *testing.T) {
	err := mt.Panics(t, mt.Options{App: mi.App{Extensions: []string{"MIMI_NOBODY_nothing"}}}, func() {})
	var refused *mi.Error
	if !errors.As(err, &refused) || refused.Result != mi.ErrorExtensionNotPresent {
		t.Errorf("a missing extension gives %v", err)
	}
}

func TestDrawing(t *testing.T) {
	var size mi.Size
	png := filepath.Join(t.TempDir(), "window.png")
	mt.Run(t, mt.Options{}, func() {
		path := new(mi.Path).MoveTo(0, 0).LineTo(20, 20).CubicTo(mi.Point{X: 30}, mi.Point{X: 40}, mi.Point{X: 50, Y: 20}).Close()
		d := mi.NewDrawnView(mi.Size{Width: 80, Height: 40}, mi.DrawnActionActivateFlag, func(c *mi.Canvas, s mi.Size) {
			size = s
			c.FillRect(mi.Rect{Width: s.Width, Height: s.Height}, 4, mi.RGB(255, 0, 0))
			c.StrokeEllipse(mi.Rect{X: 5, Y: 5, Width: 20, Height: 20}, 2, mi.SemanticColorAccent)
			c.FillPath(path, mi.SemanticColorLabel)
		})
		image := mi.NewImage()
		image.SetPixels(mi.Pixels{Width: 2, Height: 1, Pix: []byte{255, 0, 0, 255, 0, 0, 255, 255}})
		mi.NewWindow("Test", mi.NewColumn(d, image))
	}, func(ui *mt.UI) {
		ui.Until("a frame", func() bool { return size.Width >= 80 && size.Height == 40 })
		if _, err := ui.Window("Test").Node().(*mi.Window).Capture(png).Wait(context.Background()); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(png); err != nil || info.Size() == 0 {
			t.Errorf("the capture: %v, %v", info, err)
		}
	})
}

func TestLanguages(t *testing.T) {
	mt.Run(t, mt.Options{}, func() {
		changed := ""
		defer mi.OnLanguageChanged(func(l string) { changed = l })()
		if err := mi.SetLocales("en-US",
			mi.Locale{Language: "en-US", Source: "files = { $count ->\n    [one] One file\n   *[other] Many files\n}\nhi = Hi, { $name }"},
			mi.Locale{Language: "pt-BR", Source: "hi = Oi, { $name }"},
		); err != nil {
			t.Fatal(err)
		}
		mi.SetLanguage("en-US")
		equal(t, "one", mi.Translate("files", mi.Args{"count": 1}), "One file")
		equal(t, "many", mi.Translate("files", mi.Args{"count": 3}), "Many files")
		mi.SetLanguage("pt-BR")
		equal(t, "language", mi.Language(), "pt-BR")
		if s := mi.Translate("hi", mi.Args{"name": "Ada"}); !strings.HasPrefix(s, "Oi, ") {
			t.Errorf("hi is %q", s)
		}
		equal(t, "missing", mi.Translate("nothing", nil), "nothing")
		_ = changed
		if err := mi.SetLocales("", mi.Locale{Language: "not a tag", Source: ""}); err == nil {
			t.Error("a tag that isn't one was taken")
		}
		if s := mi.FormatNumber(1.5, mi.NumberFormat{MinimumFractionDigits: new(2)}); !strings.HasSuffix(s, "50") {
			t.Errorf("1.5 with two digits is %q", s)
		}
		if s := mi.FormatTime(time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC), mi.DateTimeStyleLong, 0); !strings.Contains(s, "2026") {
			t.Errorf("a long date is %q", s)
		}
		mi.NewWindow("Test")
	}, func(*mt.UI) {})
	equal(t, "graphemes", mi.CountGraphemes("né🇧🇷"), 3)
}

func TestPlatform(t *testing.T) {
	mt.Run(t, mt.Options{}, func() {
		m := mi.GetPlatformMetrics()
		if m.BodySize <= 0 || m.SpacingMd <= 0 || m.ScaleFactor <= 0 {
			t.Errorf("metrics: %+v", m)
		}
		if s := mi.WorkArea(nil); s.Width <= 0 {
			t.Errorf("work area: %v", s)
		}
		mi.NewWindow("Test")
	}, func(*mt.UI) {})
	extensions, err := mi.Extensions()
	if err != nil || len(extensions) == 0 {
		t.Errorf("extensions: %v, %v", extensions, err)
	}
	equal(t, "flags", (mi.FileDropAnyFile | mi.FileDropFlags(1<<40)).String(), "FileDropAnyFile|FileDropFlags(0x10000000000)")
	equal(t, "an enum", mi.SpacingMd.String(), "SpacingMd")
	equal(t, "an unknown value", mi.Spacing(99).String(), "Spacing(99)")
}

func TestNative(t *testing.T) {
	var object atomic.Uintptr
	mt.Run(t, mt.Options{App: mi.App{Extensions: mi.NativeExtensions()}}, func() {
		b := mi.NewButton("Tweaked")
		b.SetNativeTweak(mi.RunningToolkit(), func(o uintptr) { object.Store(o) })
		mi.NewWindow("Test", b)
	}, func(ui *mt.UI) {
		ui.Until("the tweak", func() bool { return object.Load() != 0 })
	})
}

func TestFiles(t *testing.T) {
	var dropped []string
	var box *mi.Container
	mt.Run(t, mt.Options{}, func() {
		box = mi.NewColumn(mi.NewText("Drop here"))
		box.AcceptFiles(mi.FileDropAnyFile)
		box.OnFilesDropped(func(paths []string) { dropped = paths })
		mi.NewWindow("Test", box)
	}, func(ui *mt.UI) {
		ui.Element(box).DragFiles(mi.FileDragDrop, "/a", "/b c")
		ui.Until("the files", func() bool { return slices.Equal(dropped, []string{"/a", "/b c"}) })
	})
}

func TestExtras(t *testing.T) {
	var area *extras.TextArea
	mt.Run(t, mt.Options{App: mi.App{Extensions: []string{extras.Name}}}, func() {
		area = extras.NewTextArea("Notes", "")
		field := mi.NewTextInput("")
		with := extras.NewFieldWithError(field, field)
		with.SetError("Too short")
		equal(t, "error", with.Error(), "Too short")
		equal(t, "the field's error", field.Error(), "Too short")
		mi.NewWindow("Test", mi.NewColumn(area, with))
	}, func(ui *mt.UI) {
		e := ui.Element(area.Area())
		e.Focus()
		e.Type("Hello")
		ui.Until("the text", func() bool { return area.Value() == "Hello" })
	})
}

func TestBoxClicked(t *testing.T) {
	clicks := 0
	var box *mi.Container
	var remove func()
	mt.Run(t, mt.Options{}, func() {
		box = mi.NewColumn(mi.NewText("box"))
		remove = box.OnClicked(func() { clicks++ })
		mi.NewWindow("Test", box)
	}, func(ui *mt.UI) {
		ui.Element(box).Click()
		ui.Until("the click", func() bool { return clicks == 1 })
		// Without a handler it doesn't hear clicks any more.
		ui.Do(func() {
			remove()
			err, _ := refused(func() { bridge.Check(mimi.ClickROP(box.Handle()), "mimiClickROP") }).(*mi.Error)
			if err == nil || err.Result != mi.ErrorFeatureUnsupported {
				t.Errorf("a click on a box without a handler gives %v", err)
			}
		})
	})
}

// A path or a URL that C would cut short is refused, not used.
func TestNULs(t *testing.T) {
	const path = "/tmp/a\x00.txt"
	mt.Run(t, mt.Options{Scripted: true}, func() { mi.NewWindow("Test") }, func(ui *mt.UI) {
		ctx := context.Background()
		w := ui.Window("Test").Node().(*mi.Window)
		for name, r := range map[string]*mi.Request[struct{}]{
			"trash": mi.MoveToTrash([]string{"/ok", path}, nil), "open": mi.OpenPath(path, nil),
			"url": mi.OpenURL("https://example.com/\x00", nil), "capture": w.Capture(path),
		} {
			var refused *mi.Error
			if _, err := r.Wait(ctx); !errors.As(err, &refused) || refused.Result != mi.ErrorValidationFailure {
				t.Errorf("%s gives %v", name, err)
			}
		}
		ui.Do(func() {
			for name, f := range map[string]func(){
				"file": func() { mi.NewFileIcon("").SetFile(path) }, "new file": func() { mi.NewFileIcon(path) },
				"image": func() { mi.NewImage().SetFile(path) }, "tray": func() { mi.SetTray(mi.Tray{IconFile: path}) },
			} {
				if refused(f) == nil {
					t.Errorf("%s took a path with a NUL", name)
				}
			}
		})
	})
	if err := mi.LoadExtension(path); err == nil {
		t.Error("LoadExtension took a path with a NUL")
	}
}

// Sizes whose products overflow are refused, not read past the pixels' end.
func TestPixelSizes(t *testing.T) {
	mt.Run(t, mt.Options{}, func() {
		image := mi.NewImage()
		mi.NewWindow("Test", image)
		pix := make([]byte, 16)
		for _, p := range []mi.Pixels{
			{Width: 1 << 62, Height: 1},
			{Width: 1, Height: 1 << 62},
			{Width: 1, Height: 1<<32 + 1},
			{Width: 1, Height: 5, Stride: 1 << 62},
			{Width: 1, Height: 2, Stride: -4},
			{Width: 2, Height: 1, Stride: 4},
			{Width: 1 << 30, Height: 4},
			{Width: 1, Height: 5},
			{Width: 0, Height: 1},
		} {
			p.Pix = pix
			if refused(func() { image.SetPixels(p) }) == nil {
				t.Errorf("%dx%d by %d was taken for 16 bytes", p.Width, p.Height, p.Stride)
			}
		}
		image.SetPixels(mi.Pixels{Width: 1, Height: 2, Stride: 12, Pix: pix}) // Its last row ends early.
	}, func(*mt.UI) {})
}
