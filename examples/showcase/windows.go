package main

import (
	"fmt"
	"math"
	"slices"
	"time"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

// ── Toolbar ─────────────────────────────────────────────────────────────────

func toolbarPage(window *mi.Window) mi.Node {
	long := "Couldn't start the player: /Applications/2ksbox.app/Contents/MacOS/player exited with status 1 before its window opened."
	status, count, machines := sized(mi.NewText("Ready"), 0, 0), mi.NewText("No machines yet."), 0
	status.SetMaxLines(1)
	status.SetMaxWidth(mi.Points(320))
	status.SetTooltip("Ready")
	say := func(text string) func() { return func() { status.SetText(text); status.SetTooltip(text) } }
	download := mi.Lay(mi.NewToolbarItem(row(mi.SpacingSm, spinner("Downloading presets", true), mi.NewText("Downloading presets… 12 MB"))),
		mi.Layout{Hidden: true})
	var toggle *mi.Button
	toggle = button("Start a download", func() {
		busy := download.Hidden()
		download.SetHidden(!busy)
		toggle.SetText(onOff(busy, "Stop the download", "Start a download"))
	})
	bar := []mi.Node{download, mi.NewToolbarItem(status), mi.NewToolbarItem(button("New machine", func() {
		machines++
		count.SetText(onOff(machines == 1, "1 machine.", fmt.Sprintf("%d machines.", machines)))
	}))}
	window.Add(bar...)
	root := mi.Lay(mi.NewColumn(count, row(mi.SpacingMd, toggle, button("Long status", say(long)), button("Short status", say("Ready")))),
		mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingLg})
	root.OnDestroyed(func() {
		for _, item := range bar {
			item.Base().Destroy()
		}
	})
	return root
}

// ── Menus ───────────────────────────────────────────────────────────────────

func primary(key rune) mi.Shortcut {
	return mi.Shortcut{Character: key, Modifiers: mi.ShortcutModifierPrimary}
}

// clearMenus takes a page's menus out of its window as the page goes. The window
// may be gone already, as the app ends.
func clearMenus(page *mi.Container, window *mi.Window) {
	page.OnDestroyed(func() {
		if !window.Destroyed() {
			window.SetMenuBar()
		}
	})
}

// onlyWindow opens a window, or brings forward the one it opened that's still there.
func onlyWindow(open func() *mi.Window) (show func(), closeIt func()) {
	var w *mi.Window
	return func() {
			if w != nil && !w.Destroyed() {
				w.Present()
			} else {
				w = open()
			}
		}, func() {
			if w != nil {
				w.Destroy()
			}
		}
}

