package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

func listFolder(folder string) []string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			out = append(out, filepath.Join(folder, e.Name()))
		}
	}
	return out
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// ── File icon ───────────────────────────────────────────────────────────────

func fileIconPage(*mi.Window) mi.Node {
	folder, err := os.UserHomeDir()
	if err != nil {
		folder = string(filepath.Separator)
	}
	iconSizes, size, thumbnails, byName := []float64{16, 32, 64, 128}, 32.0, false, false
	icons := map[*mi.FileIcon]bool{} // Those shown now, and whether each is a folder's.
	set := func(i *mi.FileIcon, isFolder bool) {
		i.SetSize(size)
		i.SetThumbnail(thumbnails)
		switch {
		case !byName:
			i.SetFileLookup(mi.FileLookupDisk)
		case isFolder:
			i.SetFileLookup(mi.FileLookupFolder)
		default:
			i.SetFileLookup(mi.FileLookupFileName)
		}
	}
	update := func() {
		for i, isFolder := range icons {
			if !i.Destroyed() { // Its row can be gone before OnDestroyed says so.
				set(i, isFolder)
			}
		}
	}
	files := mi.Lay(mi.NewListView(mi.ListOptions[string]{Build: func(path string) mi.Node {
		icon, name := mi.NewFileIcon(path), mi.NewText(filepath.Base(path))
		name.SetMaxLines(1)
		icons[icon] = isFolder(path)
		set(icon, icons[icon])
		icon.OnDestroyed(func() { delete(icons, icon) })
		return mi.Lay(listRow(icon, name), mi.Layout{Gap: mi.SpacingSm, AlignItems: mi.AlignCenter})
	}}, listFolder(folder)...), mi.Layout{Grow: 1, MinHeight: mi.Points(160)})
	files.SetListStyle(mi.ListStyleFramed)
	shown := mi.Lay(mi.NewText(folder), mi.Layout{Grow: 1, MinWidth: mi.Points(0)})
	shown.SetMaxLines(1)
	choose := button("Choose Folder…", func() {
		mi.OpenFiles(mi.OpenDialog{Flags: mi.OpenFileDialogFolders, StartFolder: folder}).Then(func(paths []string, _ error) {
			if len(paths) > 0 && !files.Destroyed() {
				folder = paths[0]
				shown.SetText(folder)
				files.SetItems(listFolder(folder)...)
			}
		})
	})
	return mi.Lay(mi.NewColumn(row(mi.SpacingMd, shown, choose),
		row(mi.SpacingMd, selectOf("Size", []string{"Small", "Medium", "Large", "Huge"}, 1, func(i int) { size = iconSizes[i]; update() }),
			captioned(switchOf("Thumbnails", false, func(on bool) { thumbnails = on; update() })),
			captioned(switchOf("By Name", false, func(on bool) { byName = on; update() }))), files),
		mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingMd, Grow: 1})
}

// ── Trash ───────────────────────────────────────────────────────────────────

func itemCount(n int) string { return onOff(n == 1, "1 item", fmt.Sprintf("%d items", n)) }

