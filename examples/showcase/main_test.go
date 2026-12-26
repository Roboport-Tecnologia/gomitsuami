package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
	mt "github.com/Roboport-Tecnologia/gomitsuami/mitsuamitest"
)

func TestMain(m *testing.M) {
	// The pages' files go in a folder of the test's own.
	cache, err := os.MkdirTemp("", "showcase")
	if err != nil {
		panic(err)
	}
	for _, name := range []string{"XDG_CACHE_HOME", "TMPDIR", "TMP", "TEMP"} {
		os.Setenv(name, cache)
	}
	mt.Main(m)
}

// run shows a page, and fails on what the library warns of (what's allowed, and
// probably a mistake) and on a platform option that's refused.
func run(t *testing.T, title string, test func(ui *mt.UI, window *mi.Window)) {
	t.Helper()
	var mu sync.Mutex
	var messages []string
	var window *mi.Window
	optionRefused = func(what string, result mimi.Result) {
		mu.Lock()
		defer mu.Unlock()
		messages = append(messages, fmt.Sprintf("the platform option %s: %v", what, result))
	}
	mt.Run(t, mt.Options{Scripted: true, App: mi.App{
		Extensions: append(mi.NativeExtensions(), mi.SurfaceExtensions()...),
		OnMessage: func(m mi.Message) {
			mu.Lock()
			defer mu.Unlock()
			messages = append(messages, m.String())
		},
	}}, func() { window = showcase(title) }, func(ui *mt.UI) { test(ui, window) })
	mu.Lock()
	defer mu.Unlock()
	for _, m := range messages {
		t.Error(m)
	}
}

// body is the page's nodes, each before what's in it, and windows it opened.
func body(window *mi.Window) []mi.Node {
	var out []mi.Node
	var add func(n mi.Node)
	add = func(n mi.Node) {
		out = append(out, n)
		if h, ok := n.(interface{ Children() []mi.Node }); ok {
			for _, child := range h.Children() {
				add(child)
			}
		}
	}
	for _, child := range window.Children() {
		if _, sidebar := child.(*mi.Sidebar); !sidebar {
			add(child)
		}
	}
	return out
}

func TestEveryPageOpens(t *testing.T) {
	for _, e := range examples() {
		t.Run(e.title, func(t *testing.T) {
			run(t, e.title, func(ui *mt.UI, window *mi.Window) {
				ui.Until("the page's layout", func() bool {
					nodes := body(window)
					return len(nodes) > 4 && nodes[3].Base().Frame().Height > 0
				})
			})
		})
	}
}

// Every button, switch, choice and value on each page is used once, as its user
// would. The services are scripted: nothing's launched, trashed or asked.
func TestEveryPageUsed(t *testing.T) {
	for _, e := range examples() {
		t.Run(e.title, func(t *testing.T) {
			run(t, e.title, func(ui *mt.UI, window *mi.Window) {
				used := 0
				use := func(n mi.Node, act func(*mt.Element)) {
					usable := false
					ui.Do(func() {
						b := n.Base()
						s, off := n.(interface{ Enabled() bool })
						usable = !b.Destroyed() && b.VisibleRect().Height > 0 && (!off || s.Enabled())
					})
					if usable {
						act(ui.Element(n))
						ui.Do(func() {}) // Its events, before the next.
						used++
					}
				}
				var nodes []mi.Node
				ui.Do(func() { nodes = body(window) })
				for _, n := range nodes {
					// Scrolled to first: what's out of sight can't be pressed.
					ui.Do(func() {
						if !n.Base().Destroyed() {
							n.Base().ScrollIntoView()
						}
					})
					ui.Do(func() {})
					switch n := n.(type) {
					case *mi.Button, *mi.ToggleButton, *mi.Checkbox, *mi.Switch, *mi.SplitButton:
						use(n, (*mt.Element).Activate)
					case *mi.Select:
						var options []string
						ui.Do(func() {
							if !n.Destroyed() {
								options = n.Options()
							}
						})
						for _, o := range options {
							use(n, func(e *mt.Element) { e.SetValue(o) })
						}
					case *mi.Slider, *mi.NumberInput:
						use(n, (*mt.Element).Increment)
					case *mi.TextInput:
						readOnly := false
						ui.Do(func() { readOnly = n.Destroyed() || n.ReadOnly() })
						if !readOnly {
							use(n, func(e *mt.Element) { e.SetValue("typed") })
						}
					case *mi.SearchInput, *mi.PasswordInput:
						use(n, func(e *mt.Element) { e.SetValue("an") })
					}
				}
				t.Logf("%d of %d nodes used", used, len(nodes))
				// Then away, and back: what it left behind shows now.
				for _, item := range []string{"Grid", e.title} {
					ui.Do(func() {
						index := slices.IndexFunc(examples(), func(o example) bool { return o.title == item })
						for _, child := range window.Children() {
							if s, ok := child.(*mi.Sidebar); ok {
								s.SetSelected(index)
							}
						}
					})
				}
				ui.Do(func() {})
			})
		})
	}
}

