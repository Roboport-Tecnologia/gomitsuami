package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

// ── Text ────────────────────────────────────────────────────────────────────

func textPage(*mi.Window) mi.Node {
	styles := column(mi.SpacingXs)
	for _, s := range []struct {
		name  string
		style mi.TextStyle
	}{
		{"Large title", mi.TextStyleLargeTitle},
		{"Title", mi.TextStyleTitle},
		{"Headline", mi.TextStyleHeadline},
		{"Body", mi.TextStyleBody},
		{"Callout", mi.TextStyleCallout},
		{"Caption", mi.TextStyleCaption},
		{"Monospace", mi.TextStyleMonospace},
	} {
		styles.Add(styled(s.name, s.style))
	}
	selectable := func(text string) mi.Node {
		return mi.With(mi.NewText(text), func(t *mi.Text) { t.SetSelectable(true) })
	}
	option := platformTweaks{
		macos: tweak{
			"AppKit: allowsExpansionToolTips shows the whole text in a tooltip, under the pointer, when it's cut off.",
			appKit("setAllowsExpansionToolTips:", 1),
		},
		gtk:     tweak{"GTK: Pango attributes style runs of the text, here all of it underlined.", underline},
		kde:     tweak{"Qt Quick: textFormat MarkdownText renders the text as Markdown.", qtSet("textFormat", 3)},
		windows: tweak{"WinUI: CharacterSpacing spreads the letters, in thousandths of an em.", winUI("CharacterSpacing", "200")},
	}
	// Markup only where the tweak renders it; on AppKit, a line too long to fit,
	// for the tooltip.
	plain := "text, as the tweak shows it"
	sample := perToolkit("text, cut off where the line ends: hover over it to read the rest, as Finder shows a file name too long for its column",
		plain, "text, with **some** of it _marked up_", plain)
	line := func(text string) *mi.Text { return mi.With(mi.NewText(text), func(t *mi.Text) { t.SetMaxLines(1) }) }
	return page(section("Styles", styles), textPlayground(),
		section("Selectable",
			form(mi.MaxContent, mi.NewText("Licence key"), selectable("ABCD-1234-EFGH-5678"), mi.NewText("Machine"), selectable("Windows 98 SE, 64 MB")),
			caption("Drag across the values to select them, and copy them.")),
		platformOption(option, line("Plain "+sample), tweaked(line("Tweaked "+sample), option)))
}

// underline underlines a GTK label's text, by Pango's attributes. The list takes
// the attribute, and the label a reference of its own to the list.
func underline(label uintptr) {
	list := callC(pangoLibrary, "pango_attr_list_new")
	callC(pangoLibrary, "pango_attr_list_insert", list, callC(pangoLibrary, "pango_attr_underline_new", 1))
	callC(gtkLibrary, "gtk_label_set_attributes", label, list)
	callC(pangoLibrary, "pango_attr_list_unref", list)
}

