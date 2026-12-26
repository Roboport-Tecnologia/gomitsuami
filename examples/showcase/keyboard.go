package main

import (
	"fmt"
	"slices"
	"strings"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

// ── Keys ────────────────────────────────────────────────────────────────────

// keysPage takes the keys the platform's file manager has: on the list, and what
// the list doesn't use on the column around it. Nothing shows keys taken this way,
// so each command has a button too.
func keysPage(*mi.Window) mi.Node {
	start := []string{"Notes.txt", "Photo.png", "Report.pdf", "Todo.md", "Budget.numbers"}
	files, log := slices.Clone(start), mi.NewText("Focus the list and press a key.")
	search := searchInput("Filter", "Filter")
	list := sized(mi.NewListView(mi.ListOptions[string]{Build: func(name string) mi.Node { return listRow(mi.NewText(name)) }}), 0, 160)
	list.SetSelectionMode(mi.SelectionModeMultiple)
	list.SetListStyle(mi.ListStyleFramed)
	list.SetA11yLabel("Files")

	var onSelection []*mi.Button
	enable := func([]string) {
		for _, b := range onSelection {
			b.SetEnabled(len(list.Selected()) > 0)
		}
	}
	show := func() {
		list.SetItems(slices.DeleteFunc(slices.Clone(files), func(f string) bool {
			return !strings.Contains(strings.ToLower(f), strings.ToLower(search.Text()))
		})...)
		enable(nil)
	}
	selected := func(format string) func() {
		return func() {
			if names := list.Selected(); len(names) > 0 {
				log.SetText(fmt.Sprintf(format, strings.Join(names, ", ")))
			}
		}
	}
	trash := func() {
		gone := list.Selected()
		selected("Moved %s to the Trash.")()
		files = slices.DeleteFunc(files, func(f string) bool { return slices.Contains(gone, f) })
		show()
	}
	preview, rename := selected("Quick Look: %s."), selected("Rename %s.")
	refresh := func() { files = slices.Clone(start); show(); log.SetText("Refreshed.") }

	onSelection = []*mi.Button{button("Move to Trash", trash), button("Quick Look", preview), button("Rename", rename)}
	list.OnSelectionChanged(enable)
	search.OnTextChanged(func(string) { show() })
	column := mi.Lay(mi.NewColumn(search, list,
		row(mi.SpacingSm, onSelection[0], onSelection[1], onSelection[2], button("Refresh", refresh)), log),
		mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingMd})

	onList, onColumn := map[mi.Shortcut]func(){{Key: mi.KeyDelete}: trash}, map[mi.Shortcut]func(){mi.FunctionKey(2, 0): rename, mi.FunctionKey(5, 0): refresh}
	if mi.RunningToolkit() == mi.ToolkitAppkit {
		// Finder renames with Return, and has no Refresh.
		onList = map[mi.Shortcut]func(){{Key: mi.KeyBackspace, Modifiers: mi.ShortcutModifierPrimary}: trash, {Character: ' '}: preview}
		onColumn = nil
	}
	list.SetKeys(keysOf(onList)...)
	list.OnKeyPressed(func(key mi.Shortcut) { onList[key]() })
	column.SetKeys(keysOf(onColumn)...)
	column.OnKeyPressed(func(key mi.Shortcut) { onColumn[key]() })
	show()
	return column
}

func keysOf(actions map[mi.Shortcut]func()) []mi.Shortcut {
	var keys []mi.Shortcut
	for key := range actions {
		keys = append(keys, key)
	}
	return keys
}

// ── Shortcuts ───────────────────────────────────────────────────────────────