func trashPage(*mi.Window) mi.Node {
	folder := exampleFolder("mitsuami trash example")
	makeFiles := func() {
		for _, name := range []string{"Notes.txt", "Shopping list.txt", "Draft.md"} {
			makeFile(filepath.Join(folder, name), "This is "+name+".\n")
		}
		_ = os.MkdirAll(filepath.Join(folder, "Old photos"), 0o755)
	}
	makeFiles()
	status, move := mi.NewText(""), mi.NewButton("Move to Trash")
	files := mi.Lay(mi.NewListView(mi.ListOptions[string]{Build: func(path string) mi.Node { return listRow(mi.NewText(filepath.Base(path))) }},
		listFolder(folder)...), mi.Layout{Grow: 1, MinHeight: mi.Points(120)})
	files.SetSelectionMode(mi.SelectionModeMultiple)
	files.SetListStyle(mi.ListStyleFramed)
	enable := func(selected []string) { move.SetEnabled(len(selected) > 0) }
	files.OnSelectionChanged(enable)
	refresh := func() { files.SetItems(listFolder(folder)...); enable(files.Selected()) }
	enable(nil)
	say := func(text string) {
		if !status.Destroyed() { // The page may be gone by the answer.
			status.SetText(text)
			refresh()
		}
	}
	// For a disk without a trash, as Finder and Files do.
	deleteForGood := func(paths []string) {
		mi.ShowAlert(mi.Alert{
			Title: "Delete " + itemCount(len(paths)) + " immediately?", Style: mi.AlertStyleWarning,
			Message: "This disk has no trash. You can't undo this action.",
			Buttons: []mi.AlertButton{{Title: "Delete", Destructive: true}, {Title: "Cancel"}},
		}).Then(func(button int, _ error) {
			if button != 0 {
				say("Nothing was deleted.")
				return
			}
			var errs []error
			for _, p := range paths {
				errs = append(errs, os.RemoveAll(p))
			}
			if err := errors.Join(errs...); err != nil {
				say("Couldn't delete them: " + err.Error())
			} else {
				say("Deleted them.")
			}
		})
	}
	move.OnClicked(func() {
		paths := files.Selected()
		mi.MoveToTrash(paths, nil).Then(func(_ struct{}, err error) {
			var failed *mi.RequestError
			switch {
			case err == nil:
				say("Moved " + itemCount(len(paths)) + " to the trash.")
			case !errors.As(err, &failed):
				say(err.Error())
			case failed.Outcome == mi.RequestOutcomeUnavailable:
				// Those before the one that failed are in the trash already.
				deleteForGood(slices.DeleteFunc(paths, func(p string) bool { _, err := os.Lstat(p); return err != nil }))
			case failed.Outcome == mi.RequestOutcomeCancelled:
				say("Nothing was moved.")
			default:
				say("Couldn't move them to the trash: " + failed.Message)
			}
		})
	})
	return mi.Lay(mi.NewColumn(colored("In "+folder, secondary), files,
		row(mi.SpacingSm, move, button("Refresh", refresh), button("Make Files", func() { makeFiles(); refresh() })), status),
		mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingMd, Grow: 1})
}

// ── Open in another app ─────────────────────────────────────────────────────

func launchPage(window *mi.Window) mi.Node {
	folder, status := exampleFolder("mitsuami launch example"), mi.NewText("")
	said := func(what string) func(struct{}, error) {
		return func(_ struct{}, err error) {
			var failed *mi.RequestError
			text := what + " couldn't be opened: "
			switch {
			case status.Destroyed():
				return
			case err == nil:
				text = "Opened " + what + "."
			case errors.As(err, &failed) && failed.Outcome == mi.RequestOutcomeCancelled:
				text = what + ": cancelled."
			case errors.As(err, &failed) && failed.Outcome == mi.RequestOutcomeUnavailable:
				text = "No app opens " + what + "."
			default:
				text += err.Error()
			}
			status.SetText(text)
		}
	}
	things := column(mi.SpacingSm)
	add := func(title, name string) {
		open := button("Open", func() { mi.OpenPath(filepath.Join(folder, name), window).Then(said(name)) })
		open.SetA11yLabel("Open " + title)
		things.Add(row(mi.SpacingMd, grown(mi.NewText(title)), open))
	}
	for _, f := range [][3]string{
		{"Text file", "Notes.txt", "Opened from mitsuami.\n"},
		{"Web page", "Page.html", "<!doctype html><title>mitsuami</title><h1>Opened from mitsuami</h1>\n"},
		{"Unknown type", "Mystery.mitsuami-unknown", "No app opens this.\n"},
	} {
		makeFile(filepath.Join(folder, f[1]), f[2])
		add(f[0], f[1])
	}
	_ = os.MkdirAll(filepath.Join(folder, "A folder"), 0o755)
	add("Folder", "A folder")
	link := grown(textInput("Address", "https://go.dev", ""))
	open := button("Open Link", func() { mi.OpenURL(link.Text(), window).Then(said(link.Text())) })
	link.OnTextChanged(func(text string) { open.SetEnabled(strings.TrimSpace(text) != "") })
	return mi.Lay(mi.NewColumn(colored("In "+folder, secondary), mi.NewGroup("Files", things),
		mi.NewGroup("Links", row(mi.SpacingSm, link, open)), status), mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingMd})
}

// ── Dragging files out ──────────────────────────────────────────────────────

