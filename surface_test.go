package mitsuami_test

import (
	"os"
	"runtime"
	"testing"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
	mt "github.com/Roboport-Tecnologia/gomitsuami/mitsuamitest"
)

// On Linux it needs a compositor, as Broadway has no GPU surfaces:
// tests/run-wayland.sh runs it on one.
func TestSurface(t *testing.T) {
	if runtime.GOOS == "linux" && os.Getenv("GDK_BACKEND") != "wayland" {
		t.Skip("it needs a compositor: tests/run-wayland.sh")
	}
	var surface *mi.NativeSurface
	mt.Run(t, mt.Options{App: mi.App{Extensions: mi.SurfaceExtensions()}}, func() {
		s := mi.NewGPUSurface()
		s.SetGrow(1)
		s.OnReady(func(size mi.SurfaceSize) {
			var err error
			if surface, err = s.Acquire(); err != nil {
				t.Error(err)
			}
		})
		mi.NewWindowWith(mi.WindowOptions{Title: "Test", Size: mi.Size{Width: 200, Height: 100}}, s)
	}, func(ui *mt.UI) {
		ui.Until("the surface", func() bool { return surface != nil })
		// Its platform's own handles, none of them null.
		want, ok := mi.SurfacePlatformUnknown, false
		switch h := surface.Handles.(type) {
		case mi.WaylandSurface:
			want, ok = mi.SurfacePlatformWayland, h.Display != 0 && h.Surface != 0
		case mi.AppKitSurface:
			want, ok = mi.SurfacePlatformAppkit, h.View != 0
		case mi.Win32Surface:
			want, ok = mi.SurfacePlatformWin32, h.Hwnd != 0 && h.Hinstance != 0
		}
		if !ok || surface.Platform != want {
			t.Errorf("%v: %#v", surface.Platform, surface.Handles)
		}
		// WinUI lays it out after it's ready.
		ui.Until("its size", func() bool { return surface.Size().Width > 0 })
		// Any goroutine may ask: this is the test's.
		if size := surface.Size(); size.Width <= 0 || size.Scale <= 0 {
			t.Errorf("its size is %+v", size)
		}
	})
	surface.Release() // After the app is gone too.
	surface.Release()
}
