package mimi

import (
	"os"
	"runtime"
	"testing"
	"unsafe"
)

func init() { runtime.LockOSThread() }

// TestMain runs the one test that needs the platform's loop on the main
// thread, and the others on a goroutine of their own.
func TestMain(m *testing.M) {
	if err := Load(); err != nil {
		println(err.Error())
		os.Exit(1)
	}
	done := make(chan int)
	go func() { done <- m.Run() }()
	for {
		select {
		case f := <-mainThread:
			f()
		case code := <-done:
			os.Exit(code)
		}
	}
}

var mainThread = make(chan func())

func onMain(f func()) {
	done := make(chan struct{})
	mainThread <- func() { defer close(done); f() }
	<-done
}

func TestVersion(t *testing.T) {
	if v := GetApiVersion(); v < CurrentAPIVersion {
		t.Errorf("the library's API is %v, the bindings' %v", v, CurrentAPIVersion)
	}
	if s := ErrorHandleInvalid.String(); s != "MIMI_ERROR_HANDLE_INVALID" {
		t.Errorf("ErrorHandleInvalid is %q", s)
	}
	if r := SetTextAreaValueROP(0, nil); r != ErrorFunctionUnsupported {
		t.Errorf("an extension's function with no instance gives %v", r)
	}
}

func TestArena(t *testing.T) {
	var a Arena
	defer a.Free()
	for size := range 9000 {
		p := a.alloc(uintptr(size))
		if uintptr(p)%16 != 0 {
			t.Fatalf("%d bytes at %p", size, p)
		}
		for _, b := range unsafe.Slice((*byte)(p), size) {
			if b != 0 {
				t.Fatalf("%d bytes weren't zeroed", size)
			}
		}
		clear(unsafe.Slice((*byte)(p), size))
		if size > 0 {
			*(*byte)(unsafe.Add(p, size-1)) = 1
		}
	}
	if s := GoString(a.String("a\x00b")); s != "a" {
		t.Errorf("a string with a NUL is %q", s)
	}
	list := []string{"one", "", "três"}
	got := GoStrings(a.Strings(list), 3)
	for i := range list {
		if got[i] != list[i] {
			t.Errorf("%q came back as %q", list, got)
		}
	}
}

func count(t *testing.T, call func(capacity uint32, count *uint32) Result) uint32 {
	t.Helper()
	var n uint32
	if r := call(0, &n); r != Success {
		t.Fatal(r)
	}
	return n
}

// TestInstance goes through each kind of memory and callback: a window with
// a drawn widget, a posted callback, a query, and a chained struct.
func TestInstance(t *testing.T) {
	onMain(func() {
		var (
			c        Arena
			instance Instance
			window   Node
			drawn    Node
			drew     Extent2Df
			posted   bool
			ended    int
		)
		defer c.Free()
		expect := func(r Result) {
			t.Helper()
			if r != Success {
				t.Error(r)
			}
		}
		draw := NewUserData(DrawCallback(func(node Node, canvas Canvas, size Extent2Df) {
			if node != drawn {
				t.Errorf("drew %v, not %v", node, drawn)
			}
			drew = size // Exiting isn't for a draw callback: the timer does.
			expect(CanvasDrawRect(canvas, &Rect2Df{Extent: size}, 0, Color{Semantic: SemanticColorAccent}, 0))
		}))
		defer draw.Delete()
		var post UserData
		post = NewUserData(PostedCallback(func() {
			posted = true
			post.Delete()
		}))
		ticks := 0
		timer := NewUserData(NodeListener(func(*EventDataBaseHeader) {
			if ticks++; ticks == 500 {
				t.Error("nothing was drawn in 10 seconds")
			}
			if ticks >= 500 || drew.Width > 0 && posted {
				expect(RequestExit(instance))
			}
		}))
		defer timer.Delete()

		build := func() {
			expect(CreateWindow(instance, &WindowCreateInfo{
				Type: TypeWindowCreateInfo, Title: c.String("Raw"), Size: Extent2Df{200, 100},
			}, &window))
			expect(CreateDrawn(instance, &DrawnCreateInfo{
				Type: TypeDrawnCreateInfo, Parent: window, Size: Extent2Df{64, 32},
				PfnDraw: CallDrawCallback, UserData: uintptr(draw),
			}, &drawn))
			var tick Timer
			expect(CreateTimer(instance, &TimerCreateInfo{
				Type: TypeTimerCreateInfo, Flags: TimerCreateRepeatBit, IntervalMilliseconds: 20,
			}, &tick))
			expect(SetTimerListener(tick, CallNodeListener, uintptr(timer)))
			expect(PostCallback(instance, CallPostedCallback, uintptr(post)))
			expect(SetTextProperty(window, TextPropertyTitle, c.String("Renamed")))
			n := count(t, func(capacity uint32, count *uint32) Result {
				return GetTextProperty(window, TextPropertyTitle, capacity, count, nil)
			})
			buffer := make([]byte, n)
			expect(GetTextProperty(window, TextPropertyTitle, n, &n, &buffer[0]))
			if s := GoString(&buffer[0]); s != "Renamed" {
				t.Errorf("the title is %q", s)
			}
			windows := make([]Node, 4)
			expect(EnumerateWindowsROP(instance, 4, &n, &windows[0]))
			if n != 1 || windows[0] != window {
				t.Errorf("%d windows: %v", n, windows)
			}
		}
		events := NewUserData(EventCallback(func(event *EventDataBaseHeader) {
			switch event.Type {
			case TypeEventDataInstanceReady:
				build()
			case TypeEventDataNodeDestroyed:
				ended++
			}
		}))
		defer events.Delete()
		r := CreateInstance(&InstanceCreateInfo{
			Type: TypeInstanceCreateInfo,
			ApplicationInfo: ApplicationInfo{
				Id: c.String("com.example.Raw"), Name: c.String("Raw"), ApiVersion: CurrentAPIVersion,
			},
			EnabledExtensionCount: 1, EnabledExtensionNames: c.Strings([]string{ROPTestingExtensionName}),
			PfnEventCallback: CallEventCallback, UserData: uintptr(events),
		}, &instance)
		if r != Success {
			t.Error(r)
			return
		}
		expect(RunInstance(instance))
		expect(DestroyInstance(instance))
		if drew.Width < 64 || !posted || ended != 2 {
			t.Errorf("drew at %v, posted %v, %d nodes destroyed", drew, posted, ended)
		}
		if r := EnumerateWindowsROP(instance, 0, nil, nil); r != ErrorFunctionUnsupported {
			t.Errorf("an ended instance's extension gives %v", r)
		}
	})
}

// An output may be a field of a struct that has Go pointers beside it.
func TestOutputBesidePointers(t *testing.T) {
	out := &struct {
		name  *string
		count uint32
	}{name: new("beside")}
	var c Arena
	defer c.Free()
	if r := CountGraphemes(c.String("abc"), 3, &out.count); r != Success || out.count != 3 {
		t.Errorf("%v: %d", r, out.count)
	}
}
