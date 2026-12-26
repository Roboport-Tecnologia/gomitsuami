package mitsuami_test

import (
	"os"
	"testing"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
	mt "github.com/Roboport-Tecnologia/gomitsuami/mitsuamitest"
)

// Broadway has no GPU surfaces: tests/run-wayland.sh runs this on a compositor.
func TestSurface(t *testing.T) {
	if os.Getenv("GDK_BACKEND") != "wayland" {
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
		handles, ok := surface.Handles.(mi.WaylandSurface)
		if !ok || handles.Display == 0 || handles.Surface == 0 || surface.Platform != mi.SurfacePlatformWayland {
			t.Errorf("%v: %#v", surface.Platform, surface.Handles)
		}
		// Any goroutine may ask: this is the test's.
		if size := surface.Size(); size.Width <= 0 || size.Scale <= 0 {
			t.Errorf("its size is %+v", size)
		}
	})
	surface.Release() // After the app is gone too.
	surface.Release()
}
