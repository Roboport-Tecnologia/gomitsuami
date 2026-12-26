package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

// ── Group ───────────────────────────────────────────────────────────────────

func groupPage(*mi.Window) mi.Node {
	option := platformTweaks{
		macos: tweak{"AppKit: titlePosition puts the heading at the bottom of the box.", appKit("setTitlePosition:", 5)},
		gtk:   tweak{"GTK: the activatable class highlights the card under the pointer.", gtkCall("gtk_widget_add_css_class", "activatable")},
		kde: tweak{"Qt Quick: hiding its background draws the group box without its frame.", func(box uintptr) {
			if background := qtObject(box, "background"); background != 0 {
				setQt(background, "visible", false)
			}
		}},
		windows: tweak{"WinUI: CornerRadius squares the card's corners.", winUI("CornerRadius", "0")},
	}
	groups := []*mi.Group{
		mi.Lay(mi.NewGroup("CD drive", row(mi.SpacingMd,
			grown(mi.NewColumn(heading("Total Annihilation (1997)"), colored("ISO image", secondary))), mi.NewButton("Eject"))),
			mi.Layout{Padding: mi.SpacingSm}), // On top of the platform's own margins.
		mi.Lay(mi.NewGroup("Machine", row(mi.SpacingMd, grown(mi.NewText("Memory (MB)")), number("Memory", 16, 512, 16, 64)),
			checkbox("Start with sound", false), checkbox("Pause in the background", false)), mi.Layout{Gap: mi.SpacingSm}),
		tweaked(mi.NewGroup("A platform option", mi.NewText(option.here().about)), option),
	}
	titles := []string{"CD drive", "Machine", "A platform option"}
	return mi.Lay(mi.NewColumn(captioned(switchOf("Show headings", true, func(on bool) {
		for i, g := range groups {
			g.SetTitle(onOff(on, titles[i], ""))
		}
	})), groups[0], groups[1], groups[2]), mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingLg})
}

// ── Grid ────────────────────────────────────────────────────────────────────

func gridPage(*mi.Window) mi.Node {
	tile := func(text string, l mi.Layout) *mi.Group { return mi.Lay(mi.NewGroup("", mi.NewText(text)), l) }
	third := []mi.Tracker{mi.Fr(1), mi.Fr(1), mi.Fr(1)}
	placed := mi.Lay(mi.NewGrid(third,
		tile("Across all three columns", mi.Layout{GridColumn: mi.GridPlacement{Span: 3}}),
		tile("Two rows tall", mi.Layout{GridRow: mi.GridPlacement{Span: 2}}),
		tile("Next in the flow", mi.Layout{}),
		tile("In the last column", mi.Layout{GridColumn: mi.GridPlacement{Start: -2}}),
		tile("Under it, in the flow", mi.Layout{})),
		mi.Layout{Gap: mi.SpacingSm, GridRows: []mi.Tracker{mi.MaxContent, mi.Points(60), mi.Points(60)}})
	widened := tile("Widened", mi.Layout{})
	span := slider("Columns the first tile takes", 1, 3, 1, 1)
	span.OnNumberChanged(func(v float64) { widened.SetGridColumn(mi.GridPlacement{Span: int(math.Round(v))}) })
	return page(
		section("A form", form(mi.Fr(1), mi.NewText("Name"), textInput("Name", "", ""),
			mi.NewText("Email address"), textInput("Email address", "", ""),
			mi.NewText("Role"), selectOf("Role", []string{"Reader", "Editor", "Owner"}, 0, nil))),
		section("Placed by line and span", placed),
		section("Try it", span, mi.Lay(mi.NewGrid(third, widened, tile("Two", mi.Layout{}), tile("Three", mi.Layout{}),
			tile("Four", mi.Layout{}), tile("Five", mi.Layout{})), mi.Layout{Gap: mi.SpacingSm})))
}

// ── Separator ───────────────────────────────────────────────────────────────

func verticalLine() *mi.Separator {
	return mi.With(mi.NewSeparator(), func(s *mi.Separator) { s.SetOrientation(mi.OrientationVertical) })
}

func separatorPage(*mi.Window) mi.Node {
	line := verticalLine()
	bar := mi.Lay(mi.NewRow(mi.NewButton("Back"), mi.NewButton("Forward"), line, mi.NewButton("Reload")),
		mi.Layout{Gap: mi.SpacingSm, AlignSelf: mi.AlignStart})
	turn := switchOf("Buttons in a column", false, func(on bool) {
		if on {
			bar.SetDirection(mi.LayoutDirectionColumn)
			line.SetOrientation(mi.OrientationHorizontal)
		} else {
			bar.SetDirection(mi.LayoutDirectionRow)
			line.SetOrientation(mi.OrientationVertical)
		}
	})
	option := platformTweaks{
		macos: tweak{"AppKit: transparent keeps the separator's room but draws nothing.", appKit("setTransparent:", 1)},
		gtk: tweak{"GTK: the spacer class keeps the separator's room but draws nothing, as libadwaita spaces groups.",
			gtkCall("gtk_widget_add_css_class", "spacer")},
		kde:     tweak{"Kirigami: the light weight, as inside lists and cards.", qtSet("weight", 0)},
		windows: tweak{"WinUI: none; Fluent's divider is a plain line.", nil},
	}
	return page(
		section("Between groups", mi.NewCheckbox("Start with sound"), mi.NewCheckbox("Pause in the background"),
			mi.NewSeparator(), mi.NewCheckbox("Check for updates"), mi.NewSeparator(),
			mi.Lay(mi.NewRow(mi.NewButton("Cut"), mi.NewButton("Copy"), mi.NewButton("Paste"), verticalLine(),
				mi.NewButton("Undo"), mi.NewButton("Redo")), mi.Layout{Gap: mi.SpacingSm})),
		section("Try it", captioned(turn), bar),
		platformOption(option, mi.NewText("Plain"), mi.NewSeparator(), mi.NewText("Tweaked"), tweaked(mi.NewSeparator(), option)))
}

