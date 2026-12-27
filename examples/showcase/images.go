package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

// ── Icon: a disc library ────────────────────────────────────────────────────

type discKind int

const (
	isoDisc discKind = iota
	cueDisc
	folderDisc
	toolsDisc
)

func (k discKind) icon() string {
	switch k {
	case isoDisc:
		return perToolkit("opticaldisc", "media-optical-symbolic", "media-optical", "\ue958")
	case cueDisc:
		return perToolkit("list.bullet.rectangle", "view-list-symbolic", "view-list-details", "\ue8fd")
	case folderDisc:
		return perToolkit("folder", "folder-symbolic", "folder", "\ue8b7")
	}
	return perToolkit("wrench.and.screwdriver", "applications-engineering-symbolic", "tools", "\ue90f")
}

type disc struct {
	title, path string
	kind        discKind
}

func iconOf(name string, tint mi.Colorer) *mi.Icon {
	return mi.With(mi.NewIcon(name), func(i *mi.Icon) { i.SetTextColor(tint) })
}

func iconPage(*mi.Window) mi.Node {
	library := []disc{
		{"Total Annihilation (1997)", "~/Downloads/Total_Annihilation_1997.iso", isoDisc},
		{"Mortal Kombat 1 & 2", "~/Downloads/MK2/cd/mk1&2.cue", cueDisc},
		{"Photos", "~/Downloads/Photos", folderDisc},
		{"Guest tools (3dfx)", "guest-tools-3dfx.iso", toolsDisc},
	}
	rows, iconsOnly := column(mi.SpacingMd), true
	buttons := map[*mi.Button]bool{} // The rows', which follow "Icons only".
	add := func(d disc) {
		remove := mi.NewButton("Remove " + d.title)
		remove.SetIcon(perToolkit("trash", "user-trash-symbolic", "edit-delete", "\ue74d"))
		remove.SetIconOnly(iconsOnly)
		remove.SetStyle(mi.ButtonStyleBorderless)
		buttons[remove] = true
		path := caption(d.path)
		path.SetTextColor(secondary)
		path.SetMaxLines(1)
		r := row(mi.SpacingMd, iconOf(d.kind.icon(), secondary), grown(mi.NewColumn(mi.NewText(d.title), path)), remove)
		remove.OnClicked(func() { delete(buttons, remove); r.Destroy() })
		rows.Add(r)
	}
	for _, d := range library {
		add(d)
	}
	another := func(k discKind) mi.MenuItem {
		return mi.MenuItem{Title: []string{"Disc image…", "CUE sheet…", "Folder…", "3dfx"}[k], Action: func() { add(library[k]) }}
	}

	// A floppy disk on a 24 grid, its shutter and label cut out. No platform's set
	// has one, so the app draws it, and each platform as its own symbolic icons.
	floppy, box := "M2 2H18L22 6V22H2Z M6 4V9H16V4Z M6 13V20H18V13Z", mi.Rect{Width: 24, Height: 24}
	discIcon, floppyIcon := iconOf(isoDisc.icon(), mi.SemanticColorAccent), iconOf("", mi.SemanticColorAccent)
	discIcon.SetLabel("Disc")
	floppyIcon.SetLabel("Floppy")
	floppyIcon.SetVectorIcon(floppy, box)
	resize := func(size float64) { discIcon.SetSize(size); floppyIcon.SetSize(size) }
	resize(32)
	insert, eject := mi.NewButton("Insert"), mi.NewButton("Eject")
	insert.SetVectorIcon(floppy, box)
	eject.SetIcon(perToolkit("eject", "media-eject-symbolic", "media-eject", "")) // Segoe Fluent Icons has none.
	size := grown(slider("Drive icon size", 16, 64, 4, 32))
	size.OnNumberChanged(resize)
	only := checkbox("Icons only", true)
	only.OnToggled(func(on bool) {
		iconsOnly = on
		for b := range buttons {
			b.SetIconOnly(on)
		}
	})
	addButton := menuButton("Add", another(isoDisc), another(cueDisc), another(folderDisc), mi.MenuSeparator{},
		mi.Submenu{Title: "Guest tools", Items: []mi.MenuEntry{another(toolsDisc)}})
	addButton.SetIcon(plusIcon())

	hint := "Drop .iso, .cue files or folders here"
	dropText := colored(hint, secondary)
	drop := mi.NewGroup("", mi.Lay(row(mi.SpacingSm,
		iconOf(perToolkit("square.and.arrow.down", "folder-download-symbolic", "download", "\ue896"), secondary), dropText),
		mi.Layout{JustifyContent: mi.JustifyCenter}))
	drop.SetA11yLabel("Drop discs")
	drop.AcceptFiles(mi.FileDropFolders, "iso", "cue")
	drop.OnFileDropHoverChanged(func(over bool) { dropText.SetText(onOff(over, "Release to add", hint)) })
	drop.OnFilesDropped(func(paths []string) {
		for _, path := range paths {
			kind := isoDisc
			if info, err := os.Stat(path); err == nil && info.IsDir() {
				kind = folderDisc
			} else if strings.EqualFold(filepath.Ext(path), ".cue") {
				kind = cueDisc
			}
			name := filepath.Base(path)
			add(disc{strings.TrimSuffix(name, filepath.Ext(name)), path, kind})
		}
	})

	drive := func(title string, icon mi.Node, holds string, state *mi.Text, b mi.Node) mi.Node {
		return mi.NewGroup(title, row(mi.SpacingLg, icon, grown(mi.NewColumn(heading(holds), state)), b))
	}
	root := page(
		drive("CD drive", discIcon, "Total Annihilation (1997)", colored("In the drive", mi.SemanticColorAccent), eject),
		drive("Floppy drive", floppyIcon, "Empty", colored("No disk in the drive", secondary), insert),
		row(mi.SpacingMd, mi.NewText("Drive icon size"), size, only),
		row(mi.SpacingMd, grown(heading("Library")), addButton), rows, drop)
	root.SetGap(mi.SpacingLg)
	return root
}

