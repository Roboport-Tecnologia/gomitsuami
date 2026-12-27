// Showcase is every example of mitsuami's in one window, as its Rust showcase
// has them:
//
//	go run ./examples/showcase [page]
//
// The sidebar lists the examples, and the one chosen shows beside it. A page
// scrolls when it's taller than the window, and fills it when it's shorter.
// Leaving a page destroys it and its state: one that set the app's menus or
// language puts them back as it goes.
package main

import (
	"log"
	"os"
	"slices"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

// example is a page. It's built for the window it goes in, whose menus and
// toolbar it may add to.
type example struct {
	title string
	build func(window *mi.Window) mi.Node
}

var sections = []struct {
	title    string
	examples []example
}{
	{"Controls", []example{
		{"Button", buttonPage},
		{"Checkbox", checkboxPage},
		{"Switch", switchPage},
		{"Slider", sliderPage},
		{"Number input", numberInputPage},
		{"Colour well", colorWellPage},
		{"Select", selectPage},
		{"Radio group", radioGroupPage},
		{"Menu button", menuButtonPage},
		{"Split button", splitButtonPage},
	}},
	{"Text", []example{
		{"Text", textPage},
		{"Text input", textInputPage},
		{"Password input", passwordInputPage},
		{"Search input", searchInputPage},
		{"Text area", textAreaPage},
		{"Languages", languagesPage},
	}},
	{"Images and status", []example{
		{"Icon", iconPage},
		{"Image", imagePage},
		{"Progress", progressPage},
		{"Spinner", spinnerPage},
		{"GPU surface", gpuSurfacePage},
	}},
	{"Containers", []example{
		{"Group", groupPage},
		{"Grid", gridPage},
		{"Separator", separatorPage},
		{"List", listPage},
		{"Moving rows", rowMovesPage},
		{"Table", tablePage},
		{"Tree", treePage},
		{"Scroll view", scrollViewPage},
		{"Split", splitPage},
		{"Tabs", tabsPage},
		{"Document tabs", documentTabsPage},
		{"Measurements", measurementsPage},
	}},
	{"Windows and menus", []example{
		{"Toolbar", toolbarPage},
		{"Menus", menusPage},
		{"Context menu", contextMenuPage},
		{"Popover", popoverPage},
		{"Tooltip", tooltipPage},
		{"Hover", hoverPage},
		{"Windows", windowsPage},
	}},
	{"Keyboard", []example{{"Keys", keysPage}, {"Shortcuts", shortcutsPage}, {"Focus", focusPage}}},
	{"Files", []example{
		{"File icon", fileIconPage},
		{"Trash", trashPage},
		{"Open in another app", launchPage},
		{"Dragging files out", fileDragPage},
		{"File drop", fileDropPage},
	}},
}

func examples() []example {
	var all []example
	for _, s := range sections {
		all = append(all, s.examples...)
	}
	return all
}

func showcase(start string) *mi.Window {
	all := examples()
	sidebar := mi.NewSidebar()
	var items []mi.SidebarSection
	for _, s := range sections {
		section := mi.SidebarSection{Title: s.title}
		for _, e := range s.examples {
			section.Items = append(section.Items, mi.SidebarItem{Title: e.title})
		}
		items = append(items, section)
	}
	sidebar.SetSections(items...)

	scroll := mi.Lay(mi.NewScrollView(), mi.Layout{Grow: 1})
	host := mi.Lay(mi.NewColumn(scroll), mi.Layout{Grow: 1, MinHeight: mi.Points(0)})
	window := mi.NewWindowWith(mi.WindowOptions{
		Title: "mitsuami showcase", Size: mi.Size{Width: 1080, Height: 640},
	}, host, sidebar)

	// A page is at least as tall as the scroll view, so one that fills its
	// window fills it, and scrolls once it needs more.
	fill := func(size mi.Size) {
		for _, body := range scroll.Children() {
			body.Base().SetMinHeight(mi.Points(size.Height))
		}
	}
	show := func(index int) {
		scroll.Clear()
		scroll.Add(mi.NewColumn(all[index].build(window)))
		fill(mi.Size{Height: scroll.Frame().Height})
	}
	scroll.OnSizeChanged(fill)
	sidebar.OnSelectionChanged(show)
	first := max(0, slices.IndexFunc(all, func(e example) bool { return e.title == start }))
	sidebar.SetSelected(first)
	show(first)
	return window
}

func main() {
	start := "Button"
	if len(os.Args) > 1 {
		start = os.Args[1]
	}
	err := mi.Run(mi.App{
		ID: "br.com.roboport.mitsuami.Showcase", Name: "mitsuami showcase",
		// The pages' platform options are native tweaks, and the GPU surface
		// page renders on its surface's native handles.
		Extensions: append(mi.NativeExtensions(), mi.SurfaceExtensions()...),
	}, func() { showcase(start) })
	if err != nil {
		log.Fatal(err)
	}
}