// ── List ────────────────────────────────────────────────────────────────────

var fruit = []string{"Apple", "Banana", "Cherry", "Date", "Elderberry", "Fig", "Grape", "Honeydew", "Kiwi", "Lemon", "Mango", "Nectarine"}

func selectionMode(several bool) mi.SelectionMode {
	if several {
		return mi.SelectionModeMultiple
	}
	return mi.SelectionModeSingle
}

func listPage(*mi.Window) mi.Node {
	list := func(style mi.ListStyle) *mi.ListView[string] {
		l := sized(mi.NewListView(mi.ListOptions[string]{Build: func(s string) mi.Node { return listRow(mi.NewText(s)) }}, fruit...), 0, 140)
		l.SetListStyle(style)
		return l
	}
	option := platformTweaks{
		macos: tweak{"AppKit: usesAlternatingRowBackgroundColors stripes the rows.", appKit("setUsesAlternatingRowBackgroundColors:", 1)},
		gtk:   tweak{"GTK: show-separators draws a line between rows.", gtkCall("gtk_list_view_set_show_separators", true)},
		kde: tweak{"Qt Quick: keyNavigationWraps moves from the last row to the first with the arrow keys, and back.",
			qtSet("keyNavigationWraps", true)},
		windows: tweak{"WinUI: SingleSelectionFollowsFocus off lets the arrow keys move without selecting; Space selects.",
			winUI("SingleSelectionFollowsFocus", "False")},
	}
	return page(
		section("Styles", mi.Lay(mi.NewRow(
			grown(column(mi.SpacingSm, caption("Plain"), list(mi.ListStylePlain))),
			grown(column(mi.SpacingSm, caption("Framed"), list(mi.ListStyleFramed)))), mi.Layout{Gap: mi.SpacingLg})),
		listPlayground(), platformOption(option, tweaked(list(mi.ListStyleFramed), option)))
}

func listPlayground() mi.Node {
	next, last := 21, "none"
	numbers := make([]int, 20)
	for i := range numbers {
		numbers[i] = i + 1
	}
	rows := sized(mi.NewListView(mi.ListOptions[int]{
		Build: func(n int) mi.Node { return listRow(mi.NewText(fmt.Sprint("Row ", n))) },
	}, numbers...), 0, 160)
	rows.SetSelectionMode(mi.SelectionModeMultiple)
	rows.SetListStyle(mi.ListStyleFramed)
	status, remove := caption(""), mi.NewButton("Remove selected")
	update := func() {
		selected := len(rows.Selected())
		remove.SetEnabled(selected > 0)
		status.SetText(fmt.Sprintf("%d of %d selected; last activated: %s", selected, len(rows.Items()), last))
	}
	remove.OnClicked(func() { rows.RemoveItems(rows.Selected()...); update() })
	rows.OnActivated(func(n int) { last = fmt.Sprint("Row ", n); update() })
	rows.OnSelectionChanged(func([]int) { update() })
	update()
	return section("Try it",
		row(mi.SpacingSm, button("Add", func() { rows.AppendItems(next); next++; update() }), remove,
			button("Scroll to last", func() {
				if all := rows.Items(); len(all) > 0 {
					rows.ScrollToItem(all[len(all)-1])
				}
			})),
		row(mi.SpacingMd, mi.NewText("Select several"),
			switchOf("Select several", true, func(on bool) { rows.SetSelectionMode(selectionMode(on)); update() })),
		rows, status)
}

// ── Moving rows ─────────────────────────────────────────────────────────────

// noAnimations has moved rows just take their new places on WinUI, whose list slid
// and faded every row in again after each move.
func noAnimations() mi.RowsCreateFlags { return perToolkit(0, 0, 0, mi.RowsCreateNoRowAnimations) }

func rowMovesPage(*mi.Window) mi.Node {
	return mi.Lay(mi.NewRow(movingGroups(), movingSongs()),
		mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingXl, AlignItems: mi.AlignStretch, Grow: 1})
}

// Repositories under groups. One dropped onto a group goes in it, onto another
// repository in that one's group, and onto the empty part in none.
func movingGroups() mi.Node {
	type entry struct {
		name  string
		group bool
	}
	order := []string{"mitsuami", "sourcegit", "2ksbox", "dotfiles"}
	in := map[string]string{"mitsuami": "Work", "sourcegit": "Work", "2ksbox": "Personal"}
	entries := func() []entry {
		var out []entry
		for _, group := range []string{"Work", "Personal", ""} {
			if group != "" {
				out = append(out, entry{group, true})
			}
			for _, name := range order {
				if in[name] == group {
					out = append(out, entry{name, false})
				}
			}
		}
		return out
	}
	status := colored("Drag a repository onto a group.", secondary)
	names := map[string]*mi.Text{} // A row stays as it moves, and its indent follows its group.
	indent := func(name string) {
		if text := names[name]; text != nil && !text.Destroyed() {
			start := mi.Points(0).Length()
			if in[name] != "" {
				start = mi.SpacingIndent.Length()
			}
			text.SetMargin(mi.Edges{Start: start})
		}
	}
	view := grown(mi.NewListView(mi.ListOptions[entry]{
		Move: mi.RowMoveOntoRows, Flags: noAnimations(),
		Build: func(e entry) mi.Node {
			text := mi.NewText(e.name)
			if e.group {
				text.SetFontWeight(mi.FontWeightBold)
			} else {
				names[e.name] = text
				indent(e.name)
			}
			return listRow(text)
		},
	}, entries()...))
	view.SetListStyle(mi.ListStyleFramed)
	view.OnMoved(func(m mi.RowsMoved[entry]) {
		group := ""
		if m.Drop == mi.RowDropOntoRow {
			if group = in[m.Target.name]; m.Target.group {
				group = m.Target.name
			}
		}
		var moved []string
		for _, e := range m.Items {
			if !e.group {
				in[e.name] = group
				moved = append(moved, e.name)
			}
		}
		view.SetItems(entries()...)
		for name := range names {
			indent(name)
		}
		status.SetText("Moved " + strings.Join(moved, ", ") + " to " + onOff(group == "", "no group", group))
	})
	return grown(column(mi.SpacingSm, heading("Groups"), view, status))
}