// ── Image ───────────────────────────────────────────────────────────────────

func paint(width, height int, at func(x, y int) color.RGBA) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			m.SetRGBA(x, y, at(x, y))
		}
	}
	return m
}

func checkerboard(width, height, square int, a, b color.RGBA) *image.RGBA {
	return paint(width, height, func(x, y int) color.RGBA {
		if (x/square+y/square)%2 == 0 {
			return a
		}
		return b
	})
}

// rings goes around the middle, phase turning them.
func rings(size int, phase float64) *image.RGBA {
	return paint(size, size, func(x, y int) color.RGBA {
		distance := math.Hypot(float64(x)-float64(size)/2, float64(y)-float64(size)/2)
		wave := (math.Sin(distance/6-phase) + 1) / 2
		return color.RGBA{uint8(40 + 200*wave), 80, uint8(240 - 200*wave), 255}
	})
}

func pixels(m *image.RGBA, scale float64) mi.Pixels {
	return mi.Pixels{Width: m.Rect.Dx(), Height: m.Rect.Dy(), Stride: m.Stride, Scale: scale, Pix: m.Pix}
}

func imageOf(label string, m *image.RGBA, scale float64) *mi.Image {
	i := mi.NewImage()
	i.SetLabel(label)
	i.SetPixels(pixels(m, scale))
	return i
}

// pngFile is a picture, blue on the left and red on the right, written to a file.
func pngFile() (string, error) {
	path := filepath.Join(exampleFolder("mitsuami image example"), "blue-red-20x10.png")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	err = png.Encode(f, paint(20, 10, func(x, _ int) color.RGBA {
		if x < 10 {
			return color.RGBA{0, 0, 255, 255}
		}
		return color.RGBA{255, 0, 0, 255}
	}))
	if closed := f.Close(); err == nil {
		err = closed
	}
	return path, err
}