func textPlayground() mi.Node {
	paragraph := sized(mi.NewText("Being native on each platform is this toolkit's reason to exist. Widgets behave, size, animate and "+
		"respond as the platform's own controls do, and text is set in the platform's own type ramp, wrapping and cut off as it "+
		"wraps and cuts off."), 320, 0)
	paragraph.SetMaxLines(2)
	paragraph.SetTextDirection(mi.TextDirectionLtr)

	linesLabel, widthLabel := mi.NewText("Lines (2)"), mi.NewText("Width (320)")
	lines, width := slider("Lines", 0, 6, 1, 2), slider("Width", 120, 480, 0, 320)
	lines.OnNumberChanged(func(v float64) {
		linesLabel.SetText(onOff(v < 1, "Lines (all)", fmt.Sprintf("Lines (%.0f)", v)))
		paragraph.SetMaxLines(float64(int(v)))
	})
	width.OnNumberChanged(func(v float64) {
		widthLabel.SetText(fmt.Sprintf("Width (%.0f)", v))
		paragraph.SetWidth(mi.Points(v))
	})
	cuts := []mi.Truncation{mi.TruncationStart, mi.TruncationMiddle, mi.TruncationEnd}
	colors := []mi.Colorer{
		mi.SemanticColorLabel, secondary, mi.SemanticColorAccent, mi.SemanticColorError,
		mi.SemanticColorWarning, mi.SemanticColorSuccess, mi.RGB(0x80, 0x40, 0xC0),
	}
	weights := []mi.FontWeight{mi.FontWeightRegular, mi.FontWeightMedium, mi.FontWeightSemibold, mi.FontWeightBold}
	aligns := []mi.TextAlign{mi.TextAlignStart, mi.TextAlignCenter, mi.TextAlignEnd}
	choice := func(label string, options string, selected int, set func(int)) []mi.Node {
		return []mi.Node{mi.NewText(label), mi.NewRow(selectOf(label, optionsOf(options), selected, set))}
	}
	cells := []mi.Node{linesLabel, lines}
	cells = append(cells, choice("Cut off at", "Start, Middle, End", 2, func(i int) { paragraph.SetTruncation(cuts[i]) })...)
	cells = append(cells, widthLabel, width)
	cells = append(cells, choice("Colour", "Label, Secondary label, Accent, Error, Warning, Success, Fixed purple", 0,
		func(i int) { paragraph.SetTextColor(colors[i]) })...)
	cells = append(cells, choice("Weight", "Regular, Medium, Semibold, Bold", 0, func(i int) { paragraph.SetFontWeight(weights[i]) })...)
	cells = append(cells, choice("Alignment", "Start, Center, End", 0, func(i int) { paragraph.SetTextAlign(aligns[i]) })...)
	cells = append(cells, mi.NewText("Italic"), mi.NewRow(switchOf("Italic", false, paragraph.SetItalic)),
		mi.NewText("Right to left"), mi.NewRow(switchOf("Right to left", false, func(on bool) {
			if on {
				paragraph.SetTextDirection(mi.TextDirectionRtl)
			} else {
				paragraph.SetTextDirection(mi.TextDirectionLtr)
			}
		})))
	return section("Try it", form(mi.Fr(1), cells...), paragraph)
}

// ── Text input ──────────────────────────────────────────────────────────────

func textInputPage(*mi.Window) mi.Node {
	readOnly, disabled := textInput("Read-only", "ABCD-1234-EFGH", ""), textInput("Disabled", "Can't edit this", "")
	readOnly.SetReadOnly(true)
	disabled.SetEnabled(false)
	option := platformTweaks{
		macos: tweak{"AppKit: bezeled off draws the field without its border, as fields edited in place are.", appKit("setBezeled:", 0)},
		gtk: tweak{
			"GTK: an entry can show icons at either end; this one a search icon.",
			gtkCall("gtk_entry_set_icon_from_icon_name", 0, "system-search-symbolic"),
		},
		kde:     tweak{"Qt Quick: maximumLength stops the field at 8 characters: type to see.", qtSet("maximumLength", 8)},
		windows: tweak{"WinUI: Header draws a caption above the text box, WinUI's own way to label it.", winUI("Header", "Name")},
	}
	return page(
		section("Fields", form(mi.Fr(1),
			mi.NewText("Empty"), textInput("Empty", "", "A placeholder"),
			mi.NewText("With text"), textInput("With text", "Ada Lovelace", ""),
			mi.NewText("Read-only"), readOnly, mi.NewText("Disabled"), disabled,
			mi.NewText("Long"), textInput("Long", "A line of text much longer than the field is wide, to scroll through", ""))),
		checkedFields(), textInputPlayground(),
		platformOption(option, textInput("Plain", "", "Plain"), tweaked(textInput("Tweaked", "", "Tweaked"), option)))
}

func emailError(text string) string {
	user, host, _ := strings.Cut(text, "@")
	if text != "" && (user == "" || !strings.Contains(host, ".")) {
		return "An email address has a name, an @ and a domain"
	}
	return "" // An empty field isn't wrong yet.
}

func portError(text string) string {
	if n, err := strconv.ParseUint(text, 10, 16); text != "" && (err != nil || n == 0) {
		return "A port is a number from 1 to 65535"
	}
	return ""
}