func TestTreeMoves(t *testing.T) {
	paths := func(entries []*treeEntry) string {
		var out []string
		for _, e := range walk(entries) {
			out = append(out, e.path)
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct {
		moved  []string
		onto   bool
		target string
		want   string
	}{
		{[]string{"README.md"}, true, "docs", "src src/main.rs src/ui src/ui/button.rs src/ui/list.rs src/ui/tree.rs src/app.rs docs docs/guide.md docs/faq.md docs/README.md assets Cargo.toml"},
		{[]string{"src/ui"}, false, "docs", "src src/main.rs src/app.rs ui ui/button.rs ui/list.rs ui/tree.rs docs docs/guide.md docs/faq.md assets Cargo.toml README.md"},
		{[]string{"docs/faq.md", "docs/guide.md"}, false, "", "src src/main.rs src/ui src/ui/button.rs src/ui/list.rs src/ui/tree.rs src/app.rs docs assets Cargo.toml README.md faq.md guide.md"},
		{[]string{"src"}, true, "src/ui", paths(project())}, // Into itself: nothing.
		{[]string{"assets"}, true, "README.md", "src src/main.rs src/ui src/ui/button.rs src/ui/list.rs src/ui/tree.rs src/app.rs docs docs/guide.md docs/faq.md Cargo.toml assets README.md"},
	} {
		got, _ := moveEntries(project(), c.moved, c.onto, c.target)
		if s := paths(got); s != c.want {
			t.Errorf("%v to %q:\n%s\nnot\n%s", c.moved, c.target, s, c.want)
		}
	}
	_, renamed := moveEntries(project(), []string{"src/ui"}, true, "docs")
	if s := renamed("src/ui/list.rs"); s != "docs/ui/list.rs" {
		t.Errorf("a file in a moved folder is %s", s)
	}
}

func TestFlows(t *testing.T) {
	t.Run("a machine's window asks before it closes", func(t *testing.T) {
		run(t, "Windows", func(ui *mt.UI, _ *mi.Window) {
			ui.Count(mt.Text("Edit…"), 2)
			var edit mi.Node
			ui.Do(func() {
				for _, w := range body(ui.Window("mitsuami showcase").Node().(*mi.Window)) {
					if b, ok := w.(*mi.Button); ok && b.Text() == "Edit…" && edit == nil {
						edit = b
					}
				}
			})
			ui.Element(edit).Activate()
			machine := ui.Window("Windows 98")
			ui.Find(mt.Label("Memory (MB)")).Increment()
			ui.Window("Windows 98 (edited)")
			machine.RequestClose()
			ui.Request(mi.ScriptedRequestKindAlert).Choose("Save")
			ui.Until("the window to close", func() bool { return machine.Node().Base().Destroyed() })
			ui.Find(mt.Text("80 MB, 1 CPU"))
		})
	})
	t.Run("the trash", func(t *testing.T) {
		run(t, "Trash", func(ui *mt.UI, _ *mi.Window) {
			ui.Find(mt.Role(mi.A11yRoleListItem, "Notes.txt")).Select()
			ui.Find(mt.Text("Move to Trash")).Activate()
			r := ui.Request(mi.ScriptedRequestKindTrash)
			if len(r.Paths) != 1 || !strings.HasSuffix(r.Paths[0], "Notes.txt") {
				t.Fatalf("it trashes %q", r.Paths)
			}
			r.Finish(mi.RequestOutcomeUnavailable, "")
			ui.Request(mi.ScriptedRequestKindAlert).Choose("Delete")
			ui.Find(mt.Text("Deleted them."))
			ui.Count(mt.Text("Notes.txt"), 0)
		})
	})
	t.Run("menus that follow the page", func(t *testing.T) {
		run(t, "Menus", func(ui *mt.UI, _ *mi.Window) {
			ui.ChooseMenuBarItem("Start")
			ui.Find(mt.Text("Running."))
			ui.MenuBarItem("Machine 1") // Open Recent's.
			ui.ChooseMenuBarItem("Reset")
			ui.Find(mt.Text("Chose Reset."))
			ui.ChooseMenuBarItem("Exit")
			ui.Request(mi.ScriptedRequestKindAlert).Choose("Cancel")
		})
	})
	t.Run("languages", func(t *testing.T) {
		run(t, "Languages", func(ui *mt.UI, _ *mi.Window) {
			ui.Do(func() { mi.SetLanguage("pt-BR") })
			ui.Find(mt.Text("Salvar")).Activate()
			if title := ui.Request(mi.ScriptedRequestKindAlert).Title; !strings.Contains(title, "3") {
				t.Errorf("it says %q", title)
			}
		})
	})
	t.Run("a tree's folder read as it opens", func(t *testing.T) {
		run(t, "Tree", func(ui *mt.UI, _ *mi.Window) {
			ui.Find(mt.Role(mi.A11yRoleTreeItem, "fast remote")).Expand()
			ui.Find(mt.Text("report 2.pdf"))
		})
	})
}

// It renders on a compositor: tests/run-wayland.sh.
func TestGPUSurfaceRenders(t *testing.T) {
	if os.Getenv("GDK_BACKEND") != "wayland" {
		t.Skip("it needs a compositor: tests/run-wayland.sh")
	}
	var s *scene
	watch := onScene
	onScene = func(made *scene) { s = made }
	defer func() { onScene = watch }()
	run(t, "GPU surface", func(ui *mt.UI, _ *mi.Window) {
		ui.Until("30 frames", func() bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.err != nil {
				panic(s.err)
			}
			return s.frames >= 30
		})
	})
	frames := func() (n int) { s.with(func(s *scene) { n = s.frames }); return n }
	before := frames() // The page is gone, and its renderer with it.
	time.Sleep(50 * time.Millisecond)
	if frames() != before {
		t.Error("it still draws after its page went")
	}
}
