package main

import (
	mi "github.com/Roboport-Tecnologia/gomitsuami"
	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

// Each page's platform option: a setting that only this platform has, straight
// on the native object (mi.NodeBase.SetNativeTweak). GTK's and AppKit's own
// functions are called through cgo, in native_linux.go and native_darwin.go; Qt's
// and WinUI's properties are set by mitsuami's extensions for them.

// tweak is one: what it does, for the caption, and how. A nil run is none here.
type tweak struct {
	about string
	run   func(object uintptr)
}

type platformTweaks struct{ macos, gtk, kde, windows tweak }

func (p platformTweaks) here() tweak {
	if mi.RunningToolkit() == mi.ToolkitWin32 { // Its objects are window handles, not WinUI's elements.
		return tweak{"Win32: none here; Windows' options are WinUI's.", nil}
	}
	return perToolkit(p.macos, p.gtk, p.kde, p.windows)
}

// optionRefused hears of a property that wasn't set: a page is as good without
// it, but the tests fail. Qt refuses no name: one an object hasn't becomes a
// property it gets.
var optionRefused = func(what string, result mimi.Result) {}

func try(result mimi.Result, what string) {
	if result.Failed() {
		optionRefused(what, result)
	}
}

func tweaked[N mi.Node](node N, p platformTweaks) N {
	if t := p.here(); t.run != nil {
		node.Base().SetNativeTweak(mi.RunningToolkit(), t.run)
	}
	return node
}

// platformOption is a page's last section: nodes with and without the tweak, and
// what it does.
func platformOption(p platformTweaks, nodes ...mi.Node) mi.Node {
	return section("A platform option", append(nodes, caption(p.here().about))...)
}

// qtSet sets a property of a QML object: a bool, an int, a float64 or a string.
func qtSet(name string, value any) func(object uintptr) {
	return func(object uintptr) { setQt(object, name, value) }
}

func setQt(object uintptr, name string, value any) {
	var c mimi.Arena
	defer c.Free()
	n := c.String(name)
	switch v := value.(type) {
	case bool:
		try(mimi.SetQtBoolPropertyROP(object, n, mimi.FromBool(v)), name)
	case int:
		try(mimi.SetQtIntPropertyROP(object, n, int32(v)), name)
	case float64:
		try(mimi.SetQtRealPropertyROP(object, n, v), name)
	case string:
		try(mimi.SetQtStringPropertyROP(object, n, c.String(v)), name)
	}
}

// qtObject is the object a property of a QML object holds, or 0.
func qtObject(object uintptr, name string) (held uintptr) {
	var c mimi.Arena
	defer c.Free()
	try(mimi.GetQtObjectPropertyROP(object, c.String(name), &held), name)
	return held
}

// winUI sets properties of a WinUI element, as its markup writes them: names and
// values in turn.
func winUI(properties ...string) func(element uintptr) {
	return func(element uintptr) {
		var c mimi.Arena
		defer c.Free()
		for i := 0; i+1 < len(properties); i += 2 {
			try(mimi.SetWinUiPropertyROP(element, c.String(properties[i]), c.String(properties[i+1])), properties[i])
		}
	}
}

// gtkCall calls a function of GTK's on the widget, with integers, bools or
// strings after it.
func gtkCall(function string, args ...any) func(widget uintptr) {
	return func(widget uintptr) { callC(gtkLibrary, function, append([]any{widget}, args...)...) }
}

// appKit sends an AppKit object a setter with an integer or a BOOL.
func appKit(selector string, value int) func(view uintptr) {
	return func(view uintptr) { send(view, selector, value) }
}

// wheelStep has a wheel notch scroll one line, on the desktop style's
// WheelHandler: the one object in the scroll view with this property.
func wheelStep(view uintptr) {
	var c mimi.Arena
	defer c.Free()
	var handler uintptr
	try(mimi.FindQtObjectROP(view, c.String("scrollFlickableTarget"), c.String("true"), &handler), "scrollFlickableTarget")
	if handler != 0 {
		setQt(handler, "verticalStepSize", 20.0)
	}
}

// contentColour gives a WinUI TabView's chosen tab, and the strip behind it, the
// window's solid background, once: a tweak runs again as its node changes.
func contentColour() func(tabs uintptr) {
	merged := false
	return func(tabs uintptr) {
		if merged {
			return
		}
		merged = true
		const brushes = `<StaticResource x:Key="TabViewItemHeaderBackgroundSelected" ResourceKey="SolidBackgroundFillColorBaseBrush"/>
			<StaticResource x:Key="TabViewBackground" ResourceKey="SolidBackgroundFillColorBaseBrush"/>`
		var c mimi.Arena
		defer c.Free()
		try(mimi.MergeWinUiResourcesROP(tabs, c.String(`<ResourceDictionary xmlns="http://schemas.microsoft.com/winfx/2006/xaml/presentation"
			xmlns:x="http://schemas.microsoft.com/winfx/2006/xaml"><ResourceDictionary.ThemeDictionaries>
			<ResourceDictionary x:Key="Default">`+brushes+`</ResourceDictionary>
			<ResourceDictionary x:Key="Light">`+brushes+`</ResourceDictionary>
			</ResourceDictionary.ThemeDictionaries></ResourceDictionary>`)), "the tabs' colours")
	}
}