// shortcutsPage is a folder browser, whose menus have the keys the platform's file
// manager uses. They're the window's while the page shows.
func shortcutsPage(window *mi.Window) mi.Node {
	var path, trashed []string
	var back, forward [][]string
	log, title := mi.NewText("Nothing chosen yet."), heading("Home")
	list := sized(mi.NewListView(mi.ListOptions[string]{Build: func(name string) mi.Node { return listRow(mi.NewText(name)) }}), 0, 160)
	list.SetA11yLabel("Folders")
	inside := func(name string) string { return strings.Join(append(slices.Clone(path), name), "/") }
	show := func() {
		title.SetText(strings.Join(append([]string{"Home"}, path...), " › "))
		var folders []string
		if levels := [][]string{{"Documents", "Music", "Pictures"}, {"2025", "2026"}, {"Spring", "Autumn"}}; len(path) < len(levels) {
			folders = slices.DeleteFunc(levels[len(path)], func(name string) bool { return slices.Contains(trashed, inside(name)) })
		}
		list.SetItems(folders...)
	}
	visit := func(to []string) {
		back, forward, path = append(back, path), nil, to
		show()
	}
	enter := func(name string) { visit(append(slices.Clone(path), name)) }
	step := func(from, to *[][]string) func() {
		return func() {
			if last := len(*from) - 1; last >= 0 {
				*to = append(*to, path)
				path, *from = (*from)[last], (*from)[:last]
				show()
			}
		}
	}
	list.OnActivated(enter)

	key := func(k mi.Key, m mi.ShortcutModifierFlags) mi.Shortcut { return mi.Shortcut{Key: k, Modifiers: m} }
	alt, command := mi.ShortcutModifierAlt, mi.ShortcutModifierPrimary
	goBack, goForward, goUp, goHome := key(mi.KeyLeft, alt), key(mi.KeyRight, alt), key(mi.KeyUp, alt), key(mi.KeyHome, alt)
	toTrash, rename := key(mi.KeyDelete, 0), mi.FunctionKey(2, 0)
	if mi.RunningToolkit() == mi.ToolkitAppkit {
		goBack, goForward, goUp = primary('['), primary(']'), key(mi.KeyUp, command)
		goHome = mi.Shortcut{Character: 'h', Modifiers: command | mi.ShortcutModifierShift}
		toTrash, rename = key(mi.KeyBackspace, command), mi.Shortcut{} // Finder has none to rename.
	}
	item := func(title string, shortcut mi.Shortcut, action func(), enabled func() bool) mi.MenuItem {
		return mi.MenuItem{Title: title, Shortcut: shortcut, Action: action, Update: func(m *mi.MenuItem) { m.Disabled = !enabled() }}
	}
	chosen, below := func() bool { return len(list.Selected()) > 0 }, func() bool { return len(path) > 0 }
	window.SetMenuBar(
		mi.Submenu{Title: "File", Items: []mi.MenuEntry{
			// Without a key of its own: the list opens a row on Return itself.
			item("Open", mi.Shortcut{}, func() { enter(list.Selected()[0]) }, chosen),
			item("Move to Trash", toTrash, func() {
				for _, name := range list.Selected() {
					trashed = append(trashed, inside(name))
				}
				log.SetText("Moved to the Trash.")
				show()
			}, chosen),
			item("Rename…", rename, func() { log.SetText("Rename " + strings.Join(list.Selected(), ", ") + ".") }, chosen),
		}},
		mi.Submenu{Title: "Go", Items: []mi.MenuEntry{
			item("Back", goBack, step(&back, &forward), func() bool { return len(back) > 0 }),
			item("Forward", goForward, step(&forward, &back), func() bool { return len(forward) > 0 }),
			item("Enclosing Folder", goUp, func() { visit(slices.Clone(path[:len(path)-1])) }, below),
			mi.MenuSeparator{},
			item("Home", goHome, func() { visit(nil) }, below),
		}})
	show()
	root := mi.Lay(mi.NewColumn(title, list, log), mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingMd})
	clearMenus(root, window)
	return root
}

// ── Focus ───────────────────────────────────────────────────────────────────

// parts is a file name's length in characters as people see them, and where its
// extension's dot is.
func parts(name string) (length, stem int) {
	length = mi.CountGraphemes(name)
	if dot := strings.LastIndex(name, "."); dot > 0 {
		return length, mi.CountGraphemes(name[:dot])
	}
	return length, length
}

func focusPage(window *mi.Window) mi.Node {
	name, email, status := textInput("Name", "", "Name"), textInput("Email", "", "Email"), colored("", secondary)
	save := roleOf(button("Save", func() {
		switch {
		case strings.TrimSpace(name.Text()) == "":
			status.SetText("A name is needed.")
			name.Focus()
		case strings.TrimSpace(email.Text()) == "":
			status.SetText("An email address is needed.")
			email.Focus()
		default:
			status.SetText("Saved.")
		}
	}), mi.ButtonRoleDefault)

	field := textInput("File name", "🌅 Sunrise.2026.jpeg", "")
	selection := func(from func(length, stem int) (int, int)) func() {
		return func() { field.SelectText(from(parts(field.Text()))) }
	}

	file := grown(mi.NewText("Quarterly report.pdf"))
	rename, closeRename := onlyWindow(func() *mi.Window {
		var dialog *mi.Window
		draft := textInput("New name", file.Text(), "")
		commit := func() {
			if strings.TrimSpace(draft.Text()) != "" {
				file.SetText(draft.Text())
				dialog.Close()
			}
		}
		ok := roleOf(button("Rename", commit), mi.ButtonRoleDefault)
		draft.OnTextChanged(func(text string) { ok.SetEnabled(strings.TrimSpace(text) != "") })
		draft.OnSubmitted(commit)
		dialog = mi.NewWindowWith(mi.WindowOptions{Title: "Rename", Size: mi.Size{Width: 360}},
			mi.Lay(mi.NewColumn(mi.NewText("New name:"), draft,
				buttonsRow(roleOf(button("Cancel", func() { dialog.Close() }), mi.ButtonRoleCancel), ok)),
				mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingMd}))
		dialog.SetModal(window, mi.ModalityOwner)
		_, stem := parts(draft.Text())
		draft.SelectText(0, stem) // It's focused as the dialog opens.
		return dialog
	})
	root := mi.Lay(mi.NewColumn(
		mi.NewGroup("Focus a field", column(mi.SpacingSm, name, email,
			row(mi.SpacingSm, button("Focus Name", name.Focus), button("Focus Email", email.Focus), save, status))),
		mi.NewGroup("Select part of a field", column(mi.SpacingSm, field, row(mi.SpacingSm,
			button("Select Name", selection(func(_, stem int) (int, int) { return 0, stem })),
			button("Select Extension", selection(func(length, stem int) (int, int) { return min(stem+1, length), length })),
			button("Select All", selection(func(length, _ int) (int, int) { return 0, length }))))),
		mi.NewGroup("Focus as a dialog opens", row(mi.SpacingMd, file, button("Rename…", rename)))),
		mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingLg})
	root.OnDestroyed(closeRename)
	return root
}
