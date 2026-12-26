// Rawcounter is a window with a button that counts its clicks, on the C API
// alone: libmitsuami's examples/counter/counter.c, line by line on package
// mimi. examples/counter is the same on package mitsuami.
package main

import (
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

// The platform's loop takes the main thread, as macOS needs.
func init() { runtime.LockOSThread() }

type app struct {
	instance      mimi.Instance
	window, label mimi.Node
	clicks        int
}

func (a *app) build() {
	var c mimi.Arena
	defer c.Free()
	mimi.CreateWindow(a.instance, &mimi.WindowCreateInfo{
		Type:   mimi.TypeWindowCreateInfo,
		Title:  c.String("Counter"),
		Size:   mimi.Extent2Df{Width: 320},
		Sizing: mimi.WindowSizingFitContentHeight,
	}, &a.window)

	// A column, laid out from the start: the layout is chained on.
	medium := mimi.Length{Unit: mimi.LengthUnitSpacing, Value: float32(mimi.SpacingMd)}
	large := mimi.Length{Unit: mimi.LengthUnitSpacing, Value: float32(mimi.SpacingLg)}
	layout := mimi.New(&c, mimi.LayoutInfo{
		Type:    mimi.TypeLayoutInfo,
		Mask:    mimi.LayoutGapBit | mimi.LayoutPaddingBit,
		Gap:     medium,
		Padding: mimi.Edges{Top: large, End: large, Bottom: large, Start: large},
	})
	// Each node is made in its parent, top-down.
	var column, button mimi.Node
	mimi.CreateNode(a.instance, &mimi.NodeCreateInfo{
		Type:   mimi.TypeNodeCreateInfo,
		Next:   unsafe.Pointer(layout),
		Kind:   mimi.NodeKindContainer,
		Parent: a.window,
	}, &column)
	mimi.CreateNode(a.instance, &mimi.NodeCreateInfo{
		Type:   mimi.TypeNodeCreateInfo,
		Kind:   mimi.NodeKindText,
		Parent: column,
		Text:   c.String("Not clicked yet"),
	}, &a.label)
	mimi.CreateNode(a.instance, &mimi.NodeCreateInfo{
		Type:   mimi.TypeNodeCreateInfo,
		Kind:   mimi.NodeKindButton,
		Parent: column,
		Text:   c.String("Click me"),
	}, &button)
}

func (a *app) onEvent(event *mimi.EventDataBaseHeader) {
	switch event.Type {
	case mimi.TypeEventDataInstanceReady:
		a.build()
	case mimi.TypeEventDataClicked:
		a.clicks++
		var c mimi.Arena
		defer c.Free()
		mimi.SetTextProperty(a.label, mimi.TextPropertyText, c.String(fmt.Sprintf("Clicked %d times", a.clicks)))
	}
}

// Why a call failed: the library says so here, while the call returns its
// code.
func onMessage(_ mimi.DebugMessageSeverityFlags, data *mimi.DebugMessengerCallbackData) {
	fmt.Fprintf(os.Stderr, "mitsuami: %s: %s\n", mimi.GoString(data.FunctionName), mimi.GoString(data.Message))
}

func run() mimi.Result {
	a := &app{}
	events := mimi.NewUserData(mimi.EventCallback(a.onEvent))
	defer events.Delete()
	messages := mimi.NewUserData(mimi.DebugMessengerCallback(onMessage))
	defer messages.Delete()

	var c mimi.Arena
	defer c.Free()
	messenger := mimi.New(&c, mimi.DebugMessengerCreateInfo{
		Type:            mimi.TypeDebugMessengerCreateInfo,
		PfnUserCallback: mimi.CallDebugMessengerCallback,
		UserData:        uintptr(messages),
	})
	result := mimi.CreateInstance(&mimi.InstanceCreateInfo{
		Type: mimi.TypeInstanceCreateInfo,
		Next: unsafe.Pointer(messenger),
		ApplicationInfo: mimi.ApplicationInfo{
			Id:         c.String("com.example.Counter"),
			Name:       c.String("Counter"),
			ApiVersion: mimi.CurrentAPIVersion,
		},
		PfnEventCallback: mimi.CallEventCallback,
		UserData:         uintptr(events),
	}, &a.instance)
	if result.Failed() {
		return result
	}
	defer mimi.DestroyInstance(a.instance)
	return mimi.RunInstance(a.instance)
}

func main() {
	if result := run(); result.Failed() {
		fmt.Fprintln(os.Stderr, "mitsuami:", result)
		os.Exit(1)
	}
}