// Fields that say what's wrong with what's typed, under it.
func checkedFields() mi.Node {
	grid := form(mi.Fr(1))
	add := func(name string, field *mi.TextInput, errorOf func(string) string) {
		blank, message := mi.NewText(""), caption("")
		check := func(text string) {
			wrong := errorOf(text)
			field.SetError(wrong)
			message.SetText(wrong)
			blank.SetHidden(wrong == "")
			message.SetHidden(wrong == "")
		}
		field.OnTextChanged(check)
		check(field.Text())
		grid.Add(mi.NewText(name), field, blank, message)
	}
	email := textInput("Email", "", "name@example.com")
	email.SetPurpose(mi.InputPurposeEmail)
	add("Email", email, emailError)
	add("Port", textInput("Port", "8080x", ""), portError)
	return section("Checked", grid)
}

func textInputPlayground() mi.Node {
	purposes := []mi.InputPurpose{mi.InputPurposeText, mi.InputPurposeEmail, mi.InputPurposeUrl, mi.InputPurposePhone}
	name, status := textInput("Name", "", "Your name"), caption("")
	last := "; press Return to submit"
	update := func() { status.SetText(fmt.Sprintf("%d characters%s", mi.CountGraphemes(name.Text()), last)) }
	name.OnSubmitted(func() { last = fmt.Sprintf("; submitted %q", name.Text()); update() })
	name.OnTextChanged(func(string) { update() })
	update()
	placeholder := textInput("Placeholder", "Your name", "")
	placeholder.OnTextChanged(name.SetPlaceholder)
	return section("Try it", form(mi.Fr(1),
		mi.NewText("Placeholder"), placeholder,
		mi.NewText("For"), mi.NewRow(selectOf("For", []string{"Text", "Email", "URL", "Phone"}, 0, func(i int) { name.SetPurpose(purposes[i]) })),
		mi.NewText("Read-only"), switchOf("Read-only", false, name.SetReadOnly),
		mi.NewText("Enabled"), switchOf("Enabled", true, name.SetEnabled),
		mi.NewText("Name"), name), status)
}

// ── Password input ──────────────────────────────────────────────────────────

func password(label, text, placeholder string) *mi.PasswordInput {
	p := mi.NewPasswordInput(text)
	p.SetA11yLabel(label)
	p.SetPlaceholder(placeholder)
	return p
}

func passwordInputPage(*mi.Window) mi.Node {
	option := platformTweaks{
		macos: tweak{
			"AppKit: echosBullets off shows nothing as you type, not even bullets.",
			func(view uintptr) { send(ask(view, "cell", 0), "setEchosBullets:", 0) },
		},
		gtk:     tweak{"GTK: show-peek-icon adds the eye button that shows the password.", gtkCall("gtk_password_entry_set_show_peek_icon", true)},
		kde:     tweak{"Kirigami: showPassword starts with the password shown; the eye button hides it.", qtSet("showPassword", true)},
		windows: tweak{"WinUI: PasswordChar hides the text behind asterisks instead of dots.", winUI("PasswordChar", "*")},
	}
	return page(signIn(), passwordPlayground(), platformOption(option,
		password("Plain", "correct horse", ""), tweaked(password("Tweaked", "correct horse", ""), option)))
}

func signIn() mi.Node {
	user, secret := textInput("User", "", "Name or email"), password("Password", "", "Required")
	status := grown(caption("Press Return in the password field to sign in"))
	submit := func() {
		if secret.Text() != "" {
			status.SetText(onOff(user.Text() == "", "Signed in", "Signed in as "+user.Text()))
		}
	}
	enter := button("Sign in", submit)
	enter.SetRole(mi.ButtonRoleDefault)
	enter.SetEnabled(false)
	secret.OnSubmitted(submit)
	secret.OnTextChanged(func(text string) { enter.SetEnabled(text != "") })
	return section("Sign in", form(mi.Fr(1), mi.NewText("User"), user, mi.NewText("Password"), secret), row(mi.SpacingMd, status, enter))
}