// menusPage has a launcher's menus: the app's, in every window but dialogs, and its
// window's own. Where they show is the platform's.
func menusPage(window *mi.Window) mi.Node {
	running, sidebar, large, recent := false, true, false, []string(nil)
	state, view, log := mi.NewText("Stopped."), mi.NewText(""), mi.NewText("Nothing chosen yet.")
	say := func(what string) func() { return func() { log.SetText("Chose " + what + ".") } }
	showView := func() {
		view.SetText("Sidebar " + onOff(sidebar, "shown", "hidden") + ", zoom " + onOff(large, "large", "small") + ".")
	}
	dialog := func(title string, children ...mi.Node) *mi.Window {
		return mi.NewWindow(title, mi.Lay(mi.NewColumn(children...), mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingMd}))
	}
	edit, closeEditor := onlyWindow(func() *mi.Window {
		w := dialog("Editor", textInput("Notes", "", "Notes"))
		w.SetMenuBar(mi.Submenu{Title: "Format", Items: []mi.MenuEntry{mi.MenuItem{Title: "Bold", Action: say("Bold"), Shortcut: primary('b')}}})
		return w
	})
	settings, closeSettings := onlyWindow(func() *mi.Window {
		var w *mi.Window
		done := button("Close", func() { w.Close() })
		done.SetRole(mi.ButtonRoleCancel)
		w = dialog("Settings", mi.NewText("No menus here on Windows, GNOME and KDE."), mi.NewRow(done))
		w.SetModal(nil, mi.ModalityApplication)
		return w
	})
	mi.SetMenuBar(
		mi.Submenu{Title: "File", Items: []mi.MenuEntry{
			mi.MenuItem{Title: "Edit Notes…", Action: edit, Shortcut: primary('e')},
			mi.Submenu{Title: "Open Recent", Update: func(m *mi.Submenu) { m.Items, m.Hidden = items(recent...), len(recent) == 0 }},
			mi.MenuSeparator{},
			mi.MenuItem{Title: "Settings…", Action: settings, Role: mi.MenuRoleSettings},
			mi.MenuItem{Title: "Exit", Role: mi.MenuRoleQuit, Action: func() {
				mi.ShowAlert(mi.Alert{Title: "Quit the launcher?", Buttons: mi.Buttons("Quit", "Cancel")}).Then(func(button int, _ error) {
					if button == 0 {
						mi.Exit()
					}
				})
			}},
		}},
		mi.Submenu{Title: "Help", Items: []mi.MenuEntry{mi.MenuItem{Title: "About the Launcher", Action: say("About"), Role: mi.MenuRoleAbout}}})
	zoom := func(title string, to bool) mi.MenuItem {
		return mi.MenuItem{Title: title, Action: func() { large = to; showView() }, Update: func(m *mi.MenuItem) { m.Check = mi.Radio(large == to) }}
	}
	window.SetMenuBar(
		mi.Submenu{Title: "Machine", Items: []mi.MenuEntry{
			mi.MenuItem{Shortcut: primary('r'), Action: func() {
				if running = !running; running {
					recent = append([]string{fmt.Sprint("Machine ", len(recent)+1)}, recent...)
				}
				state.SetText(onOff(running, "Running.", "Stopped."))
			}, Update: func(m *mi.MenuItem) { m.Title = onOff(running, "Pause", "Start") }},
			mi.MenuItem{Title: "Reset", Action: say("Reset"), Update: func(m *mi.MenuItem) { m.Hidden = !running }},
		}},
		mi.Submenu{Title: "View", Items: []mi.MenuEntry{
			mi.MenuItem{
				Title: "Show Sidebar", Action: func() { sidebar = !sidebar; showView() },
				Update: func(m *mi.MenuItem) { m.Check = mi.Checked(sidebar) },
			},
			mi.MenuSeparator{},
			zoom("Small", false), zoom("Large", true),
		}})
	showView()
	root := mi.Lay(mi.NewColumn(state, view, log), mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingMd})
	clearMenus(root, window)
	root.OnDestroyed(func() {
		closeEditor()
		closeSettings()
		mi.SetMenuBar()
	})
	return root
}

// ── Context menu ────────────────────────────────────────────────────────────

type machine struct {
	id   int
	name string
}

func machineKey(m machine) any { return m.id }

func machineRow(children ...mi.Node) *mi.Container {
	return mi.Lay(row(mi.Points(8), children...), mi.Layout{Padding: mi.Symmetric(mi.Points(0), mi.Points(8)), Height: mi.Points(28)})
}

func contextMenuPage(*mi.Window) mi.Node {
	said := grown(mi.NewText("Nothing chosen yet"))
	say := func(title, what string) mi.MenuItem {
		return mi.MenuItem{Title: title, Action: func() { said.SetText(what) }}
	}
	inside := mi.NewButton("Button")
	inside.SetContextMenu(say("The Button's Item", "The button's item"))
	box := mi.Lay(row(mi.SpacingMd, said, inside), mi.Layout{Padding: mi.SpacingMd})
	box.SetContextMenu(say("The Box's Item", "The box's item"))
	return page(contextMachines(), contextSelection(),
		column(mi.SpacingSm, heading("A box and a button"), box, textInput("Plain", "", "The platform's own menu")))
}