// Songs that reorder, by dragging between rows or by the buttons.
func movingSongs() mi.Node {
	songs := []string{"Intro", "Blue Train", "So What", "Naima", "Take Five"}
	view := grown(mi.NewListView(mi.ListOptions[string]{
		Move: mi.RowMoveBetweenRows, Flags: noAnimations(),
		Build: func(s string) mi.Node { return listRow(mi.NewText(s)) },
	}, songs...))
	view.SetSelectionMode(mi.SelectionModeMultiple)
	view.SetListStyle(mi.ListStyleFramed)
	view.OnMoved(func(m mi.RowsMoved[string]) {
		rest := slices.DeleteFunc(slices.Clone(songs), func(s string) bool { return slices.Contains(m.Items, s) })
		at := slices.Index(rest, m.Target)
		if m.AtEnd || at < 0 {
			at = len(rest)
		}
		songs = slices.Insert(rest, at, m.Items...)
		view.SetItems(songs...)
	})
	step := func(by int) func() {
		return func() {
			chosen := view.Selected()
			for k := range songs {
				i := k
				if by > 0 {
					i = len(songs) - 1 - k
				}
				j := i + by
				if j >= 0 && j < len(songs) && slices.Contains(chosen, songs[i]) && !slices.Contains(chosen, songs[j]) {
					songs[i], songs[j] = songs[j], songs[i]
				}
			}
			view.SetItems(songs...)
		}
	}
	up, down := button("Move Up", step(-1)), button("Move Down", step(1))
	enable := func(on bool) { up.SetEnabled(on); down.SetEnabled(on) }
	enable(false)
	view.OnSelectionChanged(func(chosen []string) { enable(len(chosen) > 0) })
	return grown(column(mi.SpacingSm, heading("Playlist"), view, row(mi.SpacingSm, up, down)))
}

// ── Table ───────────────────────────────────────────────────────────────────

type tableFile struct {
	id, size int
	name     string
	kind     string
	modified int // Days ago.
}

func fileNumber(id int) tableFile {
	kind := [][2]string{{"txt", "Plain Text"}, {"png", "PNG Image"}, {"pdf", "PDF Document"}, {"zip", "ZIP Archive"}}[id%4]
	return tableFile{id, (id*7919%5000)*1024 + 300, fmt.Sprintf("File %d.%s", id, kind[0]), kind[1], id * 13 % 40}
}

func humanSize(size int) string {
	switch {
	case size < 1000:
		return fmt.Sprintf("%d bytes", size)
	case size < 1000000:
		return fmt.Sprintf("%.0f KB", float64(size)/1e3)
	}
	return fmt.Sprintf("%.1f MB", float64(size)/1e6)
}

// lane is drawn by the app, as a Git client draws its commit graph: a line through
// every row, and a dot in the kind's colour.
func lane(kind string) mi.Node {
	dot, ok := map[string]mi.Color{"Plain Text": mi.RGB(50, 120, 230), "PNG Image": mi.RGB(50, 170, 80), "PDF Document": mi.RGB(230, 60, 60)}[kind]
	if !ok {
		dot = mi.RGB(240, 150, 30)
	}
	side := math.Round(mi.GetPlatformMetrics().BodySize)
	view := mi.NewDrawnView(mi.Size{Width: side, Height: side}, 0, func(c *mi.Canvas, size mi.Size) {
		x, d := size.Width/2, 8.0
		c.StrokePath(new(mi.Path).MoveTo(x, 0).LineTo(x, size.Height), 2, secondary)
		c.FillEllipse(mi.Rect{X: x - d/2, Y: size.Height/2 - d/2, Width: d, Height: d}, dot)
	})
	view.SetA11yRole(mi.A11yRoleImage)
	view.SetA11yLabel(kind)
	return mi.Lay(view, mi.Layout{Grow: 1, AlignSelf: mi.AlignStretch})
}

func fileCell(f tableFile, column int) mi.Node {
	line := func(text string) *mi.Text { return mi.With(mi.NewText(text), func(t *mi.Text) { t.SetMaxLines(1) }) }
	switch column {
	case 0:
		return lane(f.kind)
	case 1:
		name := perToolkit("doc", "text-x-generic", "text-x-generic", "\ue8a5")
		if strings.HasPrefix(f.kind, "PNG") {
			name = perToolkit("photo", "image-x-generic", "image-x-generic", "\ueb9f")
		}
		icon := mi.NewIcon(name)
		icon.SetA11yHidden(true)
		return row(mi.SpacingSm, icon, mi.Lay(line(f.name), mi.Layout{Grow: 1, Basis: mi.Points(0)}))
	case 2:
		size := line(humanSize(f.size))
		size.SetTextAlign(mi.TextAlignEnd)
		return size
	case 3:
		return line(f.kind)
	}
	switch f.modified {
	case 0:
		return line("Today")
	case 1:
		return line("Yesterday")
	}
	return line(fmt.Sprintf("%d days ago", f.modified))
}