func imagePage(*mi.Window) mi.Node {
	light := color.RGBA{240, 240, 240, 255}
	board := checkerboard(64, 64, 8, color.RGBA{40, 90, 200, 255}, light)
	labelled := func(i mi.Node, text string) mi.Node {
		return mi.Lay(mi.NewColumn(i, caption(text)), mi.Layout{Gap: mi.SpacingXs, AlignItems: mi.AlignStart})
	}
	file, about := mi.NewImage(), "A PNG file"
	file.SetLabel(about)
	if path, err := pngFile(); err == nil {
		file.SetFile(path)
	} else {
		about = err.Error()
	}

	live := imageOf("Rings", rings(96, 0), 1)
	phase := grown(slider("Phase", 0, 100, 0, 0))
	phase.OnNumberChanged(func(v float64) { live.SetPixels(pixels(rings(96, v/10), 1)) })

	fitted := sized(imageOf("Fitted", checkerboard(64, 64, 8, color.RGBA{200, 60, 60, 255}, light), 1), 240, 80)
	fits := []mi.ImageFit{mi.ImageFitContain, mi.ImageFitStretch}

	option := platformTweaks{
		macos: tweak{"AppKit: imageFrameStyle photo draws a photo's frame and shadow around it.", appKit("setImageFrameStyle:", 1)},
		gtk: tweak{
			"GTK: content-fit cover fills the frame, cropping what doesn't fit.",
			gtkCall("gtk_picture_set_content_fit", 2),
		},
		kde:     tweak{"Qt Quick: smooth off scales it pixel by pixel, sharp edges and all.", qtSet("smooth", false)},
		windows: tweak{"WinUI: Stretch UniformToFill fills the frame, cropping what doesn't fit.", winUI("Stretch", "UniformToFill")},
	}
	small := checkerboard(24, 12, 4, color.RGBA{30, 30, 30, 255}, color.RGBA{250, 200, 40, 255})
	return page(
		section("At their own size", mi.Lay(mi.NewRow(
			labelled(imageOf("Pixels at 1×", board, 1), "64 px at 1×"),
			// Half the points, each pixel its own on a 2× display.
			labelled(imageOf("Pixels at 2×", board, 2), "64 px at 2×"),
			labelled(file, about)), mi.Layout{Gap: mi.SpacingLg, AlignItems: mi.AlignEnd})),
		section("Live pixels", row(mi.SpacingMd, live, phase)),
		section("Try it", row(mi.SpacingMd, mi.NewText("Fit"),
			selectOf("Fit", []string{"Contain", "Stretch"}, 0, func(i int) { fitted.SetFit(fits[i]) })), fitted),
		platformOption(option, tweaked(sized(imageOf("Tweaked", small, 1), 192, 64), option)))
}

// ── Progress ────────────────────────────────────────────────────────────────

func progress(label string, value float64) *mi.Progress {
	p := mi.NewProgress()
	p.SetLabel(label)
	p.SetProgress(value)
	return p
}

func progressPage(*mi.Window) mi.Node {
	option := platformTweaks{
		macos: tweak{"AppKit: controlSize small draws a thinner bar, as in a status bar or a list row.", appKit("setControlSize:", 1)},
		gtk:   tweak{"GTK: show-text draws the percentage with the bar.", gtkCall("gtk_progress_bar_set_show_text", true)},
		kde: tweak{"Qt Quick: palette.highlight colours the filled part, in styles that draw it with the palette.", func(bar uintptr) {
			if palette := qtObject(bar, "palette"); palette != 0 {
				setQt(palette, "highlight", "#8e44ad")
			}
		}},
		windows: tweak{"WinUI: ShowPaused draws the bar in its paused state.", winUI("ShowPaused", "True")},
	}
	return page(section("Values", form(mi.Fr(1),
		mi.NewText("Not started"), progress("Not started", 0), mi.NewText("A third"), progress("A third", 1.0/3),
		mi.NewText("Done"), progress("Done", 1),
		mi.NewText("Unknown"), progress("Unknown", -1))), // Below 0 it's animated, as the platform does.
		progressPlayground(), platformOption(option, progress("Plain", 0.6), tweaked(progress("Tweaked", 0.6), option)))
}