func passwordPlayground() mi.Node {
	first, again, status := password("New password", "", ""), password("Confirm password", "", ""), caption("Type a new password")
	update := func(string) {
		n, c := first.Text(), again.Text()
		again.SetError(onOff(c != "" && n != c, "The passwords don't match", ""))
		length := mi.CountGraphemes(n)
		switch {
		case n == "":
			status.SetText("Type a new password")
		case c == "":
			status.SetText(fmt.Sprintf("%d characters; now confirm it", length))
		default:
			status.SetText(fmt.Sprintf("%d characters; they %s", length, onOff(n == c, "match", "don't match")))
		}
	}
	first.OnTextChanged(update)
	again.OnTextChanged(update)
	enabled := switchOf("Enabled", true, func(on bool) { first.SetEnabled(on); again.SetEnabled(on) })
	return section("Try it", form(mi.Fr(1), mi.NewText("New"), first, mi.NewText("Confirm"), again, mi.NewText("Enabled"), enabled), status)
}

// ── Search input ────────────────────────────────────────────────────────────

var searchable = []string{"Apple", "Apricot", "Banana", "Blackberry", "Cherry", "Grape", "Lemon", "Mango", "Orange", "Peach", "Pear", "Plum"}

func searchInput(label, placeholder string) *mi.SearchInput {
	s := mi.NewSearchInput("")
	s.SetA11yLabel(label)
	s.SetPlaceholder(placeholder)
	return s
}

func matching(query string, matches func(s, query string) bool) []string {
	var out []string
	for _, f := range searchable {
		if matches(strings.ToLower(f), strings.ToLower(query)) {
			out = append(out, f)
		}
	}
	return out
}

func searchInputPage(*mi.Window) mi.Node {
	found := mi.NewText(strings.Join(searchable, ", "))
	fruit := searchInput("Fruit", "Search fruit")
	// The platform says when to search: once typing pauses, at once, on Return.
	fruit.OnSearched(func(query string) {
		matches := matching(query, strings.Contains)
		found.SetText(onOff(matches == nil, "No fruit matches", strings.Join(matches, ", ")))
	})
	option := platformTweaks{
		macos: tweak{
			"AppKit: sendsSearchStringImmediately searches on every keystroke, without waiting for a pause.",
			appKit("setSendsSearchStringImmediately:", 1),
		},
		gtk: tweak{
			"GTK: search-delay waits a second after typing stops before it searches, not 150 ms.",
			gtkCall("gtk_search_entry_set_search_delay", 1000),
		},
		kde:     tweak{"Kirigami: delaySearch waits 2 seconds after typing stops before it searches, for slow searches.", qtSet("delaySearch", true)},
		windows: tweak{"WinUI: Header draws a caption above the search box, WinUI's own way to label it.", winUI("Header", "Find in mail")},
	}
	count, plain, tweakedCount := caption("Searches: 0 plain, 0 tweaked"), 0, 0
	show := func() { count.SetText(fmt.Sprintf("Searches: %d plain, %d tweaked", plain, tweakedCount)) }
	one, two := searchInput("Plain", "Plain"), searchInput("Tweaked", "Tweaked")
	one.OnSearched(func(string) { plain++; show() })
	two.OnSearched(func(string) { tweakedCount++; show() })
	return page(section("Find a fruit", fruit, found), suggestFruit(), openQuickly(), searchPlayground(),
		platformOption(option, one, tweaked(two, option), count))
}

func colourOf(fruit string) string {
	switch fruit {
	case "Banana", "Lemon", "Mango":
		return "Yellow"
	case "Orange", "Apricot", "Peach":
		return "Orange"
	case "Blackberry", "Grape", "Plum":
		return "Purple"
	case "Pear":
		return "Green"
	}
	return "Red"
}

// Fruit starting with what's typed, suggested under the field.
func suggestFruit() mi.Node {
	picked := mi.NewText("Nothing picked yet.")
	field := sized(searchInput("Suggested fruit", "Type a, b, p…"), 280, 0)
	var suggested []string
	suggest := func(text string) {
		suggested = nil
		if text != "" {
			suggested = matching(text, strings.HasPrefix)
		}
		var list []mi.Suggestion
		for _, f := range suggested {
			list = append(list, mi.Suggestion{Title: f, Detail: colourOf(f)})
		}
		field.SetSuggestions(list...)
	}
	field.OnSuggestionChosen(func(i int) {
		fruit := suggested[i]
		picked.SetText("Picked " + fruit + ".")
		field.SetText(fruit)
		suggest(fruit)
	})
	field.OnTextChanged(suggest)
	return section("Suggestions", field, picked)
}