// sortedTable shows files as its header says they're sorted: the app sorts them.
type sortedTable struct {
	*mi.TableView[tableFile]
	files []tableFile
	sort  mi.TableSort
}

func (t *sortedTable) shown() []tableFile {
	key := map[int]func(tableFile) int{
		1: func(f tableFile) int { return f.id }, 2: func(f tableFile) int { return f.size }, 4: func(f tableFile) int { return f.modified },
	}[t.sort.Column]
	files := slices.Clone(t.files)
	slices.SortStableFunc(files, func(a, b tableFile) int {
		if t.sort.Order == mi.SortOrderDescending {
			a, b = b, a
		}
		return key(a) - key(b)
	})
	return files
}

func newSortedTable(count int, height float64) *sortedTable {
	t := &sortedTable{sort: mi.TableSort{Column: 1, Order: mi.SortOrderAscending}}
	for i := range count {
		t.files = append(t.files, fileNumber(i))
	}
	t.TableView = sized(mi.NewTableView(mi.TableOptions[tableFile]{
		Columns: []mi.TableColumn{
			// WinUI's header pads its title more, and keeps room for the sort glyph.
			{Title: "Lane", Width: perToolkit(44.0, 44, 44, 72), Flags: mi.TableColumnFillsRow},
			{Title: "Name", Flags: mi.TableColumnExpand | mi.TableColumnSortable},
			{Title: "Size", Width: 80, Flags: mi.TableColumnSortable},
			{Title: "Kind", Width: 110},
			{Title: "Modified", Width: 100, Flags: mi.TableColumnSortable},
		},
		Build: fileCell, Key: func(f tableFile) any { return f.id },
	}, t.shown()...), 0, height)
	t.SetSort(t.sort)
	t.OnSortChanged(func(s mi.TableSort) { t.sort = s; t.SetItems(t.shown()...) })
	return t
}

func tablePage(*mi.Window) mi.Node {
	option := platformTweaks{
		macos: tweak{"AppKit: usesAlternatingRowBackgroundColors stripes the rows.", appKit("setUsesAlternatingRowBackgroundColors:", 1)},
		gtk:   tweak{"GTK: show-column-separators draws a line between columns.", gtkCall("gtk_column_view_set_show_column_separators", true)},
		kde:   tweak{"Qt Quick: alternatingRows stripes the rows.", qtSet("alternatingRows", true)},
		windows: tweak{"WinUI: SingleSelectionFollowsFocus off lets the arrow keys move without selecting; Space selects.",
			winUI("SingleSelectionFollowsFocus", "False")},
	}
	return page(tablePlayground(), platformOption(option, tweaked(newSortedTable(8, 180), option)))
}

func tablePlayground() mi.Node {
	table, next, last := grown(newSortedTable(200, 300)), 200, "none"
	table.SetSelectionMode(mi.SelectionModeMultiple)
	table.SetListStyle(mi.ListStyleFramed)
	status, remove := caption(""), mi.NewButton("Remove selected")
	update := func() {
		selected := len(table.Selected())
		remove.SetEnabled(selected > 0)
		status.SetText(fmt.Sprintf("Sorted by %s, %s; %d of %d selected; last activated: %s",
			map[int]string{1: "Name", 2: "Size", 4: "Modified"}[table.sort.Column],
			onOff(table.sort.Order == mi.SortOrderAscending, "ascending", "descending"), selected, len(table.files), last))
	}
	remove.OnClicked(func() {
		gone := table.Selected()
		table.files = slices.DeleteFunc(table.files, func(f tableFile) bool { return slices.Contains(gone, f) })
		table.SetItems(table.shown()...)
		update()
	})
	table.OnActivated(func(f tableFile) { last = f.name; update() })
	table.OnSelectionChanged(func([]tableFile) { update() })
	table.OnSortChanged(func(mi.TableSort) { update() })
	update()
	return grown(section("Files", row(mi.SpacingSm,
		button("Add", func() {
			f := fileNumber(next)
			next++
			table.files = append(table.files, f)
			table.SetItems(table.shown()...)
			table.SetSelected(f)
			update()
		}), remove,
		button("Scroll to last", func() {
			if shown := table.shown(); len(shown) > 0 {
				table.ScrollToItem(shown[len(shown)-1])
			}
		}),
		mi.NewText("Select several"),
		switchOf("Select several", true, func(on bool) { table.SetSelectionMode(selectionMode(on)); update() })), table, status))
}

// ── Tree ────────────────────────────────────────────────────────────────────

// treeEntry is a file or a folder. Its path is its key.
type treeEntry struct {
	path   string
	folder bool
	kids   []*treeEntry
}

func (e *treeEntry) name() string { return e.path[strings.LastIndex(e.path, "/")+1:] }

func treeFile(path string) *treeEntry { return &treeEntry{path: path} }
func treeFolder(path string, kids ...*treeEntry) *treeEntry {
	return &treeEntry{path: path, folder: true, kids: kids}
}

func project() []*treeEntry {
	return []*treeEntry{
		treeFolder("src", treeFile("src/main.rs"),
			treeFolder("src/ui", treeFile("src/ui/button.rs"), treeFile("src/ui/list.rs"), treeFile("src/ui/tree.rs")), treeFile("src/app.rs")),
		treeFolder("docs", treeFile("docs/guide.md"), treeFile("docs/faq.md")),
		treeFolder("assets"), treeFile("Cargo.toml"), treeFile("README.md"),
	}
}

