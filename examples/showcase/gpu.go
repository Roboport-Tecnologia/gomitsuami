package main

import (
	"fmt"
	"math"
	"sync"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

// The GPU surface page: a cube the app draws with the GPU, on a goroutine of its
// own at the display's pace, while the window's controls run on the app's.
//
// mitsuami names no renderer: GPUSurface.Acquire gives the native surface's
// handles, for any. This one is a fragment shader on OpenGL ES through EGL
// (gpu_linux.go), which a Wayland surface takes. Elsewhere the page says so, and
// still shows the input the surface hears.

// scene is what the shader draws, shared by the app's goroutine and the
// renderer's.
type scene struct {
	mu         sync.Mutex
	yaw, pitch float64 // The cube's, in radians.
	spin, lift float64 // How fast it turns, in radians a second.
	speed      float64
	glow       float64
	frames     int
	err        error
}

// onScene hears each page's scene: what the test counts frames of.
var onScene = func(*scene) {}

// step moves the scene on, and gives its angles and glow.
func (s *scene) step(dt float64) (yaw, pitch, glow float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.yaw += s.spin * s.speed * dt
	s.pitch += s.lift * s.speed * dt
	s.glow *= math.Exp(-3 * dt)
	// It slows to a lazy turn, however it was pushed.
	ease := 1 - math.Exp(-0.5*dt)
	s.spin += (0.5 - s.spin) * ease
	s.lift -= s.lift * ease
	s.frames++
	return s.yaw, s.pitch, s.glow
}

func (s *scene) with(f func(*scene)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(s)
}

// crossCursor is one the page draws.
func crossCursor() (mi.Pixels, mi.Point) {
	const side = 17
	pix := make([]byte, side*side*4)
	for i := range side {
		for _, at := range []int{i*side + side/2, side/2*side + i} {
			copy(pix[at*4:], []byte{255, 200, 60, 255})
		}
	}
	return mi.Pixels{Width: side, Height: side, Pix: pix}, mi.Point{X: side / 2, Y: side / 2}
}

func gpuSurfacePage(window *mi.Window) mi.Node {
	s := &scene{spin: 0.5, speed: 1}
	onScene(s)
	status, heard := grown(caption("Waiting for the surface")), caption("Drag the cube to spin it")
	view := mi.Lay(mi.NewGPUSurface(), mi.Layout{Grow: 1, MinHeight: mi.Points(240)})
	view.SetLabel("A cube in space")
	view.SetTakesInput(true)

	var stop func() // Ends the renderer, and waits for it.
	view.OnReady(func(mi.SurfaceSize) {
		native, err := view.Acquire()
		if err != nil {
			status.SetText(err.Error())
			return
		}
		quit, done := make(chan struct{}), make(chan struct{})
		stop = func() { close(quit); <-done }
		go func() {
			defer close(done)
			defer native.Release() // Once nothing draws on it.
			if err := render(native, s, quit); err != nil {
				s.with(func(s *scene) { s.err = err })
				_ = mi.Post(func() {
					if !status.Destroyed() {
						status.SetText(err.Error())
					}
				})
			}
		}()
	})
	view.OnResized(func(size mi.SurfaceSize) {
		status.SetText(fmt.Sprintf("%d × %d pixels, at %.2g×", size.Width, size.Height, size.Scale))
	})
	view.OnDestroyed(func() {
		if stop != nil {
			stop()
		}
	})

	var last *mi.Point // Where the pointer was, while it drags.
	view.OnButton(func(b mi.MouseButton, _ int, pressed bool, at mi.Point, _ mi.KeyModifierFlags) {
		if last = nil; pressed && b == mi.MouseButtonPrimary {
			last = &at
		}
	})
	view.OnPointerMoved(func(at mi.Point, _ mi.KeyModifierFlags) {
		if last == nil {
			return
		}
		dx, dy := at.X-last.X, at.Y-last.Y
		s.with(func(s *scene) {
			s.yaw += dx / 100
			s.pitch += dy / 100
			s.spin, s.lift, s.glow = dx/2, dy/2, 1
		})
		last = &at
	})
	view.OnPointerLeft(func() { last = nil })
	view.OnScroll(func(unit mi.ScrollUnit, delta mi.Point, _ mi.KeyModifierFlags) {
		heard.SetText(fmt.Sprintf("Scrolled %.0f, %.0f (%v)", delta.X, delta.Y, unit))
	})
	view.OnKey(func(code mi.KeyCode, _ int, pressed, repeat bool, _ mi.KeyModifierFlags, _ string, _ int) {
		if pressed && !repeat {
			heard.SetText(fmt.Sprintf("Pressed %v", code))
		}
	})

	speed := slider("Speed", 0, 4, 0, 1)
	speed.SetWidth(mi.Points(160))
	speed.OnNumberChanged(func(v float64) { s.with(func(s *scene) { s.speed = v }) })
	cursor := selectOf("Cursor", []string{"Arrow", "Cross", "Hidden"}, 0, func(i int) {
		switch i {
		case 0:
			view.SetCursor(mi.CursorDefault)
		case 1:
			view.SetCursorImage(crossCursor())
		default:
			view.SetCursor(mi.CursorHidden)
		}
	})
	full := checkbox("Full screen", window.FullScreen())
	full.OnToggled(window.SetFullScreen)
	root := grown(mi.NewColumn(view, mi.Lay(row(mi.SpacingMd, status, heard, mi.NewText("Speed"), speed, cursor, full),
		mi.Layout{Padding: mi.SpacingMd})))
	root.OnDestroyed(window.OnFullScreenChanged(full.SetChecked))
	return root
}
