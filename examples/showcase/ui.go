package main

import (
	"os"
	"path/filepath"
	"runtime"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

// What the pages share.

// secondary is the colour of what matters less.
const secondary = mi.SemanticColorSecondaryLabel

// perToolkit picks what differs by toolkit: an icon's name, mostly.
func perToolkit[T any](macos, gtk, kde, windows T) T {
	switch mi.RunningToolkit() {
	case mi.ToolkitAppkit:
		return macos
	case mi.ToolkitGtk:
		return gtk
	case mi.ToolkitQt:
		return kde
	}
	return windows
}

func styled(text string, style mi.TextStyle) *mi.Text {
	return mi.With(mi.NewText(text), func(t *mi.Text) { t.SetTextStyle(style) })
}

func heading(text string) *mi.Text { return styled(text, mi.TextStyleHeadline) }
func caption(text string) *mi.Text { return styled(text, mi.TextStyleCaption) }

func colored(text string, color mi.Colorer) *mi.Text {
	return mi.With(mi.NewText(text), func(t *mi.Text) { t.SetTextColor(color) })
}

func column(gap mi.Lengther, children ...mi.Node) *mi.Container {
	return mi.Lay(mi.NewColumn(children...), mi.Layout{Gap: gap})
}

// section is a heading and what's under it.
func section(title string, children ...mi.Node) *mi.Container {
	return column(mi.SpacingMd, append([]mi.Node{heading(title)}, children...)...)
}

// page is a page's sections, padded, apart.
func page(children ...mi.Node) *mi.Container {
	return mi.Lay(mi.NewColumn(children...), mi.Layout{Padding: mi.SpacingXl, Gap: mi.SpacingXl})
}

// row is children side by side, level.
func row(gap mi.Lengther, children ...mi.Node) *mi.Container {
	return mi.Lay(mi.NewRow(children...), mi.Layout{Gap: gap, AlignItems: mi.AlignCenter})
}

// form is labels in a column as wide as the widest, each beside its field.
func form(fields mi.Tracker, cells ...mi.Node) *mi.Container {
	return mi.Lay(mi.NewGrid([]mi.Tracker{mi.MaxContent, fields}, cells...), mi.Layout{
		ColumnGap: mi.SpacingMd, RowGap: mi.SpacingSm, AlignItems: mi.AlignCenter,
	})
}

// listRow is a list's row, with the room around its text rows have.
func listRow(children ...mi.Node) *mi.Container {
	return mi.Lay(mi.NewRow(children...), mi.Layout{Padding: mi.Symmetric(mi.SpacingXs, mi.SpacingMd)})
}

func grown[N mi.Node](node N) N { return mi.Lay(node, mi.Layout{Grow: 1}) }

func sized[N mi.Node](node N, width, height float64) N {
	var l mi.Layout
	if width > 0 {
		l.Width = mi.Points(width)
	}
	if height > 0 {
		l.Height = mi.Points(height)
	}
	return mi.Lay(node, l)
}

func button(title string, clicked func()) *mi.Button {
	b := mi.NewButton(title)
	b.OnClicked(clicked)
	return b
}

func switchOf(label string, on bool, toggled func(bool)) *mi.Switch {
	s := mi.NewSwitch(label)
	s.SetChecked(on)
	if toggled != nil {
		s.OnToggled(toggled)
	}
	return s
}

// captioned is a switch beside its label, which most platforms' switches only read
// out.
func captioned(s *mi.Switch) mi.Node { return row(mi.SpacingSm, mi.NewText(s.Text()), s) }

func checkbox(label string, on bool) *mi.Checkbox {
	return mi.With(mi.NewCheckbox(label), func(c *mi.Checkbox) { c.SetChecked(on) })
}

func selectOf(label string, options []string, selected int, changed func(int)) *mi.Select {
	s := mi.NewSelect()
	s.SetLabel(label)
	s.SetOptions(options...)
	s.SetSelected(selected)
	if changed != nil {
		s.OnSelectionChanged(changed)
	}
	return s
}

func number(label string, least, most, step, value float64) *mi.NumberInput {
	n := mi.NewNumberInput()
	n.SetLabel(label)
	n.SetRange(least, most, step) // First: it clamps the value.
	n.SetValue(value)
	return n
}

func slider(label string, least, most, step, value float64) *mi.Slider {
	s := mi.NewSlider()
	s.SetLabel(label)
	s.SetRange(least, most, step)
	s.SetValue(value)
	return s
}

func textInput(label, text, placeholder string) *mi.TextInput {
	t := mi.NewTextInput(text)
	t.SetA11yLabel(label)
	t.SetPlaceholder(placeholder)
	return t
}

func onOff(on bool, yes, no string) string {
	if on {
		return yes
	}
	return no
}

// exampleFolder is a folder of an example's own for the files it makes. Linux's
// temporary folder is shared by every user, who could make this one first and
// plant links in it, so there it's the user's cache folder's; macOS's and
// Windows' are per user.
func exampleFolder(name string) string {
	base := os.TempDir()
	if runtime.GOOS == "linux" {
		if cache, err := os.UserCacheDir(); err == nil {
			base = cache
		}
	}
	return filepath.Join(base, name)
}

// makeFile writes a file if it's missing. One that can't be written is missing
// from its page, which says so when it's used.
func makeFile(path, text string) {
	if _, err := os.Stat(path); err == nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte(text), 0o644)
}