// walk gives every entry, each folder before what's in it.
func walk(entries []*treeEntry) []*treeEntry {
	var out []*treeEntry
	for _, e := range entries {
		out = append(append(out, e), walk(e.kids)...)
	}
	return out
}

func entryAt(entries []*treeEntry, path string) *treeEntry {
	for _, e := range walk(entries) {
		if e.path == path {
			return e
		}
	}
	return nil
}

func treeOf(entries []*treeEntry, style mi.ListStyle, height float64, move mi.RowMoveFlags) *mi.TreeView[*treeEntry] {
	t := sized(mi.NewTreeView(mi.TreeOptions[*treeEntry]{
		Build: func(e *treeEntry) mi.Node {
			return mi.Lay(mi.NewRow(mi.NewText(e.name())), mi.Layout{Padding: mi.SpacingXs})
		},
		Key:      func(e *treeEntry) any { return e.path },
		Opens:    func(e *treeEntry) bool { return e.folder },
		Children: func(e *treeEntry) []*treeEntry { return e.kids },
		Move:     move,
	}, entries...), 0, height)
	t.SetListStyle(style)
	return t
}

func treePage(*mi.Window) mi.Node {
	styled := func(name string, style mi.ListStyle) mi.Node {
		entries := project()
		t := treeOf(entries, style, 180, 0)
		t.SetExpanded(entries[0])
		return grown(column(mi.SpacingSm, caption(name), t))
	}
	return page(section("Styles", mi.Lay(mi.NewRow(styled("Plain", mi.ListStylePlain), styled("Framed", mi.ListStyleFramed)),
		mi.Layout{Gap: mi.SpacingLg})), treePlayground())
}

// A tree to open and close, add to, activate and drag rows in, with two folders
// read as they first open, as ones on a network share are: one quicker than the
// tree's spinner waits, and one slow.
func treePlayground() mi.Node {
	remotes := map[string]time.Duration{"fast remote": 300 * time.Millisecond, "slow remote": 3 * time.Second}
	entries := append([]*treeEntry{treeFolder("fast remote"), treeFolder("slow remote")}, project()...)
	isRemote := func(path string) bool { _, ok := remotes[strings.Split(path, "/")[0]]; return ok }
	last, next, reading := "none", 1, map[string]*mi.Timer{}

	tree := treeOf(entries, mi.ListStyleFramed, 220, mi.RowMoveOntoRows|mi.RowMoveBetweenRows)
	tree.SetSelectionMode(mi.SelectionModeMultiple)
	status, add := caption(""), mi.NewButton("Add a file to the folder")
	// The entries at paths, those the tree has: what's under a folder never
	// opened isn't in it yet.
	at := func(paths []string) []*treeEntry {
		var out []*treeEntry
		for _, p := range paths {
			if e := entryAt(entries, p); e != nil {
				out = append(out, e)
			}
		}
		return out
	}
	pathsOf := func(list []*treeEntry) []string {
		var out []string
		for _, e := range list {
			out = append(out, e.path)
		}
		return out
	}
	update := func() {
		selected, first := tree.Selected(), "nothing"
		if len(selected) > 0 {
			first = selected[0].path
		}
		add.SetEnabled(len(selected) > 0 && selected[0].folder && !isRemote(first))
		status.SetText(fmt.Sprintf("%d open; selected: %s; last activated: %s. Drag rows onto a folder, or between rows.",
			len(tree.Expanded()), first, last))
	}
	// show gives the tree the data after it changed, folders open as they were.
	show := func(open []string) {
		tree.SetRoots(entries...)
		opened := at(open)
		// From the top: a folder's parent has to be read for it to be there.
		slices.SortFunc(opened, func(a, b *treeEntry) int { return strings.Count(a.path, "/") - strings.Count(b.path, "/") })
		for _, e := range opened {
			tree.Refresh(e)
		}
		tree.SetExpanded(opened...)
	}
	read := func(e *treeEntry) {
		wait, remote := remotes[e.path]
		if !remote || reading[e.path] != nil {
			return
		}
		tree.SetLoading(e, true) // The platform's spinner, after a moment.
		reading[e.path] = mi.After(wait, func() {
			for n := range 3 {
				e.kids = append(e.kids, treeFile(fmt.Sprintf("%s/report %d.pdf", e.path, n+1)))
			}
			tree.Refresh(e)
			tree.SetLoading(e, false)
		})
	}
	tree.OnDestroyed(func() {
		for _, t := range reading {
			t.Stop()
		}
	})
	tree.OnExpandedChanged(func(c mi.TreeItemExpanded[*treeEntry]) {
		if c.Expanded {
			read(c.Item)
		}
		update()
	})
	tree.OnActivated(func(e *treeEntry) { last = e.path; update() })
	tree.OnSelectionChanged(func([]*treeEntry) { update() })
	add.OnClicked(func() {
		folder := tree.Selected()[0]
		folder.kids = append(folder.kids, treeFile(fmt.Sprintf("%s/new %d.txt", folder.path, next)))
		next++
		open := pathsOf(tree.Expanded())
		if !slices.Contains(open, folder.path) {
			open = append(open, folder.path) // It opens to show it.
		}
		show(open)
		update()
	})
	tree.OnMoved(func(m mi.RowsMoved[*treeEntry]) {
		to := ""
		if !m.AtEnd {
			to = m.Target.path
		}
		moving := slices.DeleteFunc(pathsOf(m.Items), isRemote) // Those aren't ours to change.
		if len(moving) == 0 || to != "" && isRemote(to) && m.Drop == mi.RowDropOntoRow {
			return
		}
		open, selected := pathsOf(tree.Expanded()), pathsOf(tree.Selected())
		var renamed func(string) string
		entries, renamed = moveEntries(entries, moving, m.Drop == mi.RowDropOntoRow, to)
		for i := range open {
			open[i] = renamed(open[i])
		}
		show(open)
		for i := range selected {
			selected[i] = renamed(selected[i])
		}
		var there []*treeEntry
		for _, e := range at(selected) { // One moved into a closed folder isn't shown.
			if parent := parentOf(e.path); parent == "" || slices.Contains(open, parent) {
				there = append(there, e)
			}
		}
		tree.SetSelected(there...)
		update()
	})
	update()
	return section("Try it", row(mi.SpacingSm,
		button("Open all", func() {
			for _, e := range walk(entries) {
				if e.folder {
					open := append(tree.Expanded(), e)
					tree.SetExpanded(open...)
					read(e)
				}
			}
			update()
		}),
		button("Close all", func() { tree.SetExpanded(); update() }), add,
		captioned(switchOf("Select several rows", true, func(on bool) { tree.SetSelectionMode(selectionMode(on)); update() }))), tree, status)
}