// Rows with a menu each, built as it opens from the state then.
func contextMachines() mi.Node {
	all := []machine{{1, "Windows 98"}, {2, "Windows 2000"}, {3, "Windows XP"}}
	running, byNewest, details := 0, false, false
	type labels struct{ number, state *mi.Text }
	shown := map[int]labels{}
	var list *mi.ListView[machine]
	refresh := func() {
		ordered := slices.Clone(all)
		slices.SortFunc(ordered, func(a, b machine) int {
			if byNewest {
				return b.id - a.id
			}
			return slices.Compare([]byte(a.name), []byte(b.name))
		})
		list.SetItems(ordered...)
		for id, l := range shown {
			if l.number.Destroyed() {
				delete(shown, id)
				continue
			}
			l.number.SetHidden(!details)
			l.state.SetHidden(running != id)
		}
	}
	menu := func(m machine) []mi.MenuEntry {
		is := running == m.id
		do := func(f func()) func() { return func() { f(); refresh() } }
		return []mi.MenuEntry{
			mi.MenuItem{Title: onOff(is, "Stop", "Start"), Action: do(func() {
				if running = m.id; is {
					running = 0
				}
			})},
			mi.MenuItem{Title: "Duplicate", Action: do(func() {
				next := slices.MaxFunc(all, func(a, b machine) int { return a.id - b.id }).id + 1
				all = append(all, machine{next, m.name + " copy"})
			})},
			mi.MenuSeparator{},
			mi.Submenu{Title: "Sort By", Items: []mi.MenuEntry{
				mi.MenuItem{Title: "Name", Check: mi.Radio(!byNewest), Action: do(func() { byNewest = false })},
				mi.MenuItem{Title: "Newest", Check: mi.Radio(byNewest), Action: do(func() { byNewest = true })},
			}},
			mi.MenuItem{Title: "Show Details", Check: mi.Checked(details), Action: do(func() { details = !details })},
			mi.MenuSeparator{},
			mi.MenuItem{Title: "Delete", Disabled: is, Action: do(func() {
				all = slices.DeleteFunc(all, func(o machine) bool { return o.id == m.id })
			})},
		}
	}
	list = sized(mi.NewListView(mi.ListOptions[machine]{Key: machineKey, Build: func(m machine) mi.Node {
		l := labels{caption(fmt.Sprintf("#%d", m.id)), caption("Running")}
		l.number.SetHidden(!details)
		l.state.SetHidden(running != m.id)
		shown[m.id] = l
		r := machineRow(grown(mi.NewText(m.name)), l.number, l.state)
		r.BuildContextMenu(func() []mi.MenuEntry { return menu(m) })
		return r
	}}), 0, 160)
	refresh()
	return column(mi.SpacingSm, heading("Machines"), list)
}

// Menus that act on the selection, as it is when each opens.
func contextSelection() mi.Node {
	var list *mi.ListView[machine]
	list = sized(mi.NewListView(mi.ListOptions[machine]{Key: machineKey, Build: func(m machine) mi.Node {
		r := machineRow(mi.NewText(m.name))
		r.BuildContextMenu(func() []mi.MenuEntry {
			doomed, title := list.Selected(), "Delete "+m.name
			if !slices.Contains(doomed, m) {
				doomed = []machine{m}
			} else if len(doomed) > 1 {
				title = fmt.Sprintf("Delete %d Machines", len(doomed))
			}
			return []mi.MenuEntry{mi.MenuItem{Title: title, Action: func() { list.RemoveItems(doomed...) }}}
		})
		return r
	}}, machine{1, "Windows 98"}, machine{2, "Windows XP"}, machine{3, "Windows 7"}), 0, 120)
	list.SetSelectionMode(mi.SelectionModeMultiple)
	return column(mi.SpacingSm, heading("The selection"), list)
}

// ── Popover ─────────────────────────────────────────────────────────────────