func progressPlayground() mi.Node {
	value, unknown := 40.0, false
	bar, label, knob := grown(progress("Download", 0)), mi.NewText(""), slider("Value", 0, 100, 0, value)
	show := func() {
		label.SetText(fmt.Sprintf("Value (%.0f%%)", value))
		if unknown {
			bar.SetProgress(-1)
		} else {
			bar.SetProgress(value / 100)
		}
	}
	knob.OnNumberChanged(func(v float64) { value = v; show() })
	indeterminate := switchOf("Indeterminate", false, func(on bool) { unknown = on; show() })
	set := func(v float64, on bool) {
		value, unknown = v, on
		knob.SetValue(v)
		indeterminate.SetChecked(on)
		show()
	}
	// A pretend download: it connects for a second, then goes by steps.
	var download *mi.Button
	var timer *mi.Timer
	running := func(on bool) { knob.SetEnabled(!on); indeterminate.SetEnabled(!on); download.SetEnabled(!on) }
	download = button("Download", func() {
		running(true)
		set(0, true)
		timer = mi.After(time.Second, func() {
			timer = mi.Every(100*time.Millisecond, func() {
				if set(value+5, false); value >= 100 {
					timer.Stop()
					running(false)
				}
			})
		})
	})
	bar.OnDestroyed(func() {
		if timer != nil {
			timer.Stop()
		}
	})
	show()
	return section("Try it", form(mi.Fr(1), label, knob, mi.NewText("Indeterminate"), indeterminate), row(mi.SpacingMd, bar, download))
}

// ── Spinner ─────────────────────────────────────────────────────────────────

func spinner(label string, running bool) *mi.Spinner {
	s := mi.NewSpinner()
	s.SetLabel(label)
	s.SetRunning(running)
	return s
}

func spinnerPage(*mi.Window) mi.Node {
	option := platformTweaks{
		macos: tweak{"AppKit: controlSize small, as in a text field or a list row.", appKit("setControlSize:", 1)},
		gtk:   tweak{"GTK: a 32 px size request, as GNOME shows a page that's loading.", gtkCall("gtk_widget_set_size_request", 32, 32)},
		kde: tweak{"Qt Quick: a larger implicit size, as Kirigami pages show one while loading.", func(o uintptr) {
			setQt(o, "implicitWidth", 48.0)
			setQt(o, "implicitHeight", 48.0)
		}},
		windows: tweak{"WinUI: a ProgressRing can show a value: IsIndeterminate off, at 60 %.", winUI("IsIndeterminate", "False", "Value", "60")},
	}
	return page(section("States", row(mi.SpacingSm, spinner("Running", true), mi.NewText("Running")),
		row(mi.SpacingSm, spinner("Stopped", false), mi.NewText("Stopped: nothing shows, and the text stays put"))),
		spinnerPlayground(),
		platformOption(option, row(mi.SpacingSm, spinner("Plain", true), mi.NewText("Plain")),
			row(mi.SpacingSm, tweaked(spinner("Tweaked", true), option), mi.NewText("Tweaked"))))
}

func spinnerPlayground() mi.Node {
	photos, said := spinner("Photos", true), mi.NewText("Loading photos…")
	run := func(on bool) { photos.SetRunning(on); said.SetText(onOff(on, "Loading photos…", "Photos loaded")) }
	running := switchOf("Running", true, run)
	var timer *mi.Timer
	var load *mi.Button
	loading := func(on bool) {
		running.SetEnabled(!on)
		load.SetEnabled(!on)
		running.SetChecked(on)
		run(on)
	}
	load = button("Load for two seconds", func() {
		loading(true)
		timer = mi.After(2*time.Second, func() { loading(false) })
	})
	photos.OnDestroyed(func() {
		if timer != nil {
			timer.Stop()
		}
	})
	return section("Try it", row(mi.SpacingMd, mi.NewText("Running"), running, load), row(mi.SpacingSm, photos, said))
}
