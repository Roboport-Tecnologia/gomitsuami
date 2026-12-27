package main

import (
	"fmt"
	"strings"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

// ── Button ──────────────────────────────────────────────────────────────────

var roles = []struct {
	name string
	role mi.ButtonRole
}{
	{"Normal", mi.ButtonRoleNormal},
	{"Default", mi.ButtonRoleDefault},
	{"Cancel", mi.ButtonRoleCancel},
	{"Destructive", mi.ButtonRoleDestructive},
}

func buttonPage(*mi.Window) mi.Node {
	return page(buttonGallery(), buttonPlayground(), suggestedAction(), toggleButtons(), iconColors(), platformOption(cornered,
		row(mi.SpacingMd, roleButton("Default", mi.ButtonRoleDefault), tweaked(roleButton("Tweaked", mi.ButtonRoleDefault), cornered))))
}

var cornered = platformTweaks{
	macos: tweak{
		"AppKit: controlSize large makes a larger button, as macOS uses in sheets and onboarding.",
		appKit("setControlSize:", 3),
	},
	gtk:     tweak{"GTK: the circular style class rounds the button's ends.", gtkCall("gtk_widget_add_css_class", "circular")},
	kde:     tweak{"Qt Quick: a padding of 16 puts more room around the caption.", qtSet("padding", 16.0)},
	windows: tweak{"WinUI: a CornerRadius of 16 rounds the button's ends.", winUI("CornerRadius", "16")},
}

func roleButton(title string, role mi.ButtonRole) *mi.Button {
	return mi.With(mi.NewButton(title), func(b *mi.Button) { b.SetRole(role) })
}

// A row per role, a column per style, and the same disabled.
func buttonGallery() mi.Node {
	cells := []mi.Node{mi.NewText(""), mi.NewText("Bordered"), mi.NewText("Borderless"), mi.NewText("Disabled")}
	for _, r := range roles {
		borderless, disabled := roleButton(r.name, r.role), roleButton(r.name, r.role)
		borderless.SetStyle(mi.ButtonStyleBorderless)
		disabled.SetEnabled(false)
		cells = append(cells, mi.NewText(r.name),
			mi.NewRow(roleButton(r.name, r.role)), mi.NewRow(borderless), mi.NewRow(disabled))
	}
	fit := mi.MaxContent
	return section("Roles and styles", mi.Lay(mi.NewGrid([]mi.Tracker{fit, fit, fit, fit}, cells...),
		mi.Layout{ColumnGap: mi.SpacingLg, RowGap: mi.SpacingSm, AlignItems: mi.AlignCenter}))
}

func buttonPlayground() mi.Node {
	styles := []mi.ButtonStyle{mi.ButtonStyleAutomatic, mi.ButtonStyleBordered, mi.ButtonStyleBorderless, mi.ButtonStyleProminent}
	var names []string
	for _, r := range roles {
		names = append(names, r.name)
	}
	save := roleButton("Save", mi.ButtonRoleDefault)
	clicks, count := mi.NewText("Not clicked yet"), 0
	save.OnClicked(func() {
		count++
		clicks.SetText(onOff(count == 1, "Clicked once", fmt.Sprintf("Clicked %d times", count)))
	})
	label := textInput("Label", "Save", "")
	label.OnTextChanged(save.SetText)
	return section("Try it",
		form(mi.Fr(1),
			mi.NewText("Role"), mi.NewRow(selectOf("Role", names, 1, func(i int) { save.SetRole(roles[i].role) })),
			mi.NewText("Style"), mi.NewRow(selectOf("Style", []string{"Automatic", "Bordered", "Borderless", "Prominent"}, 0,
				func(i int) { save.SetStyle(styles[i]) })),
			mi.NewText("Label"), label,
			mi.NewText("Enabled"), switchOf("Enabled", true, save.SetEnabled)),
		row(mi.SpacingMd, save, clicks))
}

// The action a view suggests among others, in the accent fill, as a Git client's
// Commit: unlike a default button, it doesn't take Return.
func suggestedAction() mi.Node {
	done := mi.NewText("Nothing done yet")
	commit := button("Commit", func() { done.SetText("Committed") })
	commit.SetStyle(mi.ButtonStyleProminent)
	return section("A suggested action",
		row(mi.SpacingMd, button("Stash", func() { done.SetText("Stashed") }), commit, done))
}

// Buttons that stay pressed, as a text editor's formatting bar has them.
func toggleButtons() mi.Node {
	bold, borderless, italic := mi.NewToggleButton("Bold"), mi.NewToggleButton("Bold"), mi.NewToggleButton("Italic")
	bold.SetChecked(true)
	borderless.SetChecked(true)
	borderless.SetStyle(mi.ButtonStyleBorderless)
	italic.SetIcon(perToolkit("italic", "format-text-italic-symbolic", "format-text-italic", "\ue8db"))
	italic.SetIconOnly(true)
	state := mi.NewText("Bold")
	update := func() {
		var on []string
		if bold.Checked() {
			on = append(on, "Bold")
		}
		if italic.Checked() {
			on = append(on, "Italic")
		}
		if on == nil {
			on = []string{"Plain"}
		}
		state.SetText(strings.Join(on, " and "))
	}
	// Two buttons for one state: each follows the other.
	bold.OnToggled(func(on bool) { borderless.SetChecked(on); update() })
	borderless.OnToggled(func(on bool) { bold.SetChecked(on); update() })
	italic.OnToggled(func(bool) { update() })
	return section("Toggle buttons", row(mi.SpacingMd, bold, italic, borderless, state))
}

// A bookmark per colour, as a Git client's bookmark picker: the icon takes the
// colour, and the rest of the button stays the platform's.
func iconColors() mi.Node {
	icon := perToolkit("bookmark.fill", "user-bookmarks-symbolic", "bookmarks", "\ue8a4")
	picked := mi.NewText("Bookmark: None")
	var nodes []mi.Node
	for _, c := range []struct {
		name  string
		color mi.Color
	}{{"Red", mi.RGB(230, 60, 60)}, {"Orange", mi.RGB(240, 150, 30)}, {"Green", mi.RGB(50, 170, 80)}, {"Blue", mi.RGB(50, 120, 230)}} {
		b := button(c.name, func() { picked.SetText("Bookmark: " + c.name) })
		b.SetIcon(icon)
		b.SetIconOnly(true)
		b.SetTextColor(c.color)
		b.SetStyle(mi.ButtonStyleBorderless)
		nodes = append(nodes, b)
	}
	starred := mi.NewToggleButton("Bookmarked")
	starred.SetChecked(true)
	starred.SetIcon(icon)
	starred.SetTextColor(mi.RGB(240, 150, 30))
	return section("Icon colours", row(mi.SpacingSm, append(nodes, picked)...), row(mi.SpacingMd, starred))
}

// ── Checkbox ────────────────────────────────────────────────────────────────

func checkboxPage(*mi.Window) mi.Node {
	states := func(enabled bool) mi.Node {
		mixed := mi.NewCheckbox("Mixed")
		mixed.SetMixed(true)
		boxes := []*mi.Checkbox{checkbox("Unchecked", false), checkbox("Checked", true), mixed}
		r := row(mi.SpacingLg)
		for _, b := range boxes {
			b.SetEnabled(enabled)
			r.Add(b)
		}
		return r
	}
	option := platformTweaks{
		macos:   tweak{"AppKit: imagePosition trailing puts the box after its label.", appKit("setImagePosition:", 8)},
		gtk:     tweak{"GTK: the selection-mode style class, which themes draw as a round check.", gtkCall("gtk_widget_add_css_class", "selection-mode")},
		kde:     tweak{"Qt Quick: a spacing of 24 puts more room between the box and its label.", qtSet("spacing", 24.0)},
		windows: tweak{"WinUI: a CornerRadius of 10 makes the box round.", winUI("CornerRadius", "10")},
	}
	return page(section("States", states(true), states(false)), checkboxPlayground(), selectAll(),
		platformOption(option, row(mi.SpacingLg, checkbox("Plain", true), tweaked(checkbox("Tweaked", true), option))))
}

func checkboxPlayground() mi.Node {
	box := mi.NewCheckbox("Show hidden files")
	box.SetMixed(true)
	last := caption("Not clicked yet")
	label := textInput("Label", "Show hidden files", "")
	label.OnTextChanged(box.SetText)
	checked, mixed := switchOf("Checked", false, box.SetChecked), switchOf("Mixed", true, box.SetMixed)
	// A click leaves the mixed state wherever the platform lands.
	box.OnToggled(func(on bool) {
		checked.SetChecked(on)
		box.SetMixed(false)
		mixed.SetChecked(false)
		last.SetText(onOff(on, "Last click checked it", "Last click unchecked it"))
	})
	return section("Try it",
		form(mi.Fr(1), mi.NewText("Label"), label, mi.NewText("Checked"), checked, mi.NewText("Mixed"), mixed,
			mi.NewText("Enabled"), switchOf("Enabled", true, box.SetEnabled)),
		row(mi.SpacingMd, box, last))
}

// A box that checks the others: mixed while only some are.
func selectAll() mi.Node {
	fruit := []*mi.Checkbox{checkbox("Apples", true), checkbox("Pears", false), checkbox("Plums", false)}
	all := mi.NewCheckbox("All fruit")
	update := func() {
		on := 0
		for _, f := range fruit {
			if f.Checked() {
				on++
			}
		}
		all.SetChecked(on == len(fruit))
		all.SetMixed(on > 0 && on < len(fruit))
	}
	all.OnToggled(func(on bool) {
		for _, f := range fruit {
			f.SetChecked(on)
		}
		update()
	})
	under := mi.Lay(mi.NewColumn(), mi.Layout{Padding: mi.Symmetric(mi.Points(0), mi.SpacingXl), Gap: mi.SpacingSm})
	for _, f := range fruit {
		f.OnToggled(func(bool) { update() })
		under.Add(f)
	}
	update()
	return column(mi.SpacingSm, heading("Select all"), all, under)
}

// ── Switch ──────────────────────────────────────────────────────────────────

// setting is a caption and a switch, as settings screens pair them.
func setting(text *mi.Text, s *mi.Switch) mi.Node { return row(mi.SpacingMd, grown(text), s) }

func switchPage(*mi.Window) mi.Node {
	state := func(name string, on, enabled bool) mi.Node {
		s := switchOf(name, on, nil)
		s.SetEnabled(enabled)
		return setting(mi.NewText(name), s)
	}
	option := platformTweaks{
		macos:   tweak{"AppKit: controlSize small, as macOS uses in dense settings lists.", appKit("setControlSize:", 1)},
		gtk:     tweak{"GTK: state-set delays the switch's state by a second after it's flipped, as GNOME shows a setting that takes time to apply.", delayState},
		kde:     tweak{"Qt Quick: a Switch draws its own text beside the track.", qtSet("text", "Tweaked")},
		windows: tweak{"WinUI: OnContent and OffContent say On or Off beside the track.", winUI("OnContent", "On", "OffContent", "Off")},
	}
	return page(
		column(mi.SpacingSm, heading("States"), state("Off", false, true), state("On", true, true),
			state("Off, disabled", false, false), state("On, disabled", true, false)),
		switchPlayground(),
		platformOption(option, setting(mi.NewText("Plain"), switchOf("Plain", true, nil)),
			setting(mi.NewText("Tweaked"), tweaked(switchOf("Tweaked", true, nil), option))))
}

func switchPlayground() mi.Node {
	name, flipped, flips := mi.NewText("Wi-Fi"), caption("Not flipped yet"), 0
	on, enabled := checkbox("On", true), checkbox("Enabled", true)
	wifi := switchOf("Wi-Fi", true, func(value bool) {
		flips++
		on.SetChecked(value)
		flipped.SetText(onOff(flips == 1, "Flipped once", fmt.Sprintf("Flipped %d times", flips)))
	})
	on.OnToggled(wifi.SetChecked)
	enabled.OnToggled(wifi.SetEnabled)
	label := textInput("Label", "Wi-Fi", "")
	label.OnTextChanged(func(text string) { wifi.SetText(text); name.SetText(text) })
	return section("Try it",
		form(mi.Fr(1), mi.NewText("Label"), label, mi.NewText("On"), on, mi.NewText("Enabled"), enabled),
		setting(name, wifi), flipped)
}

// ── Slider ──────────────────────────────────────────────────────────────────

// wheel has a wheel notch move a slider by this much on GTK, whose page increment
// is ten steps, or the whole range without a step. The others' wheels are their
// own.
func wheel(s *mi.Slider, by float64) *mi.Slider {
	s.SetNativeTweak(mi.ToolkitGtk, func(scale uintptr) { pageIncrement(scale, by) })
	return s
}

func pageIncrement(scale uintptr, by float64) {
	callC(gtkLibrary, "gtk_adjustment_set_page_increment", callC(gtkLibrary, "gtk_range_get_adjustment", scale), by)
}

func sliderPage(*mi.Window) mi.Node {
	vertical := func(name string, value float64) mi.Node {
		s := wheel(slider(name, 0, 100, 0, value), 1)
		s.SetOrientation(mi.OrientationVertical)
		return s
	}
	disabled := slider("Disabled", 0, 100, 0, 70)
	disabled.SetEnabled(false)
	option := platformTweaks{
		macos: tweak{"AppKit: sliderType circular makes a dial, turned around its centre.", appKit("setSliderType:", 1)},
		gtk: tweak{"GTK: draw-value shows the value beside the scale.", func(scale uintptr) {
			callC(gtkLibrary, "gtk_scale_set_draw_value", scale, true)
			pageIncrement(scale, 1)
		}},
		kde:     tweak{"Qt Quick: snapMode SnapAlways makes the handle jump from step to step while dragged.", qtSet("snapMode", 1)},
		windows: tweak{"WinUI: TickFrequency and TickPlacement draw tick marks at every step.", winUI("TickFrequency", "1", "TickPlacement", "Outside")},
	}
	value := mi.NewText("4")
	knob := slider("Tweaked", 0, 10, 1, 4)
	knob.SetGrow(perToolkit(0.0, 1, 1, 1)) // AppKit's dial has a size of its own.
	knob.OnNumberChanged(func(v float64) { value.SetText(fmt.Sprintf("%.0f", v)) })
	return page(
		section("Horizontal",
			form(mi.Fr(1), mi.NewText("No step"), wheel(slider("No step", 0, 100, 0, 30), 1),
				// What a step does is the platform's: tick marks the knob stops at
				// on AppKit, snapping on WinUI, keyboard moves on GTK and Qt.
				mi.NewText("A step of 20"), wheel(slider("A step of 20", 0, 100, 20, 40), 20),
				mi.NewText("Disabled"), disabled),
			heading("Vertical"),
			mi.Lay(mi.NewRow(vertical("Bass", 20), vertical("Mid", 50), vertical("Treble", 80)),
				mi.Layout{Gap: mi.SpacingXl, Height: mi.Points(140)})),
		sliderPlayground(),
		platformOption(option, row(mi.SpacingMd, tweaked(knob, option), value)))
}

func sliderPlayground() mi.Node {
	value := mi.NewText("50")
	knob := grown(wheel(slider("Value", 0, 100, 0, 50), 1))
	knob.OnNumberChanged(func(v float64) { value.SetText(fmt.Sprintf("%.0f", v)) })
	// Tall when vertical, as wide as the row when horizontal: sliders take their
	// length from the layout.
	turn := func(index int) {
		if index == 1 {
			knob.SetOrientation(mi.OrientationVertical)
			knob.SetHeight(mi.Points(140))
			knob.SetGrow(0)
		} else {
			knob.SetOrientation(mi.OrientationHorizontal)
			knob.SetHeight(mi.Auto)
			knob.SetGrow(1)
		}
	}
	return section("Try it",
		form(mi.Fr(1), mi.NewText("Orientation"), mi.NewRow(selectOf("Orientation", []string{"Horizontal", "Vertical"}, 0, turn)),
			mi.NewText("Enabled"), switchOf("Enabled", true, knob.SetEnabled)),
		row(mi.SpacingMd, knob, value))
}

// ── Number input ────────────────────────────────────────────────────────────

func numberInputPage(*mi.Window) mi.Node {
	disabled := number("Disabled", 0, 100, 0, 7)
	disabled.SetEnabled(false)
	option := platformTweaks{
		macos: tweak{"AppKit: the rounded bezel style gives the field round ends.", func(view uintptr) {
			// mitsuami's own view: its field, then its stepper.
			send(ask(ask(view, "subviews", 0), "objectAtIndex:", 0), "setBezelStyle:", 1)
		}},
		gtk:     tweak{"GTK: a vertical spin button puts its buttons above and below the number.", gtkCall("gtk_orientable_set_orientation", 1)},
		kde:     tweak{"Qt Quick: wheelEnabled lets the mouse wheel change the number under the pointer.", qtSet("wheelEnabled", true)},
		windows: tweak{"WinUI: compact spin buttons show in a pop-up while the box has focus.", winUI("SpinButtonPlacementMode", "Compact")},
	}
	value := mi.NewText("5")
	five := number("Tweaked", 1, 10, 0, 5)
	five.OnNumberChanged(func(v float64) { value.SetText(fmt.Sprintf("%.0f", v)) })
	return page(
		section("Spin boxes", form(mi.MaxContent,
			mi.NewText("Copies (1 to 99)"), number("Copies", 1, 99, 0, 2),
			// GTK sizes a spin box for its range's widest number.
			mi.NewText("Memory, MB (16 to 4096, by 16)"), number("Memory", 16, 4096, 16, 512),
			mi.NewText("Disabled"), disabled)),
		numberPlayground(),
		platformOption(option, row(mi.SpacingMd, tweaked(five, option), value)))
}

func numberPlayground() mi.Node {
	said := mi.NewText("The app has 10")
	value, most, step := number("Value", 0, 100, 1, 10), number("Maximum", 1, 100000, 0, 100), number("Step", 1, 1000, 0, 1)
	show := func(v float64) { said.SetText(fmt.Sprintf("The app has %.0f", v)) }
	setRange := func(float64) {
		value.SetRange(0, most.Value(), step.Value()) // It clamps the value.
		show(value.Value())
	}
	most.OnNumberChanged(setRange)
	step.OnNumberChanged(setRange)
	value.OnNumberChanged(show)
	return section("Try it", form(mi.MaxContent, mi.NewText("Maximum"), most, mi.NewText("Step"), step,
		mi.NewText("Enabled"), switchOf("Enabled", true, value.SetEnabled),
		mi.NewText("Wraps round"), switchOf("Wraps round", false, value.SetWrapAround),
		mi.NewText("Value"), value), said)
}

// ── Colour well ─────────────────────────────────────────────────────────────

func hexOf(c mi.Color) string {
	if c.Semantic != mi.SemanticColorNone {
		return ""
	}
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func colorWell(label string, color mi.Color, changed func(mi.Color)) *mi.ColorWell {
	w := mi.NewColorWell()
	w.SetLabel(label)
	w.SetColor(color)
	if changed != nil {
		w.OnColorChanged(changed)
	}
	return w
}

func colorWellPage(*mi.Window) mi.Node {
	disabled := colorWell("Disabled", mi.RGB(16, 124, 16), nil)
	disabled.SetEnabled(false)
	option := platformTweaks{
		macos: tweak{"AppKit: the expanded style adds a button for the colour panel beside the swatch.", appKit("setColorWellStyle:", 2)},
		gtk: tweak{"GTK: the colour dialog takes the app's title.", func(b uintptr) {
			if dialog := callC(gtkLibrary, "gtk_color_dialog_button_get_dialog", b); dialog != 0 {
				callC(gtkLibrary, "gtk_color_dialog_set_title", dialog, "Pick a Highlight")
			}
		}},
		kde:     tweak{"Qt Quick: a flat button shows only its swatch until the pointer is over it.", qtSet("flat", true)},
		windows: tweak{"WinUI: a corner radius makes the button a pill.", winUI("CornerRadius", "16")},
	}
	start := mi.RGB(255, 185, 0)
	hex := mi.NewText(hexOf(start))
	return page(
		section("Colour wells", form(mi.MaxContent, mi.NewText("Blue"), colorWell("Blue", mi.RGB(0, 120, 215), nil),
			mi.NewText("Orange"), colorWell("Orange", mi.RGB(255, 140, 0), nil), mi.NewText("Disabled"), disabled)),
		colorPlayground(),
		platformOption(option, row(mi.SpacingMd,
			tweaked(colorWell("Highlight", start, func(c mi.Color) { hex.SetText(hexOf(c)) }), option), hex)))
}

func colorPlayground() mi.Node {
	start := mi.RGB(0, 120, 215)
	hex := colored(hexOf(start), start)
	hex.SetFontWeight(mi.FontWeightBold)
	show := func(c mi.Color) { hex.SetText(hexOf(c)); hex.SetTextColor(c) }
	picked, picks := caption("Picked 0 time(s)"), 0
	// The app's sets aren't picks: only the user's come here.
	well := colorWell("Colour", start, func(c mi.Color) {
		picks++
		picked.SetText(fmt.Sprintf("Picked %d time(s)", picks))
		show(c)
	})
	set := func(name string, c mi.Color) mi.Node { return button(name, func() { well.SetColor(c); show(c) }) }
	return section("Try it", row(mi.SpacingMd, well, hex),
		row(mi.SpacingSm, mi.NewText("Set from the app:"), set("Red", mi.RGB(232, 17, 35)),
			set("Green", mi.RGB(0, 204, 106)), set("Purple", mi.RGB(107, 105, 214))),
		captioned(switchOf("Enabled", true, well.SetEnabled)), picked)
}

// ── Select and radio group ──────────────────────────────────────────────────

var sizes = []string{"Small", "Medium", "Large"}

func optionsOf(text string) []string {
	var out []string
	for o := range strings.SplitSeq(text, ",") {
		if o = strings.TrimSpace(o); o != "" {
			out = append(out, o)
		}
	}
	return out
}

func selectPage(*mi.Window) mi.Node {
	disabled := selectOf("Disabled", sizes, 1, nil)
	disabled.SetEnabled(false)
	option := platformTweaks{
		macos:   tweak{"AppKit: bordered off makes a borderless pop-up, as in toolbars and \"Sort by\" menus.", appKit("setBordered:", 0)},
		gtk:     tweak{"GTK: enable-search puts a search entry in the pop-up: open it to see.", gtkCall("gtk_drop_down_set_enable_search", true)},
		kde:     tweak{"Qt Quick: flat draws the combo box without a frame until hovered.", qtSet("flat", true)},
		windows: tweak{"WinUI: Header draws a caption above the combo box, WinUI's own way to label it.", winUI("Header", "Size")},
	}
	return page(
		section("Selects", form(mi.Fr(1),
			mi.NewText("First option"), mi.NewRow(selectOf("First option", sizes, 0, nil)),
			mi.NewText("Chosen"), mi.NewRow(selectOf("Chosen", sizes, 2, nil)),
			mi.NewText("Disabled"), mi.NewRow(disabled),
			mi.NewText("A long option"), mi.NewRow(selectOf("A long option", []string{"Short", "A much, much longer option"}, 0, nil)))),
		selectPlayground(),
		platformOption(option, row(mi.SpacingLg, selectOf("Plain", sizes, 1, nil), tweaked(selectOf("Tweaked", sizes, 1, nil), option))))
}

func selectPlayground() mi.Node {
	first := "Red, Green, Blue"
	chosen := caption("")
	color := selectOf("Color", optionsOf(first), 0, nil)
	show := func() {
		if options, i := color.Options(), color.Selected(); i >= 0 && i < len(options) {
			chosen.SetText(fmt.Sprintf("Chosen: %s (option %d)", options[i], i+1))
		} else {
			chosen.SetText("No options")
		}
	}
	color.OnSelectionChanged(func(int) { show() })
	text := textInput("Options", first, "Comma-separated")
	text.OnTextChanged(func(value string) {
		index, options := color.Selected(), optionsOf(value)
		color.SetOptions(options...)
		if len(options) > 0 {
			color.SetSelected(min(max(index, 0), len(options)-1))
		}
		show()
	})
	show()
	return section("Try it", form(mi.Fr(1), mi.NewText("Options"), text,
		mi.NewText("Enabled"), switchOf("Enabled", true, color.SetEnabled), mi.NewText("Color"), mi.NewRow(color)), chosen)
}

func radioGroup(label string, options []string, selected int) *mi.RadioGroup {
	g := mi.NewRadioGroup()
	g.SetLabel(label)
	g.SetOptions(options...)
	g.SetSelected(selected)
	return g
}

func radioGroupPage(*mi.Window) mi.Node {
	labelled := func(name string, selected int, enabled bool) mi.Node {
		g := radioGroup(name, sizes, selected)
		g.SetEnabled(enabled)
		return column(mi.SpacingXs, mi.NewText(name), g) // Groups draw no caption.
	}
	option := platformTweaks{
		macos:   tweak{"AppKit: a horizontal stack view puts the buttons side by side.", appKit("setOrientation:", 0)},
		gtk:     tweak{"GTK: a horizontal box puts the buttons side by side.", gtkCall("gtk_orientable_set_orientation", 0)},
		kde:     tweak{"Qt Quick: the column's spacing, here none.", qtSet("spacing", 0.0)},
		windows: tweak{"WinUI: Header draws a caption above the buttons, WinUI's own way to label them.", winUI("Header", "Size")},
	}
	apart := mi.Layout{Gap: mi.SpacingXl, AlignItems: mi.AlignStart}
	return page(
		section("Radio groups", mi.Lay(mi.NewRow(labelled("None chosen", -1, true), labelled("Chosen", 1, true), labelled("Disabled", 2, false)), apart)),
		radioPlayground(),
		platformOption(option, mi.Lay(mi.NewRow(radioGroup("Plain", sizes, 1), tweaked(radioGroup("Tweaked", sizes, 1), option)), apart)))
}

func radioPlayground() mi.Node {
	first := "Red, Green, Blue"
	group, chosen := radioGroup("Color", optionsOf(first), -1), caption("None chosen")
	show := func() {
		if options, i := group.Options(), group.Selected(); i >= 0 && i < len(options) {
			chosen.SetText("Chosen: " + options[i])
		} else {
			chosen.SetText("None chosen")
		}
	}
	group.OnSelectionChanged(func(int) { show() })
	text := textInput("Options", first, "Comma-separated")
	text.OnTextChanged(func(value string) {
		index, options := group.Selected(), optionsOf(value)
		group.SetOptions(options...)
		if index >= len(options) {
			index = -1
		}
		group.SetSelected(index)
		show()
	})
	return section("Try it",
		form(mi.Fr(1), mi.NewText("Options"), text, mi.NewText("Enabled"), switchOf("Enabled", true, group.SetEnabled)),
		group, row(mi.SpacingMd, button("Clear", func() { group.SetSelected(-1); show() }), chosen))
}

// ── Menu button and split button ────────────────────────────────────────────

func plusIcon() string { return perToolkit("plus", "list-add-symbolic", "list-add", "\ue710") }

func items(titles ...string) []mi.MenuEntry {
	var out []mi.MenuEntry
	for _, t := range titles {
		if t == "" {
			out = append(out, mi.MenuSeparator{})
		} else {
			out = append(out, mi.MenuItem{Title: t})
		}
	}
	return out
}

func menuButton(title string, entries ...mi.MenuEntry) *mi.MenuButton {
	return mi.With(mi.NewMenuButton(title), func(b *mi.MenuButton) { b.SetMenu(entries...) })
}

func menuButtonPage(*mi.Window) mi.Node {
	menu := items("Disc image…", "Folder…", "", "Guest tools")
	icon, only, borderless, disabled := menuButton("Add", menu...), menuButton("Add", menu...), menuButton("Add", menu...), menuButton("Add", menu...)
	for _, b := range []*mi.MenuButton{icon, only, borderless} {
		b.SetIcon(plusIcon())
	}
	only.SetIconOnly(true)
	only.SetTooltip("Add")
	borderless.SetStyle(mi.ButtonStyleBorderless)
	disabled.SetEnabled(false)
	option := platformTweaks{
		macos:   tweak{"AppKit: a large control size, as prominent toolbar and sheet buttons use.", appKit("setControlSize:", 3)},
		gtk:     tweak{"GTK: direction up opens the popover above the button, and turns its arrow.", gtkCall("gtk_menu_button_set_direction", 0)},
		kde:     tweak{"Qt Quick: flat draws the button without a frame until hovered.", qtSet("flat", true)},
		windows: tweak{"WinUI: CornerRadius rounds the button into a pill.", winUI("CornerRadius", "16")},
	}
	short := items("Disc image…", "Folder…")
	return page(section("Menu buttons", row(mi.SpacingMd, menuButton("Add", menu...), icon, only, borderless, disabled)),
		machineMenu(), gitFlow(),
		platformOption(option, row(mi.SpacingLg, menuButton("Plain", short...), tweaked(menuButton("Tweaked", short...), option))))
}

// A machine's actions, whose items follow its state: each has an Update that reads
// it, and the menu is sent again when what they read changed.
func machineMenu() mi.Node {
	running, speed, sound, log := false, "Normal", true, "Nothing chosen yet"
	state, status := grown(mi.NewText("")), caption("")
	refresh := func() {
		state.SetText("Windows 98 is " + onOff(running, "running", "off"))
		status.SetText(fmt.Sprintf("%s · speed %s · sound %s", log, speed, onOff(sound, "on", "off")))
	}
	speeds := mi.Submenu{Title: "Speed"}
	for _, name := range []string{"Slow", "Normal", "Fast"} {
		speeds.Items = append(speeds.Items, mi.MenuItem{
			Title: name, Action: func() { speed = name; refresh() },
			Update: func(m *mi.MenuItem) { m.Check = mi.Radio(name == speed) },
		})
	}
	actions := menuButton("Actions",
		mi.MenuItem{
			Action: func() { running = !running; log = onOff(running, "Started", "Stopped"); refresh() },
			Update: func(m *mi.MenuItem) { m.Title = onOff(running, "Stop", "Start") },
		},
		mi.MenuItem{
			Title: "Reset", Action: func() { log = "Reset"; refresh() },
			Update: func(m *mi.MenuItem) { m.Disabled = !running },
		},
		mi.MenuSeparator{}, speeds,
		mi.MenuItem{
			Title: "Sound", Action: func() { sound = !sound; refresh() },
			Update: func(m *mi.MenuItem) { m.Check = mi.Checked(sound) },
		})
	refresh()
	return section("A machine", row(mi.SpacingMd, state, actions), status)
}

// A menu that depends on the moment it opens: the branch chosen then.
func gitFlow() mi.Node {
	branches := []string{"main", "feature/login", "release/2.0"}
	log, branch := caption("Nothing chosen yet"), selectOf("Branch", branches, 0, nil)
	flow := mi.NewMenuButton("Git-Flow")
	flow.BuildMenu(func() []mi.MenuEntry {
		entries := []mi.MenuEntry{mi.MenuItem{Title: "Start Feature…", Action: func() { log.SetText("Started a feature") }}}
		if name := branches[branch.Selected()]; name != "main" {
			entries = append(entries, mi.MenuItem{Title: "Finish " + name, Action: func() { log.SetText("Finished " + name) }})
		}
		return entries
	})
	return section("Built as it opens", row(mi.SpacingMd, branch, flow), log)
}

func splitButton(title string, entries ...mi.MenuEntry) *mi.SplitButton {
	return mi.With(mi.NewSplitButton(title), func(b *mi.SplitButton) { b.SetMenu(entries...) })
}

func splitButtonPage(*mi.Window) mi.Node {
	menu := items("Folder…", "Disc image…")
	icon, only, borderless, disabled := splitButton("Add", menu...), splitButton("Add", menu...), splitButton("Add", menu...), splitButton("Add", menu...)
	for _, b := range []*mi.SplitButton{icon, only, borderless} {
		b.SetIcon(plusIcon())
	}
	only.SetIconOnly(true)
	only.SetTooltip("Add")
	borderless.SetStyle(mi.ButtonStyleBorderless)
	disabled.SetEnabled(false)
	option := platformTweaks{
		macos: tweak{"AppKit: the unified style, one segment whose menu opens when it's held down.", appKit("setStyle:", 1)},
		gtk: tweak{
			"GTK: direction up opens the popover above the button, and turns its arrow.",
			func(w uintptr) { callC(adwLibrary, "adw_split_button_set_direction", w, 0) },
		},
		kde:     tweak{"Qt Quick: flat draws the buttons without a frame until hovered.", qtSet("flat", true)},
		windows: tweak{"WinUI: CornerRadius rounds the button into a pill.", winUI("CornerRadius", "16")},
	}
	return page(section("Split buttons", row(mi.SpacingMd, splitButton("Add", menu...), icon, only, borderless, disabled)), rebaseMenu(),
		platformOption(option, row(mi.SpacingLg, splitButton("Plain", menu...), tweaked(splitButton("Tweaked", menu...), option))))
}

// A rebase stopped at a commit, as a Git client shows one.
func rebaseMenu() mi.Node {
	commits := []string{"Add the parser", "Fix a typo", "Speed up the lexer", "Update the docs"}
	at := 1 // The commit it stopped at; past the end, it's done.
	where, log := mi.NewText(""), caption("Stopped at “Fix a typo”")
	message := grown(textInput("Message", "", "A new message for this commit"))
	next := mi.NewSplitButton("Continue")
	refresh := func() {
		done := at >= len(commits)
		if done {
			where.SetText("The rebase is done")
		} else {
			where.SetText(fmt.Sprintf("Rebasing: commit %d of %d, “%s”", at+1, len(commits), commits[at]))
		}
		message.SetEnabled(!done)
		next.SetEnabled(!done)
	}
	advance := func(what string) { log.SetText(what); at++; refresh() }
	next.OnClicked(func() { advance("Applied “" + commits[at] + "”") })
	next.SetMenu(
		mi.MenuItem{Title: "Commit to Edit", Action: func() {
			what := "Committed “" + strings.TrimSpace(message.Text()) + "”"
			message.SetText("")
			advance(what)
		}, Update: func(m *mi.MenuItem) { m.Disabled = strings.TrimSpace(message.Text()) == "" }},
		mi.MenuItem{Title: "Skip", Action: func() { advance("Skipped “" + commits[at] + "”") }},
		mi.MenuSeparator{},
		mi.MenuItem{Title: "Abort", Action: func() {
			at = 1
			message.SetText("")
			log.SetText("Aborted, and started again at “Fix a typo”")
			refresh()
		}})
	refresh()
	return section("A rebase", where, row(mi.SpacingMd, message, next), log)
}
