package mitsuami

import (
	"fmt"
	"time"

	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

// Extension is one the library has.
type Extension struct {
	Name    string
	Version int
}

// Extensions is the extensions the library has: its own, and the plug-ins it
// found or [LoadExtension] loaded. Enable one by name in [App.Extensions]. Any
// goroutine may ask, before [Run] too.
func Extensions() ([]Extension, error) {
	if err := mimi.Load(); err != nil {
		return nil, err
	}
	var count uint32
	if err := callError(mimi.EnumerateInstanceExtensionProperties(0, &count, nil), "mimiEnumerateInstanceExtensionProperties"); err != nil {
		return nil, err
	}
	list := make([]mimi.ExtensionProperties, count)
	for i := range list {
		list[i].Type = mimi.TypeExtensionProperties
	}
	if err := callError(mimi.EnumerateInstanceExtensionProperties(count, &count, pointer(list)), "mimiEnumerateInstanceExtensionProperties"); err != nil {
		return nil, err
	}
	out := make([]Extension, count)
	for i := range out {
		out[i] = Extension{textOf(list[i].ExtensionName[:]), int(list[i].ExtensionVersion)}
	}
	return out, nil
}

// available is those of names the library has.
func available(names []string) []string {
	extensions, _ := Extensions() // Without the library, none: Run says why.
	var out []string
	for _, e := range extensions {
		for _, name := range names {
			if e.Name == name {
				out = append(out, name)
			}
		}
	}
	return out
}

// LoadExtension loads the plug-in at an absolute path, for an app that ships one
// where the library doesn't look, before [Run] enables it by name. Its code runs:
// it's the app's to vouch for.
func LoadExtension(path string) error {
	if err := checkNUL("LoadExtension", path); err != nil {
		return err
	}
	if err := mimi.Load(); err != nil {
		return err
	}
	var c mimi.Arena
	defer c.Free()
	return callError(mimi.LoadExtensionLibrary(c.String(path)), "mimiLoadExtensionLibrary")
}

// RunningToolkit is the toolkit the app runs on. Before [Run] it's the one that
// would be chosen with every toolkit allowed. Any goroutine may ask.
func RunningToolkit() Toolkit {
	_ = mimi.Load() // Without the library it's none.
	return Toolkit(mimi.GetToolkit())
}

// Uptime is how long the app's clock has run: the one its timers follow, which in
// a test is the test's.
func Uptime() time.Duration {
	var microseconds uint64
	check(mimi.GetInstanceTime(verify(), &microseconds), "mimiGetInstanceTime")
	return time.Duration(microseconds) * time.Microsecond
}

// ShowFatalError tells the user the app can't go on, in the platform's own way:
// for an error before or outside [Run]. Call it on the main goroutine.
func ShowFatalError(title, message string) error {
	if err := mimi.Load(); err != nil {
		return err
	}
	var c mimi.Arena
	defer c.Free()
	return callError(mimi.ShowFatalError(c.String(title), c.String(message)), "mimiShowFatalError")
}

// CountGraphemes is how many characters as people see them a text holds, which
// [NodeBase.SelectText] counts by: a flag or a letter with its accent is one.
func CountGraphemes(text string) int {
	_ = mimi.Load()
	var c mimi.Arena
	defer c.Free()
	var count uint32
	result := mimi.CountGraphemes(mimi.Array(&c, []byte(text)), uint32(len(text)), &count)
	if err := callError(result, "mimiCountGraphemes"); err != nil {
		panic(err)
	}
	return int(count)
}

// ── Metrics ─────────────────────────────────────────────────────────────────

// PlatformMetrics is the platform's measures and the user's settings, now.
// Lengths are in points.
type PlatformMetrics struct {
	ScaleFactor float64

	// Each text style's font size.
	BodySize, LargeTitleSize, TitleSize, HeadlineSize, CalloutSize, CaptionSize, MonospaceSize float64

	DarkMode, HighContrast, ReducedMotion bool

	// What SpacingXs to SpacingXl and SpacingIndent are here.
	SpacingXs, SpacingSm, SpacingMd, SpacingLg, SpacingXl, SpacingIndent float64

	// Where a tab view, a group without and with a title, and a text area put
	// their content.
	TabInsets, GroupInsets, TitledGroupInsets, TextAreaInsets Insets

	SplitDivider float64 // A split's divider's thickness.
}

// GetPlatformMetrics reads the platform's metrics.
func GetPlatformMetrics() PlatformMetrics {
	m := mimi.PlatformMetrics{Type: mimi.TypePlatformMetrics}
	check(mimi.GetPlatformMetrics(verify(), &m), "mimiGetPlatformMetrics")
	return PlatformMetrics{
		float64(m.ScaleFactor),
		float64(m.BodySize), float64(m.LargeTitleSize), float64(m.TitleSize), float64(m.HeadlineSize),
		float64(m.CalloutSize), float64(m.CaptionSize), float64(m.MonospaceSize),
		m.DarkMode.Bool(), m.HighContrast.Bool(), m.ReducedMotion.Bool(),
		float64(m.SpacingXs), float64(m.SpacingSm), float64(m.SpacingMd), float64(m.SpacingLg),
		float64(m.SpacingXl), float64(m.SpacingIndent),
		insetsFrom(m.TabInsets), insetsFrom(m.GroupInsets), insetsFrom(m.TitledGroupInsets), insetsFrom(m.TextAreaInsets),
		float64(m.SplitDivider),
	}
}

// WorkArea is the size of the screen a window is on, or with nil the main one,
// less the platform's bars and docks.
func WorkArea(window *Window) Size {
	var size mimi.Extent2Df
	check(mimi.GetWorkArea(verify(), windowHandle(window), &size), "mimiGetWorkArea")
	return sizeFrom(size)
}

// ── Languages ───────────────────────────────────────────────────────────────

// Locale is the app's translation to a language: its BCP 47 tag and its messages,
// in Fluent (an .ftl file's text).
type Locale struct{ Language, Source string }

// SetLocales gives the app its translations. It shows the first of the user's
// languages it has, else fallback, or with "" the first given. An error says a
// source doesn't parse, or a tag isn't one.
func SetLocales(fallback string, locales ...Locale) error {
	instance := verify()
	var c mimi.Arena
	defer c.Free()
	list := make([]mimi.Locale, len(locales))
	for i, l := range locales {
		list[i] = mimi.Locale{Language: c.String(l.Language), Source: c.String(l.Source)}
	}
	return callError(mimi.SetLocales(instance, uint32(len(list)), mimi.Array(&c, list), optional(&c, fallback)), "mimiSetLocales")
}

// Language is the app's language, a BCP 47 tag.
func Language() string {
	instance := verify()
	return twoCallString("mimiGetLanguage", func(capacity uint32, count *uint32, b *byte) mimi.Result {
		return mimi.GetLanguage(instance, capacity, count, b)
	})
}

// SetLanguage shows the app in a language, if it has it, over the user's; ""
// goes back to theirs.
func SetLanguage(language string) {
	instance := verify()
	var c mimi.Arena
	defer c.Free()
	check(mimi.SetLanguage(instance, optional(&c, language)), "mimiSetLanguage")
}

// Args is a message's arguments: strings, numbers of any type, a [time.Time], or
// nil for no value.
type Args map[string]any

// Translate gives a message in the app's language. args may be nil. A message no
// locale has is its id.
func Translate(id string, args Args) string {
	instance := verify()
	var c mimi.Arena
	defer c.Free()
	list := make([]mimi.TranslationArg, 0, len(args))
	for name, value := range args {
		list = append(list, translationArg(&c, name, value))
	}
	idC, argsC := c.String(id), mimi.Array(&c, list)
	return twoCallString("mimiTranslate", func(capacity uint32, count *uint32, b *byte) mimi.Result {
		return mimi.Translate(instance, idC, uint32(len(list)), argsC, capacity, count, b)
	})
}

func translationArg(c *mimi.Arena, name string, value any) mimi.TranslationArg {
	arg := mimi.TranslationArg{Name: c.String(name), ArgType: mimi.TranslationArgTypeNumber}
	switch v := value.(type) {
	case nil:
		arg.ArgType = mimi.TranslationArgTypeNone
	case string:
		arg.ArgType, arg.String = mimi.TranslationArgTypeString, c.String(v)
	case time.Time:
		arg.ArgType, arg.Number = mimi.TranslationArgTypeDate, seconds(v)
	case int:
		arg.Number = float64(v)
	case int8:
		arg.Number = float64(v)
	case int16:
		arg.Number = float64(v)
	case int32:
		arg.Number = float64(v)
	case int64:
		arg.Number = float64(v)
	case uint:
		arg.Number = float64(v)
	case uint8:
		arg.Number = float64(v)
	case uint16:
		arg.Number = float64(v)
	case uint32:
		arg.Number = float64(v)
	case uint64:
		arg.Number = float64(v)
	case float32:
		arg.Number = float64(v)
	case float64:
		arg.Number = v
	case fmt.Stringer:
		arg.ArgType, arg.String = mimi.TranslationArgTypeString, c.String(v.String())
	default:
		panic(fmt.Sprintf("mitsuami: the message's argument %s is a %T", name, value))
	}
	return arg
}

func seconds(t time.Time) float64 { return float64(t.Unix()) + float64(t.Nanosecond())/1e9 }

// NumberFormat is how [FormatNumber] writes a number: Fluent's NUMBER() options.
// What's nil is the style's own.
type NumberFormat struct {
	Style           NumberStyle
	Currency        string // An ISO 4217 code (EUR), which makes the style a currency's.
	CurrencyDisplay CurrencyDisplay

	UseGrouping              *bool
	MinimumIntegerDigits     *int
	MinimumFractionDigits    *int
	MaximumFractionDigits    *int
	MinimumSignificantDigits *int
	MaximumSignificantDigits *int
}

// FormatNumber writes a number as the user's region does, as [Translate] writes
// those in a message.
func FormatNumber(value float64, format NumberFormat) string {
	instance := verify()
	var c mimi.Arena
	defer c.Free()
	if format.Currency != "" {
		format.Style = NumberStyleCurrency
	}
	info := mimi.NumberFormat{
		Type: mimi.TypeNumberFormat, Mask: mimi.NumberFormatStyleBit, Style: mimi.NumberStyle(format.Style),
		Currency: optional(&c, format.Currency), CurrencyDisplay: mimi.CurrencyDisplay(format.CurrencyDisplay),
	}
	if format.UseGrouping != nil {
		info.UseGrouping = mimi.FromBool(*format.UseGrouping)
		info.Mask |= mimi.NumberFormatUseGroupingBit
	}
	for _, digits := range []struct {
		given *int
		to    *uint32
		bit   mimi.NumberFormatFlags
	}{
		{format.MinimumIntegerDigits, &info.MinimumIntegerDigits, mimi.NumberFormatMinimumIntegerDigitsBit},
		{format.MinimumFractionDigits, &info.MinimumFractionDigits, mimi.NumberFormatMinimumFractionDigitsBit},
		{format.MaximumFractionDigits, &info.MaximumFractionDigits, mimi.NumberFormatMaximumFractionDigitsBit},
		{format.MinimumSignificantDigits, &info.MinimumSignificantDigits, mimi.NumberFormatMinimumSignificantDigitsBit},
		{format.MaximumSignificantDigits, &info.MaximumSignificantDigits, mimi.NumberFormatMaximumSignificantDigitsBit},
	} {
		if digits.given != nil {
			*digits.to = uint32(*digits.given)
			info.Mask |= digits.bit
		}
	}
	return twoCallString("mimiFormatNumber", func(capacity uint32, count *uint32, b *byte) mimi.Result {
		return mimi.FormatNumber(instance, value, &info, capacity, count, b)
	})
}

// FormatTime writes a moment as the user's region does, in the user's time zone.
// With neither style it's the date, short.
func FormatTime(t time.Time, date, clock DateTimeStyle) string {
	instance := verify()
	info := mimi.DateTimeFormat{
		Type:      mimi.TypeDateTimeFormat,
		DateStyle: mimi.DateTimeStyle(date), TimeStyle: mimi.DateTimeStyle(clock),
	}
	return twoCallString("mimiFormatDateTime", func(capacity uint32, count *uint32, b *byte) mimi.Result {
		return mimi.FormatDateTime(instance, seconds(t), &info, capacity, count, b)
	})
}