// A field that moves through the list beside it while it keeps the keyboard: its
// own keys come before its editing.
func openQuickly() mi.Node {
	opened, field := mi.NewText("Nothing opened yet."), sized(searchInput("Open Quickly", "Open Quickly"), 280, 0)
	field.SetKeys(mi.Shortcut{Key: mi.KeyDown}, mi.Shortcut{Key: mi.KeyUp}, mi.Shortcut{Key: mi.KeyEnter})
	list, rows, marked := column(mi.SpacingXs), map[string]*mi.Text{}, 0
	for _, f := range searchable {
		rows[f] = mi.NewText(f)
		list.Add(rows[f])
	}
	matches := func() []string { return matching(field.Text(), strings.Contains) }
	show := func() {
		found := matches()
		for _, r := range rows {
			r.SetHidden(true)
			r.SetFontWeight(mi.FontWeightRegular)
		}
		for i, f := range found {
			rows[f].SetHidden(false)
			if i == marked {
				rows[f].SetFontWeight(mi.FontWeightBold)
			}
		}
	}
	field.OnTextChanged(func(string) { marked = 0; show() })
	field.OnKeyPressed(func(key mi.Shortcut) {
		found := matches()
		switch key.Key {
		case mi.KeyDown:
			marked = max(0, min(marked+1, len(found)-1))
		case mi.KeyUp:
			marked = max(0, marked-1)
		case mi.KeyEnter:
			if marked < len(found) {
				opened.SetText("Opened " + found[marked] + ".")
			}
		}
		show()
	})
	show()
	return section("Open Quickly", mi.Lay(mi.NewRow(field, list), mi.Layout{Gap: mi.SpacingXl, AlignItems: mi.AlignStart}), opened)
}

func searchPlayground() mi.Node {
	field, status := searchInput("Playground", ""), caption("")
	last, searches := "no search yet", 0
	update := func(string) { status.SetText(fmt.Sprintf("Typed %q; %s", field.Text(), last)) }
	field.OnSearched(func(query string) {
		searches++
		last = fmt.Sprintf("searched for %q (%d searches)", query, searches)
		update("")
	})
	field.OnTextChanged(update)
	update("")
	return section("Try it", form(mi.Fr(1), mi.NewText("Search"), field,
		mi.NewText("Search on Return"), switchOf("Search on Return", false, field.SetSearchOnReturn),
		mi.NewText("Enabled"), switchOf("Enabled", true, field.SetEnabled)), status)
}

// ── Text area ───────────────────────────────────────────────────────────────

func textArea(label, text string, lines int) *mi.TextArea {
	a := mi.NewTextArea(text)
	a.SetA11yLabel(label)
	a.SetLines(float64(lines))
	return a
}

func textAreaPage(*mi.Window) mi.Node {
	sample := "A line long enough to wrap, or not, as the platform sets it: recieve, teh.\nA second line." //nolint:misspell // For its spelling to be checked.
	option := platformTweaks{
		macos: tweak{"AppKit: continuous spell checking underlines words as you type.", appKit("setContinuousSpellCheckingEnabled:", 1)},
		gtk:   tweak{"GTK: monospace sets the text in the fixed-width font.", gtkCall("gtk_text_view_set_monospace", true)},
		kde: tweak{
			"Qt Quick: wrapMode WrapAnywhere breaks lines anywhere, even inside a word, instead of between words.",
			qtSet("wrapMode", 3),
		},
		windows: tweak{"WinUI: Header draws a caption above the text box, WinUI's own way to label it.", winUI("Header", "Message")},
	}
	return page(feedbackForm(), buildLog(), textAreaPlayground(),
		platformOption(option, textArea("Plain", sample, 3), tweaked(textArea("Tweaked", sample, 3), option)))
}