func popoverPage(*mi.Window) mi.Node {
	name, status := "feature/popover", mi.NewText("")
	branches := mi.Lay(mi.NewPopover(heading("Branches"), mi.NewText("main"), mi.NewText("develop"), mi.NewText("release/2026.22")),
		mi.Layout{Gap: mi.SpacingSm})
	draft := sized(textInput("Name", "", ""), 240, 0) // Applied only by its button.
	rename := mi.Lay(mi.NewPopover(draft), mi.Layout{Gap: mi.SpacingSm})
	show := func(bool) {
		switch {
		case branches.Shown():
			status.SetText("Branches open: click outside or press Escape.")
		case rename.Shown():
			status.SetText("Rename open: Escape cancels.")
		default:
			status.SetText("The branch is " + name + ".")
		}
	}
	set := func(p *mi.Popover, on bool) { p.SetShown(on); show(on) }
	rename.Add(button("Rename", func() { name = draft.Text(); set(rename, false) }),
		button("Close and Reopen", func() {
			set(rename, false)
			mi.After(100*time.Millisecond, func() {
				if !rename.Destroyed() {
					set(rename, true)
				}
			})
		}))
	branches.OnShownChanged(show) // The user dismissed one.
	rename.OnShownChanged(show)
	show(false)
	return mi.Lay(mi.NewColumn(
		mi.NewRow(button("Contains in", func() { set(branches, true) }), branches),
		mi.NewRow(button("Rename…", func() { draft.SetText(name); set(rename, true) }), rename), status),
		mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingLg, AlignItems: mi.AlignStart})
}

// ── Tooltip ─────────────────────────────────────────────────────────────────

func tipped[N mi.Node](node N, tip string) N {
	node.Base().SetTooltip(tip)
	return node
}

func tooltipPage(*mi.Window) mi.Node {
	long := "Couldn't start the player: /Applications/2ksbox.app/Contents/MacOS/player exited with status 1 before its window opened."
	status := sized(tipped(mi.NewText(long), long), 320, 0)
	status.SetMaxLines(1)
	blue := mi.NewImage()
	blue.SetLabel("A blue square")
	blue.SetPixels(mi.Pixels{Width: 2, Height: 2, Scale: 0.1, Pix: slices.Repeat([]byte{40, 90, 200, 255}, 4)})

	running := false
	var play *mi.Button
	play = tipped(button("Play", func() {
		running = !running
		play.SetText(onOff(running, "Stop", "Play"))
		play.SetTooltip(onOff(running, "Stops the machine", "Starts the machine"))
	}), "Starts the machine")
	hover := tipped(mi.NewText("Hover me"), "Here I am")
	return page(section("A long status", status),
		section("On controls", row(mi.SpacingMd, tipped(mi.NewButton("Play"), "Starts the machine"),
			tipped(mi.NewCheckbox("Sound"), "Emulates a Sound Blaster 16"), tipped(number("Memory", 16, 512, 16, 64), "Memory in MB"),
			tipped(blue, "An image")),
			tipped(mi.Lay(mi.NewColumn(mi.NewText("A box"), mi.NewText("with two lines")),
				mi.Layout{Padding: mi.SpacingMd, Gap: mi.SpacingXs}), "The whole box has a tooltip, where its children have none")),
		section("Changing", row(mi.SpacingMd, play,
			captioned(switchOf("Tooltip", true, func(on bool) { hover.SetTooltip(onOff(on, "Here I am", "")) })), hover)))
}

// ── Hover ───────────────────────────────────────────────────────────────────