func parentOf(path string) string {
	if i := strings.LastIndex(path, "/"); i >= 0 {
		return path[:i]
	}
	return ""
}

// moveEntries moves the entries at paths where they were dropped: into a folder
// dropped onto, before a row, or at the end of the top ones. It gives the entries,
// and what a path is after.
func moveEntries(entries []*treeEntry, paths []string, onto bool, target string) ([]*treeEntry, func(string) string) {
	top := treeFolder("", entries...)
	find := func(path string) *treeEntry {
		if path == "" {
			return top
		}
		return entryAt(top.kids, path)
	}
	parent, before := parentOf(target), target
	if e := find(target); onto && e.folder {
		parent, before = target, ""
	}
	type move struct{ from, to string }
	var moves []move
	into := find(parent)
	for _, path := range paths {
		if path == before || parent == path || strings.HasPrefix(parent, path+"/") {
			continue // Before itself, or into itself.
		}
		e, from := find(path), find(parentOf(path))
		from.kids = slices.DeleteFunc(slices.Clone(from.kids), func(k *treeEntry) bool { return k == e })
		at := slices.IndexFunc(into.kids, func(k *treeEntry) bool { return before != "" && k.path == before })
		if at < 0 {
			at = len(into.kids)
		}
		into.kids = slices.Insert(slices.Clone(into.kids), at, e)
		to := e.name()
		if parent != "" {
			to = parent + "/" + to
		}
		for _, inside := range walk([]*treeEntry{e}) {
			inside.path = to + strings.TrimPrefix(inside.path, path)
		}
		moves = append(moves, move{path, to})
	}
	return top.kids, func(path string) string {
		for _, m := range moves {
			if path == m.from || strings.HasPrefix(path, m.from+"/") {
				return m.to + strings.TrimPrefix(path, m.from)
			}
		}
		return path
	}
}

// ── Scroll view ─────────────────────────────────────────────────────────────

func scrollViewPage(*mi.Window) mi.Node {
	lines := func(count int) mi.Node {
		c := column(mi.SpacingXs)
		for i := range count {
			c.Add(mi.NewText(fmt.Sprint("Row ", i+1)))
		}
		return c
	}
	tile := func(label string) mi.Node {
		return mi.Lay(sized(mi.NewColumn(mi.NewText(label)), 72, 48), mi.Layout{JustifyContent: mi.JustifyCenter, AlignItems: mi.AlignCenter})
	}
	strip := mi.Lay(mi.NewRow(), mi.Layout{Gap: mi.SpacingSm})
	for i := range 12 {
		strip.Add(tile(fmt.Sprint(i + 1)))
	}
	grid := mi.Lay(mi.NewGrid(slices.Repeat([]mi.Tracker{mi.Points(72)}, 8)), mi.Layout{Gap: mi.SpacingSm})
	for i := range 48 {
		grid.Add(tile(fmt.Sprintf("%d,%d", i/8+1, i%8+1)))
	}
	across, both := sized(mi.NewScrollView(strip), 0, 56), sized(mi.NewScrollView(grid), 0, 120)
	across.SetAxes(mi.ScrollAxesHorizontal)
	both.SetAxes(mi.ScrollAxesBoth)

	offset, view := caption("Scrolled to 0"), sized(mi.NewScrollView(lines(40)), 0, 120)
	view.OnScrolled(func(p mi.Point) { offset.SetText(fmt.Sprintf("Scrolled to %.0f", p.Y)) })
	option := platformTweaks{
		macos: tweak{"AppKit: borderType bezel draws a sunken border around the scroll view.", appKit("setBorderType:", 2)},
		gtk: tweak{"GTK: overlay-scrolling off gives classic scroll bars, beside the content and always shown.",
			gtkCall("gtk_scrolled_window_set_overlay_scrolling", false)},
		kde:     tweak{"Kirigami: WheelHandler's verticalStepSize sets how far a wheel notch scrolls: one line here, instead of the system's three.", wheelStep},
		windows: tweak{"WinUI: IsScrollInertiaEnabled off stops a touch or touchpad scroll as soon as you let go.", winUI("IsScrollInertiaEnabled", "False")},
	}
	return page(
		section("Axes", mi.Lay(mi.NewRow(
			column(mi.SpacingSm, caption("Vertical"), sized(mi.NewScrollView(lines(20)), 160, 120)),
			// Without a least width of 0 it's as wide as the widest in it, as in
			// CSS, and the scroll views would have nothing to scroll.
			mi.Lay(mi.NewColumn(caption("Horizontal"), across, caption("Both"), both),
				mi.Layout{Gap: mi.SpacingSm, Grow: 1, MinWidth: mi.Points(0)})),
			mi.Layout{Gap: mi.SpacingLg, AlignItems: mi.AlignStart})),
		section("Try it", row(mi.SpacingMd, mi.NewText("Scroll bars"), switchOf("Scroll bars", true, view.SetScrollBars), offset), view),
		platformOption(option, mi.Lay(mi.NewRow(sized(mi.NewScrollView(lines(20)), 160, 120),
			tweaked(sized(mi.NewScrollView(lines(20)), 160, 120), option)), mi.Layout{Gap: mi.SpacingLg})))
}