func feedbackForm() mi.Node {
	const limit = 280 // As a short form's.
	subject, message := textInput("Subject", "", "Subject"), textArea("Message", "", 5)
	message.SetPlaceholder("What happened?")
	said := "Return starts a new line; the button sends it"
	status := grown(caption(said))
	send := mi.NewButton("Send")
	send.SetRole(mi.ButtonRoleDefault)
	send.SetEnabled(false)
	update := func() {
		over, wrong := mi.CountGraphemes(message.Text())-limit, ""
		if over > 0 {
			wrong = fmt.Sprintf("%d characters over the %d a message can have", over, limit)
		}
		message.SetError(wrong)
		send.SetEnabled(wrong == "" && strings.TrimSpace(message.Text()) != "")
		status.SetText(onOff(wrong != "", wrong, said))
	}
	send.OnClicked(func() {
		said = onOff(subject.Text() == "", "Sent", "Sent “"+subject.Text()+"”")
		message.SetText("")
		update()
	})
	message.OnTextChanged(func(string) { update() })
	return section("Feedback", subject, message, row(mi.SpacingMd, status, send))
}

// A log that grows while it runs, in the fixed-width font, its end in view unless
// it's scrolled up.
func buildLog() mi.Node {
	log := textArea("Build log", "", 6)
	log.SetReadOnly(true)
	log.SetLineWrap(false)
	log.SetTextStyle(mi.TextStyleMonospace)
	log.SetFollowsEnd(true)
	status := grown(caption("0 lines"))
	status.SetMaxLines(1)
	var clearAll, save, start *mi.Button
	var timer *mi.Timer
	line, saved, savedIn := 0, "", ""
	steps := []string{"Resolving", "Downloading", "Compiling", "Linking", "Testing"}
	update := func() {
		running, text := timer != nil, log.Text()
		status.SetText(strings.TrimSpace(fmt.Sprintf("%d lines %s", strings.Count(text, "\n"), saved)))
		clearAll.SetEnabled(!running)
		save.SetEnabled(!running && text != "")
		start.SetText(onOff(running, "Stop", "Start"))
	}
	stop := func() {
		if timer != nil {
			timer.Stop()
			timer = nil
		}
	}
	tick := func() {
		line++
		text := fmt.Sprintf("%3d  %s unit %d\n", line, steps[(line-1)*len(steps)/60], line)
		if line == 60 {
			text += "     Finished\n"
			stop()
		}
		log.SetText(log.Text() + text)
		update()
	}
	start = button("Start", func() {
		if timer != nil {
			stop()
		} else {
			line, timer = 0, mi.Every(250*time.Millisecond, tick)
		}
		update()
	})
	clearAll = button("Clear", func() { log.SetText(""); update() })
	save = button("Save…", func() {
		text := log.Text()
		mi.SaveFile(mi.SaveDialog{Title: "Save build log", Name: "build.log", StartFolder: savedIn, Filters: []mi.FileFilter{
			{Name: "Log files", Extensions: []string{"log", "txt"}}, {Name: "All files"}, // No extensions: every file.
		}}).Then(func(path string, _ error) {
			if path == "" || log.Destroyed() {
				return
			}
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				saved = "· Not saved: " + err.Error()
			} else {
				saved = "· Saved to " + path
			}
			savedIn = filepath.Dir(path)
			update()
		})
	})
	save.SetEnabled(false)
	log.OnDestroyed(stop) // Leaving the page ends a run with it.
	return section("Build log", log, row(mi.SpacingMd, status, clearAll, save, start))
}

func textAreaPlayground() mi.Node {
	area := textArea("Playground", "Edit me.\nEach line ends in a newline, and a line longer than the area is wide wraps, unless it's told not to.", 3)
	status := caption("")
	update := func(text string) {
		status.SetText(fmt.Sprintf("%d lines, %d words, %d characters",
			strings.Count(text, "\n")+1, len(strings.Fields(text)), mi.CountGraphemes(text)))
	}
	area.OnTextChanged(update)
	update(area.Text())
	lines := number("Lines", 1, 12, 0, 3)
	lines.OnNumberChanged(func(v float64) { area.SetLines(float64(int(v))) })
	return section("Try it", area, form(mi.Fr(1), mi.NewText("Lines"), lines,
		mi.NewText("Wraps"), switchOf("Wraps", true, area.SetLineWrap),
		mi.NewText("Read-only"), switchOf("Read-only", false, area.SetReadOnly),
		mi.NewText("Enabled"), switchOf("Enabled", true, area.SetEnabled)), status)
}

// ── Languages ───────────────────────────────────────────────────────────────

//go:embed locales
var localeFiles embed.FS