func hoverPage(*mi.Window) mi.Node {
	state := mi.NewText("Not hovered")
	box := mi.Lay(row(mi.SpacingMd, state, mi.NewButton("Inside")), mi.Layout{Padding: mi.SpacingMd})
	box.OnHoverChanged(func(over bool) { state.SetText(onOff(over, "Hovered", "Not hovered")) })

	started := mi.NewText("Nothing started")
	list := sized(mi.NewListView(mi.ListOptions[machine]{Key: machineKey, Build: func(m machine) mi.Node {
		start := func() { started.SetText("Started " + m.name) }
		b := mi.Lay(button("Start", start), mi.Layout{Hidden: true})
		r := mi.Lay(row(mi.SpacingMd, grown(mi.NewText(m.name)), b),
			mi.Layout{Padding: mi.Symmetric(mi.Points(0), mi.SpacingSm), Height: mi.Points(32)})
		r.OnHoverChanged(func(over bool) { b.SetHidden(!over) })
		r.SetContextMenu(mi.MenuItem{Title: "Start", Action: start}) // For the keyboard too.
		return r
	}}, machine{1, "Windows 98"}, machine{2, "Windows XP"}, machine{3, "Windows 2000"}), 320, 120)

	label, field := mi.NewText("Windows 98"), mi.Lay(textInput("Name", "Windows 98", ""), mi.Layout{Hidden: true})
	field.OnSubmitted(func() {
		label.SetText(field.Text())
		field.SetHidden(true)
		label.SetHidden(false)
	})
	rename := row(mi.SpacingMd, label, field, mi.NewButton("Inside"))
	rename.OnDoubleClicked(func() {
		field.SetText(label.Text())
		label.SetHidden(true)
		field.SetHidden(false)
		field.Focus()
	})

	// A hint over a text area's first line, where this platform starts it, as an
	// app lays one where the text area shows no placeholder.
	insets := mi.GetPlatformMetrics().TextAreaInsets
	area, hint := grown(textArea("Message", "", 3)), mi.Lay(mi.NewColumn(colored("Write a message", mi.SemanticColorPlaceholder)), mi.Layout{
		Position: mi.PositionAbsolute, Inset: mi.Edges{Top: mi.Points(insets.Top).Length(), Start: mi.Points(insets.Start).Length()},
	})
	hint.SetClickThrough(true)
	area.OnTextChanged(func(text string) { hint.SetHidden(text != "") })
	return page(section("A box and a button inside", box), section("Rows", list, started), section("Double-click to rename", rename),
		section("A hint over a text area", sized(mi.NewColumn(area, hint), 320, 100),
			row(mi.SpacingMd, mi.NewText("Clicks pass through"), switchOf("Clicks pass through", true, hint.SetClickThrough))))
}

// ── Windows ─────────────────────────────────────────────────────────────────

type machineSettings struct{ memory, cpus int }

func windowsPage(launcher *mi.Window) mi.Node {
	open := map[*mi.Window]bool{} // The page's windows, which go with it.
	track := func(w *mi.Window) *mi.Window {
		open[w] = true
		w.OnDestroyed(func() { delete(open, w) })
		return w
	}
	openAs := selectOf("Open machines as", []string{"Plain windows", "Blocking this window", "Blocking the app"}, 1, nil)
	about, _ := onlyWindow(func() *mi.Window {
		return track(mi.NewWindow("About", mi.Lay(mi.NewColumn(heading("mitsuami"), mi.NewText("Windows opened while the app runs.")),
			mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingSm})))
	})
	machineOf := func(name string, saved machineSettings) mi.Node {
		summary := mi.NewText("")
		show := func() { summary.SetText(fmt.Sprintf("%d MB, %d CPU", saved.memory, saved.cpus)) }
		var edit *mi.Button
		edit = button("Edit…", func() {
			edit.SetEnabled(false)
			track(machineWindow(name, &saved, openAs.Selected(), launcher, track, show)).OnDestroyed(func() {
				if !edit.Destroyed() {
					edit.SetEnabled(true)
				}
			})
		})
		show()
		return row(mi.SpacingMd, grown(mi.NewText(name)), summary, edit)
	}
	root := mi.Lay(mi.NewColumn(styled("Machines", mi.TextStyleTitle), row(mi.SpacingMd, mi.NewText("Open machines as"), openAs),
		machineOf("Windows 98", machineSettings{64, 1}), machineOf("Windows XP", machineSettings{256, 2}),
		mi.Lay(mi.NewRow(button("About", about)), mi.Layout{JustifyContent: mi.JustifyEnd})),
		mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingMd})
	root.OnDestroyed(func() {
		for w := range open {
			w.Destroy()
		}
	})
	return root
}