// ── Split ───────────────────────────────────────────────────────────────────

func splitPage(*mi.Window) mi.Node {
	inset := func(l mi.Layout, children ...mi.Node) *mi.Container {
		l.Padding, l.Gap = mi.Points(12), mi.Points(6)
		return mi.Lay(mi.NewColumn(children...), l)
	}
	wide, split := colored("220 wide", secondary), grown(mi.NewSplit())
	split.SetValue(220)
	show := func(width float64) { wide.SetText(fmt.Sprintf("%.0f wide", width)) }
	split.OnNumberChanged(show)
	title := caption("LOCAL BRANCHES")
	title.SetTextColor(secondary)
	branches := inset(mi.Layout{MinWidth: mi.Points(160)}, title, mi.NewText("main"), mi.NewText("feature/split"), wide,
		button("Reset", func() { split.SetValue(220); show(220) })) // The app's own set isn't reported.
	branches.SetSidebarPane(true)
	var toggle *mi.Button
	toggle = button("Hide Branches", func() {
		branches.SetHidden(!branches.Hidden())
		toggle.SetText(onOff(branches.Hidden(), "Show Branches", "Hide Branches"))
	})
	// A pane is cut at its divider: what doesn't fit scrolls only in a scroll view.
	history := mi.Lay(mi.NewScrollView(inset(mi.Layout{}, mi.NewRow(toggle), mi.NewText("Add splits"),
		mi.NewText("Colour buttons' and toggle buttons' icons"), mi.NewText("Send every node's first frame"))), mi.Layout{MinHeight: mi.Points(80)})
	details := mi.Lay(mi.NewSplit(history, inset(mi.Layout{MinHeight: mi.Points(80)}, colored("Commit 54b9153", secondary))),
		mi.Layout{MinWidth: mi.Points(200)})
	details.SetOrientation(mi.OrientationVertical)
	details.SetValue(260)
	split.Add(branches, details)
	return split
}

// ── Tabs ────────────────────────────────────────────────────────────────────

func tabsPage(*mi.Window) mi.Node {
	titles := []string{"General", "Appearance", "Advanced"}
	icons := perToolkit([]string{"gearshape", "paintbrush", "wrench.and.screwdriver"},
		[]string{"emblem-system-symbolic", "applications-graphics-symbolic", "applications-engineering-symbolic"},
		[]string{"configure", "preferences-desktop-theme", "preferences-other"}, []string{"\ue713", "\ue790", "\ue90f"})
	pane := func(children ...mi.Node) mi.Node {
		return mi.Lay(mi.NewColumn(children...), mi.Layout{Padding: mi.SpacingLg, Gap: mi.SpacingMd})
	}
	tabs := grown(mi.NewTabs(
		pane(mi.NewText("Name"), textInput("Name", "", "Untitled"), mi.NewCheckbox("Open at login")),
		pane(captioned(mi.NewSwitch("Dark mode")), mi.NewCheckbox("Show the status bar")),
		pane(mi.NewCheckbox("Verbose logging"), mi.NewText("Changes here take effect after a restart."))))
	tabs.SetTabTitles(titles...)
	tabs.SetTabIcons(icons...)
	tabs.SetStyle(mi.TabsStyleNavigation)
	showing := mi.NewText("Showing General")
	show := func(i int) { showing.SetText("Showing " + titles[i]) }
	tabs.OnSelectionChanged(show)
	controls := row(mi.SpacingMd, button("Next tab", func() {
		next := (tabs.Selected() + 1) % len(titles)
		tabs.SetSelected(next)
		show(next)
	}), showing, mi.NewText("Icons"), switchOf("Icons", true, func(on bool) {
		if on {
			tabs.SetTabIcons(icons...)
		} else {
			tabs.SetTabIcons("", "", "")
		}
	}))
	if perToolkit(false, true, true, false) { // Only GNOME and KDE have two ways.
		styles := []mi.TabsStyle{mi.TabsStyleNavigation, mi.TabsStyleTabBar}
		controls.Add(mi.NewText("Tabs"), selectOf("Tabs", []string{"Navigation tabs", "Tab bar"}, 0, func(i int) { tabs.SetStyle(styles[i]) }))
	}
	return mi.Lay(mi.NewColumn(tabs, controls), mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingMd, Grow: 1})
}

// ── Document tabs ───────────────────────────────────────────────────────────

type note struct {
	name, text string
	edited     bool // Changed since it was opened.
	asked      bool // Asked to close once with changes: the next close goes.
}

func (n *note) title() string {
	if n.asked {
		return n.name + " (close again to discard)"
	}
	return onOff(n.edited, "• ", "") + n.name
}

