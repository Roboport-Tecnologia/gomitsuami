package main

import (
	"math"
	"sync"
	"time"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

// The GPU surface page's world: a cube to spin and a camera to fly, as Rust's example
// has them.

type vec3 [3]float64

func (a vec3) add(b vec3) vec3             { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec3) sub(b vec3) vec3             { return a.add(b.mul(-1)) }
func (a vec3) mul(k float64) vec3          { return vec3{a[0] * k, a[1] * k, a[2] * k} }
func (a vec3) dot(b vec3) float64          { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a vec3) length() float64             { return math.Sqrt(a.dot(a)) }
func (a vec3) lerp(b vec3, t float64) vec3 { return a.add(b.sub(a).mul(t)) }
func (a vec3) cross(b vec3) vec3 {
	return vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// unit is its direction, or another if it has none.
func (a vec3) unit(none vec3) vec3 {
	if n := a.length(); n > 1e-9 {
		return a.mul(1 / n)
	}
	return none
}

// mat3 is a rotation, by columns: where it takes each axis.
type mat3 [3]vec3

// inverse applies the rotation the other way.
func (m mat3) inverse(v vec3) vec3 { return vec3{m[0].dot(v), m[1].dot(v), m[2].dot(v)} }

// about turns a rotation further, about an axis in the world.
func (m mat3) about(axis vec3, angle float64) mat3 {
	sin, cos := math.Sincos(angle)
	for i, v := range m {
		m[i] = v.mul(cos).add(axis.cross(v).mul(sin)).add(axis.mul(axis.dot(v) * (1 - cos)))
	}
	// Square again, whatever many small turns have added up to.
	m[0] = m[0].unit(vec3{1, 0, 0})
	m[1] = m[1].sub(m[0].mul(m[0].dot(m[1]))).unit(vec3{0, 1, 0})
	m[2] = m[0].cross(m[1])
	return m
}

const (
	tanHalfFOV   = 0.5773503 // Of half the vertical field of view, 60°.
	planetRadius = 14.0
)

var planet = vec3{-40, -12, -90}

// world is shared by the app's goroutine, whose input changes it, and the renderer's,
// whose frames move it on. The cube is 2 across at the origin.
type world struct {
	mu sync.Mutex

	eye, velocity vec3
	yaw, pitch    float64
	spin          mat3
	turn          vec3 // How fast it turns: radians a second, about its axis.
	grab          *grab
	hover         bool
	glow          float64 // Lights it up while hovered or held.
	captured, raw bool    // raw: raw moves come, so they look and not the others.
	held          map[mi.KeyCode]bool
	speed         float64
	view          [2]float64 // The surface's size, in points.
	pointer       *mi.Point
	drawn         *mi.Point // Where the trail has been drawn to.

	frames int
	err    error
}

// grab is the pointer holding the cube: where, when, and where on it from its centre.
type grab struct {
	at   mi.Point
	when time.Time
	arm  vec3
}

func newWorld() *world {
	spin := mat3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}.about(vec3{0, 1, 0}, 0.7).about(vec3{1, 0, 0}, 0.5)
	return &world{
		eye: vec3{0, 0, 5}, spin: spin, turn: vec3{0.1, 0.25, 0.04}, speed: 6,
		view: [2]float64{1, 1}, held: map[mi.KeyCode]bool{},
	}
}

func (w *world) with(f func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	f()
}

func (w *world) basis() (forward, right, up vec3) {
	forward = vec3{math.Cos(w.pitch) * math.Sin(w.yaw), math.Sin(w.pitch), -math.Cos(w.pitch) * math.Cos(w.yaw)}
	right = forward.cross(vec3{0, 1, 0}).unit(vec3{1, 0, 0})
	return forward, right, right.cross(forward)
}

// hit is where the ray through a point of the surface, as the shader casts it, meets
// the cube.
func (w *world) hit(at mi.Point) (vec3, bool) {
	forward, right, up := w.basis()
	x, y := (at.X-w.view[0]/2)/(w.view[1]/2), (at.Y-w.view[1]/2)/(w.view[1]/2)
	ray := forward.add(right.mul(x * tanHalfFOV)).sub(up.mul(y * tanHalfFOV)).unit(forward)
	from, along := w.spin.inverse(w.eye), w.spin.inverse(ray)
	enter, exit := math.Inf(-1), math.Inf(1)
	for i := range 3 {
		a, b := (-1-from[i])/along[i], (1-from[i])/along[i]
		enter, exit = max(enter, min(a, b)), min(exit, max(a, b))
	}
	return w.eye.add(ray.mul(enter)), enter <= exit && enter > 0
}

func (w *world) look(d mi.Point) {
	w.yaw += d.X * 0.0025
	w.pitch = max(-1.5, min(1.5, w.pitch-d.Y*0.0025))
}

func (w *world) capture(on bool) {
	w.captured = on
	clear(w.held)
	w.grab, w.hover, w.pointer, w.drawn = nil, false, nil, nil
}

func (w *world) pointerMoved(at mi.Point) {
	if w.captured {
		return
	}
	w.pointer = &at
	hit, on := w.hit(at)
	w.hover = on
	if w.grab == nil {
		return
	}
	// The pointer's move where the cube was held, over the time it took, is the push.
	// It turns the cube about its centre, more the farther off the centre it is.
	now := time.Now()
	seconds := max(now.Sub(w.grab.when).Seconds(), 1.0/240)
	forward, right, up := w.basis()
	depth := w.grab.arm.sub(w.eye).dot(forward)
	push := right.mul(at.X - w.grab.at.X).sub(up.mul(at.Y - w.grab.at.Y)).mul(2 * tanHalfFOV * depth / w.view[1] / seconds)
	arm := w.grab.arm
	if on {
		arm = hit
	}
	w.turn = w.turn.lerp(arm.cross(push).mul(1/arm.dot(arm)), 0.5)
	if n := w.turn.length(); n > 30 {
		w.turn = w.turn.mul(30 / n)
	}
	w.grab = &grab{at, now, arm}
}

// press grabs the cube, or says that it missed.
func (w *world) press(at mi.Point) bool {
	arm, on := w.hit(at)
	if on {
		w.grab = &grab{at, time.Now(), arm}
	}
	return on
}

// step moves the world on by dt seconds.
func (w *world) step(dt float64) {
	if w.grab != nil && time.Since(w.grab.when) > 50*time.Millisecond {
		w.turn = w.turn.mul(math.Exp(-8 * dt)) // Held still, it's held back.
	}
	if angle := w.turn.length(); angle > 1e-5 {
		w.spin = w.spin.about(w.turn.mul(1/angle), angle*dt)
	}
	w.turn = w.turn.mul(math.Exp(-0.05 * dt)) // Space barely holds it back.
	lit := 0.0
	if w.hover || w.grab != nil {
		lit = 1
	}
	w.glow += (lit - w.glow) * (1 - math.Exp(-10*dt))

	key := func(codes ...mi.KeyCode) float64 {
		for _, code := range codes {
			if w.captured && w.held[code] {
				return 1
			}
		}
		return 0
	}
	forward, right, _ := w.basis()
	wish := forward.mul(key(mi.KeyCodeKeyW) - key(mi.KeyCodeKeyS)).
		add(right.mul(key(mi.KeyCodeKeyD) - key(mi.KeyCodeKeyA))).
		add(vec3{0, key(mi.KeyCodeSpace, mi.KeyCodeKeyE) - key(mi.KeyCodeKeyQ), 0})
	w.velocity = w.velocity.lerp(wish.unit(vec3{}).mul(w.speed), 1-math.Exp(-5*dt))
	w.eye = w.eye.add(w.velocity.mul(dt))
	// Flying into the cube or the planet only slides past them.
	for _, ball := range []struct {
		centre vec3
		radius float64
	}{{vec3{}, 2}, {planet, planetRadius + 0.5}} {
		if off := w.eye.sub(ball.centre); off.length() < ball.radius {
			w.eye = ball.centre.add(off.unit(vec3{0, 0, 1}).mul(ball.radius))
		}
	}
}

// params is the shader's Params for a frame.
func (w *world) params(size mi.SurfaceSize, seconds, dt float64) [40]float32 {
	forward, right, up := w.basis()
	var stroke [4]float64 // The trail's newest stretch, in pixels.
	drawing := 0.0
	if w.drawn != nil && w.pointer != nil {
		drawing = 1
		stroke = [4]float64{w.drawn.X * size.Scale, w.drawn.Y * size.Scale, w.pointer.X * size.Scale, w.pointer.Y * size.Scale}
	}
	w.drawn = w.pointer
	var out [40]float32
	for i, r := range [10][4]float64{
		{w.eye[0], w.eye[1], w.eye[2], seconds},
		{right[0], right[1], right[2], tanHalfFOV},
		{up[0], up[1], up[2], dt},
		{forward[0], forward[1], forward[2], drawing},
		{w.spin[0][0], w.spin[0][1], w.spin[0][2], 0},
		{w.spin[1][0], w.spin[1][1], w.spin[1][2], w.glow},
		{w.spin[2][0], w.spin[2][1], w.spin[2][2], 0},
		{float64(size.Width), float64(size.Height), size.Scale, 0},
		stroke,
		{planet[0], planet[1], planet[2], planetRadius},
	} {
		for j, v := range r {
			out[i*4+j] = float32(v)
		}
	}
	return out
}
