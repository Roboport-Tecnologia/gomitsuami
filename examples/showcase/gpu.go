package main

import (
	"fmt"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

// The GPU surface page, from mitsuami's examples/gpu-surface: a surface presented to
// from a goroutine of its own at the display's pace, while the window's controls run
// on the app's.
//
//   - mitsuami names no renderer: GPUSurface.Acquire gives the native surface's
//     handles, for any. This one is wgpu (gpu_render.go), on every platform, as Rust's
//     is. It's why the showcase is a module of its own: the library depends on nothing.
//   - The scene (scene.wgsl, Rust's as it is) is traced per pixel: a cube with glowing
//     panels before stars, a nebula, a sun and a ringed planet.
//   - The pointer leaves a trail of ink. Dragging the cube spins it the way it was
//     pushed, and it keeps spinning.
//   - A click elsewhere captures the pointer and the keyboard, as a game does: the mouse
//     looks around, WASD flies (Space and Q, E up and down). Control+Option
//     (Control+Alt) lets go.

// onWorld hears each page's world: what the test counts frames of.
var onWorld = func(*world) {}

// crossCursor is one the page draws: black on white, pointing with its middle.
func crossCursor() (mi.Pixels, mi.Point) {
	const side = 17
	pix := make([]byte, side*side*4)
	for i := range side {
		for _, at := range [][2]int{{i, side / 2}, {side / 2, i}} {
			for _, d := range [][3]int{{-1, 0, 255}, {1, 0, 255}, {0, -1, 255}, {0, 1, 255}, {0, 0, 0}} {
				x, y, shade := at[0]+d[0], at[1]+d[1], byte(d[2])
				if x < 0 || x >= side || y < 0 || y >= side {
					continue
				}
				// The black line wins over its neighbours' white edge.
				if p := pix[(y*side+x)*4:]; p[3] == 0 || shade == 0 {
					copy(p, []byte{shade, shade, shade, 255})
				}
			}
		}
	}
	return mi.Pixels{Width: side, Height: side, Pix: pix}, mi.Point{X: side/2 + 0.5, Y: side/2 + 0.5}
}

func gpuSurfacePage(window *mi.Window) mi.Node {
	w := newWorld()
	onWorld(w)
	const drag, fly = "Drag the cube to spin it; click space to fly", "WASD flies, the mouse looks; Control+Option lets go"
	status, hint := mi.NewText("Waiting for the surface"), grown(mi.NewText(drag))
	view := mi.Lay(mi.NewGPUSurface(), mi.Layout{Grow: 1, MinHeight: mi.Points(240)})
	view.SetLabel("A cube in space")
	view.SetTakesInput(true)
	capture := func(on bool) {
		w.with(func() { w.capture(on) })
		view.SetPointerLock(on)
		view.SetKeyboardGrab(on)
		hint.SetText(onOff(on, fly, drag))
	}

	quit := make(chan struct{})
	view.OnReady(func(mi.SurfaceSize) {
		native, err := view.Acquire()
		if err != nil {
			status.SetText(err.Error())
			return
		}
		// Here, on the app's goroutine: on macOS it reads the view.
		target, err := newTarget(native)
		if err != nil {
			native.Release()
			status.SetText(err.Error())
			return
		}
		go func() {
			// The native surface stays until it's released, after its page is gone
			// too: nothing waits for the frame being drawn then.
			defer native.Release()
			if err := target.render(native, w, quit); err != nil {
				w.with(func() { w.err = err })
				_ = mi.Post(func() {
					if !status.Destroyed() {
						status.SetText(err.Error())
					}
				})
			}
		}()
	})
	view.OnDestroyed(func() { close(quit) })
	view.OnResized(func(size mi.SurfaceSize) {
		w.with(func() { w.view = [2]float64{float64(size.Width) / size.Scale, float64(size.Height) / size.Scale} })
		status.SetText(fmt.Sprintf("%d × %d pixels at %gx", size.Width, size.Height, size.Scale))
	})

	view.OnPointerMoved(func(at mi.Point, _ mi.KeyModifierFlags) { w.with(func() { w.pointerMoved(at) }) })
	view.OnPointerLeft(func() { w.with(func() { w.pointer, w.hover = nil, false }) })
	view.OnMotion(func(d mi.Point) {
		w.with(func() {
			if w.captured && !w.raw {
				w.look(d)
			}
		})
	})
	view.OnRawMotion(func(d mi.Point) { // Before the system's acceleration, where there is any.
		w.with(func() {
			if w.raw = true; w.captured {
				w.look(d)
			}
		})
	})
	view.OnButton(func(b mi.MouseButton, _ int, pressed bool, at mi.Point, _ mi.KeyModifierFlags) {
		missed := false
		w.with(func() {
			if !pressed {
				w.grab = nil
			} else if !w.captured && b == mi.MouseButtonPrimary {
				missed = !w.press(at)
			}
		})
		if missed {
			capture(true)
		}
	})
	held := map[mi.KeyCode]bool{} // For Control+Option, whether captured or not.
	view.OnKey(func(code mi.KeyCode, _ int, pressed, _ bool, _ mi.KeyModifierFlags, _ string, _ int) {
		held[code] = pressed
		captured := false
		w.with(func() { w.held[code], captured = pressed, w.captured })
		if captured && (held[mi.KeyCodeControlLeft] || held[mi.KeyCodeControlRight]) && (held[mi.KeyCodeAltLeft] || held[mi.KeyCodeAltRight]) {
			capture(false)
		}
		status.SetText(fmt.Sprintf("%v %s", code, onOff(pressed, "down", "up")))
	})
	view.OnScroll(func(_ mi.ScrollUnit, d mi.Point, _ mi.KeyModifierFlags) {
		status.SetText(fmt.Sprintf("Scrolled %+.0f, %+.0f", d.X, d.Y))
	})
	view.OnPointerLockEnded(func() { capture(false) }) // The platform's own way out.

	speed := slider("Flying speed", 1, 20, 0, w.speed)
	speed.SetWidth(mi.Points(140))
	speed.OnNumberChanged(func(v float64) { w.with(func() { w.speed = v }) })
	cursor := selectOf("Cursor", []string{"Arrow", "None", "Cross"}, 0, func(i int) {
		switch i {
		case 0:
			view.SetCursor(mi.CursorDefault)
		case 1:
			view.SetCursor(mi.CursorHidden)
		default:
			view.SetCursorImage(crossCursor())
		}
	})
	full := checkbox("Full screen", window.FullScreen())
	full.OnToggled(window.SetFullScreen)
	root := grown(mi.NewColumn(view, mi.Lay(row(mi.SpacingMd, status, hint, speed, cursor, full),
		mi.Layout{Padding: mi.SpacingMd})))
	root.OnDestroyed(window.OnFullScreenChanged(full.SetChecked))
	return root
}