// A notepad with a tab for each open note, and one text area that shows the one
// chosen: these tabs have no pages.
func documentTabsPage(*mi.Window) mi.Node {
	notes := []*note{{name: "Groceries", text: "Milk\nEggs\nBread\n"}, {name: "Ideas", text: "A notepad with tabs.\n"}, {name: "Todo", text: "Write the docs.\n"}}
	current, untitled := notes[0], 1
	tabs := mi.NewDocumentTabs()
	tabs.SetClosable(true)
	tabs.SetReorderable(true)
	tabs.SetNewTabButton(true)
	area, empty := grown(textArea("Note", "", 3)), mi.NewText("No notes open: the new-tab button opens one.")
	titles := func() {
		var out []string
		for _, n := range notes {
			out = append(out, n.title())
		}
		tabs.SetTabTitles(out...)
	}
	show := func() {
		titles()
		if i := slices.Index(notes, current); i >= 0 {
			tabs.SetSelected(i)
			area.SetText(current.text)
		}
		area.SetHidden(len(notes) == 0)
		empty.SetHidden(len(notes) > 0)
	}
	tabs.OnSelectionChanged(func(i int) {
		if i >= 0 && i < len(notes) {
			current = notes[i]
			show()
		}
	})
	tabs.OnTabCloseRequested(func(i int) {
		if closing := notes[i]; closing.edited && !closing.asked {
			closing.asked = true
		} else {
			notes = slices.Delete(notes, i, i+1)
			if closing == current && len(notes) > 0 {
				current = notes[min(i, len(notes)-1)]
			}
		}
		show()
	})
	tabs.OnTabMoved(func(from, to int) {
		moved := notes[from]
		notes = slices.Insert(slices.Delete(notes, from, from+1), min(to, len(notes)-1), moved)
		show()
	})
	tabs.OnNewTabRequested(func() {
		current = &note{name: fmt.Sprint("Untitled ", untitled)}
		untitled++
		notes = append(notes, current)
		show()
	})
	area.OnTextChanged(func(text string) {
		if current.text != text {
			current.text, current.edited, current.asked = text, true, false
			titles()
		}
	})
	styles := []mi.DocumentTabsStyle{mi.DocumentTabsStyleAutomatic, mi.DocumentTabsStyleStrip, mi.DocumentTabsStyleWindow, mi.DocumentTabsStyleTitleRow}
	controls := row(mi.SpacingMd, mi.NewText("Tabs"), selectOf("Tabs",
		[]string{"The platform's place", "A strip", "The window's", "The title's row"}, 0, func(i int) { tabs.SetStyle(styles[i]) }))
	if perToolkit(false, false, false, mi.RunningToolkit() == mi.ToolkitWinui) {
		label := "Chosen tab in the content's colour"
		controls.Add(mi.NewText(label), switchOf(label, false, func(on bool) {
			if on {
				tabs.SetNativeTweak(mi.ToolkitWinui, contentColour()) // It stays: merged resources do.
			}
		}))
	}
	show()
	// No gap after the tabs: where they're the window's, they take no room here.
	return grown(mi.NewColumn(tabs, grown(column(mi.SpacingMd, area, empty, controls))))
}

// ── Measurements ────────────────────────────────────────────────────────────

// measurementsPage adapts to two sizes: its window's, by which the sidebar goes
// beside the content or above it, and its panel's, by which the cards go in
// columns.
func measurementsPage(window *mi.Window) mi.Node {
	viewport, size := caption(""), caption("")
	side := mi.Lay(mi.NewColumn(mi.NewButton("Inbox"), mi.NewButton("Drafts"), mi.NewButton("Sent"), mi.NewButton("Archive")),
		mi.Layout{AlignItems: mi.AlignStart, Gap: mi.SpacingSm})
	side.SetShrink(0)
	cards := mi.Lay(mi.NewRow(), mi.Layout{Wrap: true})
	for i := range 6 {
		cards.Add(mi.Lay(mi.NewColumn(mi.NewText(fmt.Sprint("Card ", i+1)), progress("Progress", float64(i+1)/6)),
			mi.Layout{Width: mi.Percent(100), Padding: mi.SpacingSm, Gap: mi.SpacingXs}))
	}
	// No wider than the room left, whatever its cards' width.
	panel := mi.Lay(mi.NewColumn(heading("Panel"), size, cards), mi.Layout{Grow: 1, MinWidth: mi.Points(0), Gap: mi.SpacingSm})
	panel.OnSizeChanged(func(s mi.Size) {
		columns := 1
		if s.Width >= 480 {
			columns = 3
		} else if s.Width >= 300 {
			columns = 2
		}
		size.SetText(fmt.Sprintf("%.0f wide: %d columns", s.Width, columns))
		for _, c := range cards.Children() {
			c.Base().SetWidth(mi.Percent(100 / float64(columns)))
		}
	})
	layout := mi.Lay(mi.NewRow(side, panel), mi.Layout{Gap: mi.SpacingLg})
	resized := func(s mi.Size) {
		wide := s.Width >= 640
		viewport.SetText(fmt.Sprintf("Window %.0f × %.0f: sidebar %s", s.Width, s.Height, onOff(wide, "beside", "above")))
		if wide {
			layout.SetDirection(mi.LayoutDirectionRow)
			side.SetDirection(mi.LayoutDirectionColumn)
			side.SetWidth(mi.Points(160))
		} else {
			layout.SetDirection(mi.LayoutDirectionColumn)
			side.SetDirection(mi.LayoutDirectionRow)
			side.SetWidth(mi.Auto)
		}
	}
	resized(window.ContentSize())
	root := mi.Lay(mi.NewColumn(viewport, layout), mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingLg})
	root.OnDestroyed(window.OnResized(resized))
	return root
}