// Each language by its own name, as language settings list them.
var languages = []struct{ tag, name string }{
	{"en-US", "English"}, {"de", "Deutsch"}, {"pt-BR", "Português (Brasil)"}, {"ar", "العربية"}, {"ja", "日本語"},
}

// languagesPage has translations, and a language chosen, that are the whole app's:
// they go as the page does.
func languagesPage(*mi.Window) mi.Node {
	var locales []mi.Locale
	for _, l := range languages {
		source, err := localeFiles.ReadFile("locales/" + l.tag + "/l10n.ftl")
		if err != nil {
			panic(err)
		}
		locales = append(locales, mi.Locale{Language: l.tag, Source: string(source)})
	}
	if err := mi.SetLocales("en-US", locales...); err != nil {
		panic(err)
	}
	tr := mi.Translate
	// What's shown is written again as the language changes.
	var writers []func()
	write := func(f func()) { writers = append(writers, f); f() }

	write(func() {
		mi.SetMenuBar(mi.Submenu{Title: tr("menu-help", nil), Items: []mi.MenuEntry{mi.MenuItem{Title: tr("about", nil), Role: mi.MenuRoleAbout}}})
	})
	label, language := mi.NewText(""), selectOf("", nil, 0, func(i int) {
		if i <= 0 {
			mi.SetLanguage("") // The user's.
		} else {
			mi.SetLanguage(languages[i-1].tag)
		}
	})
	write(func() {
		chosen := max(0, language.Selected())
		names := []string{tr("system-language", nil)}
		for _, l := range languages {
			names = append(names, l.name)
		}
		label.SetText(tr("language", nil))
		language.SetLabel(tr("language", nil))
		language.SetOptions(names...)
		language.SetSelected(chosen)
	})

	name, greeting := mi.NewTextInput("Ada"), mi.NewGroup("")
	files, counts := column(mi.SpacingXs), []int{0, 1, 2, 3, 4, 5, 6, 7, 11}
	greeting.Add(column(mi.SpacingSm, name, files))
	name.OnTextChanged(func(text string) { greeting.SetTitle(tr("greeting", mi.Args{"name": text})) })
	write(func() {
		greeting.SetTitle(tr("greeting", mi.Args{"name": name.Text()}))
		name.SetA11yLabel(tr("name", nil))
		name.SetPlaceholder(tr("name", nil))
	})
	lines := func(to *mi.Container, id string, args mi.Args) {
		text := mi.NewText("")
		to.Add(text)
		write(func() { text.SetText(tr(id, args)) })
	}
	for _, n := range counts {
		lines(files, "files", mi.Args{"count": n})
	}
	now, formats := time.Now(), column(mi.SpacingXs)
	lines(formats, "today", mi.Args{"date": now})
	lines(formats, "now", mi.Args{"date": now})
	lines(formats, "size", mi.Args{"bytes": 1234567})
	lines(formats, "done", mi.Args{"fraction": 0.425})
	lines(formats, "price", mi.Args{"amount": 1234.5})

	remember, plan := mi.NewCheckbox(""), radioGroup("", nil, 0)
	// No buttons: the alert's OK is mitsuami's, in the app's language.
	save := button("", func() { mi.ShowAlert(mi.Alert{Title: tr("saved", mi.Args{"count": 3})}) })
	save.SetRole(mi.ButtonRoleDefault)
	write(func() {
		chosen := max(0, plan.Selected())
		remember.SetText(tr("remember", nil))
		plan.SetLabel(tr("plan", nil))
		plan.SetOptions(tr("plan-free", nil), tr("plan-pro", nil))
		plan.SetSelected(chosen)
		save.SetText(tr("save", nil))
	})

	root := page(row(mi.SpacingSm, label, language), greeting, mi.NewGroup("", formats),
		column(mi.SpacingSm, remember, plan, mi.Lay(mi.NewRow(save), mi.Layout{JustifyContent: mi.JustifyEnd})))
	root.SetGap(mi.SpacingMd)
	remove := mi.OnLanguageChanged(func(string) {
		for _, w := range writers {
			w()
		}
	})
	root.OnDestroyed(func() {
		remove()
		mi.SetLanguage("")
		_ = mi.SetLocales("") // None: mitsuami's own strings go back too.
		mi.SetMenuBar()
	})
	return root
}