func fileDragPage(*mi.Window) mi.Node {
	type item struct{ name, kind, file string } // file is what dragging its row carries.
	folder := exampleFolder("mitsuami drag example")
	var all []item
	for _, f := range [][2]string{{"Report.txt", "Plain text"}, {"Budget.csv", "CSV document"}, {"Draft.md", "Markdown"}} {
		path := filepath.Join(folder, f[0])
		makeFile(path, "This is "+f[0]+", dragged out of mitsuami.\n")
		all = append(all, item{f[0], f[1], path})
	}
	photos := filepath.Join(folder, "Holiday photos")
	_ = os.MkdirAll(photos, 0o755)
	all = append(all, item{"Holiday photos", "Folder", photos}, item{"Notes (no file)", "Nothing to drag", ""})
	var files []mi.RowFile[item]
	for _, i := range all {
		if i.file != "" {
			files = append(files, mi.RowFile[item]{Item: i, Path: i.file})
		}
	}
	list := sized(mi.NewListView(mi.ListOptions[item]{Build: func(i item) mi.Node { return listRow(mi.NewText(i.name)) }}, all...), 0, 150)
	table := sized(mi.NewTableView(mi.TableOptions[item]{
		Columns: []mi.TableColumn{{Title: "Name", Flags: mi.TableColumnExpand}, {Title: "Kind", Width: 140}},
		Build:   func(i item, column int) mi.Node { return mi.NewText(onOff(column == 0, i.name, i.kind)) },
	}, all...), 0, 170)
	list.SetRowFiles(files...)
	table.SetRowFiles(files...)
	list.SetSelectionMode(mi.SelectionModeMultiple)
	table.SetSelectionMode(mi.SelectionModeMultiple)
	list.SetListStyle(mi.ListStyleFramed)
	table.SetListStyle(mi.ListStyleFramed)
	// Dragging isn't reachable from the keyboard or a screen reader: another way out.
	status := mi.NewText("")
	copyPaths := button("Copy Paths", func() {
		var paths []string
		for _, i := range list.Selected() {
			if i.file != "" {
				paths = append(paths, i.file)
			}
		}
		mi.SetClipboardText(strings.Join(paths, "\n")).Then(func(_ struct{}, err error) {
			switch {
			case status.Destroyed():
			case err != nil:
				status.SetText("Couldn't copy: " + err.Error())
			default:
				status.SetText(fmt.Sprintf("Copied %d path(s).", len(paths)))
			}
		})
	})
	copyPaths.SetEnabled(false)
	list.OnSelectionChanged(func(selected []item) { copyPaths.SetEnabled(len(selected) > 0) })
	return mi.Lay(mi.NewColumn(colored("In "+folder, secondary), heading("List"), list, row(mi.SpacingSm, copyPaths, status),
		heading("Table"), table), mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingMd, Grow: 1})
}

// ── File drop ───────────────────────────────────────────────────────────────

func fileDropPage(*mi.Window) mi.Node {
	lines, nothing, lastFolder := column(mi.SpacingXs), colored("Nothing yet", secondary), ""
	lines.Add(nothing)
	dropped := func(from string) func(paths []string) {
		return func(paths []string) {
			nothing.SetHidden(true)
			for i, path := range paths { // Newest first, in the order they came.
				line := mi.NewText(from + ": " + path)
				line.SetMaxLines(1)
				lines.Insert(1+i, line)
			}
		}
	}
	zone := func(title, hint string, flags mi.FileDropFlags, extensions ...string) mi.Node {
		g := grown(mi.NewGroup(title, colored(hint, secondary)))
		g.AcceptFiles(flags, extensions...)
		g.OnFilesDropped(dropped(title))
		g.OnFileDropHoverChanged(func(over bool) { g.SetTitle(title + onOff(over, ": release to add", "")) })
		return g
	}
	add := button("Add…", func() {
		mi.OpenFiles(mi.OpenDialog{
			Title: "Add disc images", Flags: mi.OpenFileDialogMultiple, StartFolder: lastFolder,
			Filters: []mi.FileFilter{{Name: "Disc images", Extensions: []string{"iso", "cue"}}, {Name: "All files"}},
		}).Then(func(paths []string, _ error) {
			if len(paths) > 0 && !lines.Destroyed() {
				lastFolder = filepath.Dir(paths[0])
				dropped("Added")(paths)
			}
		})
	})
	return mi.Lay(mi.NewColumn(
		mi.Lay(mi.NewRow(zone("Disc images", "Drop .iso, .cue files or folders here", mi.FileDropFolders, "iso", "cue"),
			zone("Anything", "Drop any file here", mi.FileDropAnyFile)), mi.Layout{Gap: mi.SpacingLg}),
		row(mi.SpacingMd, grown(heading("Dropped")), add), grown(mi.NewScrollView(lines))),
		mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingLg, Grow: 1})
}