func buttonsRow(children ...mi.Node) mi.Node {
	return mi.Lay(mi.NewRow(children...), mi.Layout{Gap: mi.SpacingSm, JustifyContent: mi.JustifyEnd})
}

func roleOf(b *mi.Button, role mi.ButtonRole) *mi.Button { b.SetRole(role); return b }

// machineWindow edits a machine in a window of its own: what the form shows is
// apart from what's saved until Save. Closing it with changes asks first.
func machineWindow(name string, saved *machineSettings, openAs int, launcher *mi.Window,
	track func(*mi.Window) *mi.Window, savedChanged func(),
) *mi.Window {
	form := *saved
	var window *mi.Window
	memory, cpus := number("Memory (MB)", 16, 512, 16, float64(form.memory)), grown(mi.NewText(""))
	note := mi.NewText("Changes take effect the next time the machine starts.")
	save := func() { *saved = form; savedChanged(); window.Close() }
	saveButton := roleOf(button("Save", save), mi.ButtonRoleDefault)
	changed := func() {
		edited := form != *saved
		window.SetTitle(name + onOff(edited, " (edited)", ""))
		cpus.SetText(fmt.Sprintf("Processors: %d", form.cpus))
		note.SetHidden(!edited)
		saveButton.SetEnabled(edited)
	}
	memory.OnNumberChanged(func(v float64) { form.memory = int(math.Round(v)); changed() })
	closing := func() {
		if form == *saved {
			window.Close()
			return
		}
		mi.ShowAlert(mi.Alert{
			Title: "Save the changes to " + name + "?", Message: "Your changes are lost if you don't save them.",
			Style: mi.AlertStyleWarning, Window: window, Buttons: mi.Buttons("Save", "Don't Save", "Cancel"),
		}).Then(func(button int, _ error) {
			switch button {
			case 0:
				save()
			case 1:
				window.Close()
			}
		})
	}
	// A dialog on this window: OK copies its draft back, and anything else drops it.
	advanced, closeAdvanced := onlyWindow(func() *mi.Window {
		var dialog *mi.Window
		draft := number("Processors", 1, 16, 0, float64(form.cpus))
		dialog = track(mi.NewWindow("Advanced", mi.Lay(mi.NewColumn(row(mi.SpacingMd, mi.NewText("Processors"), draft),
			buttonsRow(roleOf(button("Cancel", func() { dialog.Close() }), mi.ButtonRoleCancel),
				roleOf(button("OK", func() { form.cpus = int(math.Round(draft.Value())); changed(); dialog.Close() }), mi.ButtonRoleDefault))),
			mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingLg})))
		dialog.SetModal(window, mi.ModalityOwner)
		return dialog
	})
	maximized := switchOf("Maximized", false, func(on bool) { window.SetMaximized(on) })
	content := mi.Lay(mi.NewColumn(row(mi.SpacingMd, mi.NewText("Memory (MB)"), memory), row(mi.SpacingMd, cpus, button("Advanced…", advanced)),
		row(mi.SpacingMd, mi.NewText("Maximized"), maximized, mi.NewText("Resizable"),
			switchOf("Resizable", true, func(on bool) { window.SetResizable(on) })),
		note, buttonsRow(roleOf(button("Cancel", closing), mi.ButtonRoleCancel), saveButton)),
		mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingLg})
	// A dialog is as tall as what it shows. A plain window has a size of its own:
	// macOS can open it as a tab of the launcher, which would follow its height.
	options := mi.WindowOptions{Title: name, Size: mi.Size{Width: 360, Height: 260}}
	if openAs > 0 {
		options.Size.Height, options.Sizing = 0, mi.WindowSizingFollowContentHeight
	}
	window = mi.NewWindowWith(options, content)
	switch openAs {
	case 1:
		window.SetModal(launcher, mi.ModalityOwner)
	case 2:
		window.SetModal(launcher, mi.ModalityApplication)
	}
	window.OnCloseRequested(closing)
	window.OnMaximizedChanged(maximized.SetChecked)
	window.OnDestroyed(closeAdvanced)
	changed()
	return window
}
