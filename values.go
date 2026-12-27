package mitsuami

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

func enumString[E ~int32](name string, value E, names map[E]string) string {
	if s, ok := names[value]; ok {
		return s
	}
	return fmt.Sprintf("%s(%d)", name, int32(value)) // A newer library's.
}

func flagsString[F ~uint64](name string, value F, names map[F]string) string {
	if value == 0 {
		return "0"
	}
	var out []string
	for bit := F(1); bit != 0 && value != 0; bit <<= 1 {
		if value&bit == 0 {
			continue
		}
		value &^= bit
		if s, ok := names[bit]; ok {
			out = append(out, s)
		} else {
			out = append(out, fmt.Sprintf("%s(%#x)", name, uint64(bit)))
		}
	}
	return strings.Join(out, "|")
}

// ── Lengths ─────────────────────────────────────────────────────────────────

// Length is a layout's length. The zero Length is auto: as the layout decides.
type Length struct {
	Unit  LengthUnit
	Value float64
}

// Lengther is what a layout takes a length as: a [Length], a [Spacing], or a
// number of a unit ([Points], [Percent]…).
type Lengther interface{ Length() Length }

// Edger is what a layout takes edges as: [Edges], or a length for every side.
type Edger interface{ Edges() Edges }

// Tracker is what a grid takes a row or a column as: a [Track], or a length for
// one always that long.
type Tracker interface{ Track() Track }

// Lengths with a number of their unit.
type (
	Points  float64 // Points.
	Percent float64 // A percentage of the container's length.
	Fr      float64 // A share of a grid's free space.
	Em      float64 // The node's font size.
	Rem     float64 // The platform's body font size.
	Vw      float64 // A percentage of the window's content's width.
	Vh      float64 // A percentage of the window's content's height.
	Vmin    float64 // A percentage of the window's content's smaller side.
	Vmax    float64 // A percentage of the window's content's larger side.
)

var (
	// Auto is a length as the layout decides.
	Auto = Length{}
	// MaxContent is the node's natural size.
	MaxContent = Length{Unit: LengthUnitMaxContent}
	// MinContent is its content's least size, for grid tracks.
	MinContent = Length{Unit: LengthUnitMinContent}
)

// Length is itself.
func (l Length) Length() Length { return l }

// Length is that many of its unit.
func (v Points) Length() Length  { return Length{LengthUnitPoints, float64(v)} }
func (v Percent) Length() Length { return Length{LengthUnitPercent, float64(v)} }
func (v Fr) Length() Length      { return Length{LengthUnitFr, float64(v)} }
func (v Em) Length() Length      { return Length{LengthUnitEm, float64(v)} }
func (v Rem) Length() Length     { return Length{LengthUnitRem, float64(v)} }
func (v Vw) Length() Length      { return Length{LengthUnitVw, float64(v)} }
func (v Vh) Length() Length      { return Length{LengthUnitVh, float64(v)} }
func (v Vmin) Length() Length    { return Length{LengthUnitVmin, float64(v)} }
func (v Vmax) Length() Length    { return Length{LengthUnitVmax, float64(v)} }
func (v Spacing) Length() Length { return Length{LengthUnitSpacing, float64(v)} }

// Edges is it on every side.
func (l Length) Edges() Edges  { return Edges{l, l, l, l} }
func (v Points) Edges() Edges  { return v.Length().Edges() }
func (v Percent) Edges() Edges { return v.Length().Edges() }
func (v Em) Edges() Edges      { return v.Length().Edges() }
func (v Rem) Edges() Edges     { return v.Length().Edges() }
func (v Vw) Edges() Edges      { return v.Length().Edges() }
func (v Vh) Edges() Edges      { return v.Length().Edges() }
func (v Vmin) Edges() Edges    { return v.Length().Edges() }
func (v Vmax) Edges() Edges    { return v.Length().Edges() }
func (v Spacing) Edges() Edges { return v.Length().Edges() }

// Track is one always that long.
func (l Length) Track() Track  { return Track{l, l} }
func (v Points) Track() Track  { return v.Length().Track() }
func (v Percent) Track() Track { return v.Length().Track() }
func (v Fr) Track() Track      { return v.Length().Track() }
func (v Em) Track() Track      { return v.Length().Track() }
func (v Rem) Track() Track     { return v.Length().Track() }
func (v Vw) Track() Track      { return v.Length().Track() }
func (v Vh) Track() Track      { return v.Length().Track() }
func (v Vmin) Track() Track    { return v.Length().Track() }
func (v Vmax) Track() Track    { return v.Length().Track() }
func (v Spacing) Track() Track { return v.Length().Track() }

func (l Length) c() mimi.Length {
	return mimi.Length{Unit: mimi.LengthUnit(l.Unit), Value: float32(l.Value)}
}

func lengthFrom(c mimi.Length) Length { return Length{LengthUnit(c.Unit), float64(c.Value)} }

// Edges is a length for each side of a box. Start and end follow the text's
// direction. A side left out is auto, which for padding is none.
type Edges struct{ Top, End, Bottom, Start Length }

// Edges is itself.
func (e Edges) Edges() Edges { return e }

// Symmetric is edges alike at the top and bottom, and at the start and end.
func Symmetric(vertical, horizontal Lengther) Edges {
	v, h := vertical.Length(), horizontal.Length()
	return Edges{v, h, v, h}
}

func (e Edges) c() mimi.Edges {
	return mimi.Edges{Top: e.Top.c(), End: e.End.c(), Bottom: e.Bottom.c(), Start: e.Start.c()}
}

func edgesFrom(c mimi.Edges) Edges {
	return Edges{lengthFrom(c.Top), lengthFrom(c.End), lengthFrom(c.Bottom), lengthFrom(c.Start)}
}

// Track is a grid's row or column: as small as Min, as large as Max.
type Track struct{ Min, Max Length }

// Track is itself.
func (t Track) Track() Track { return t }

func tracksC(c *mimi.Arena, tracks []Tracker) *mimi.Track {
	out := make([]mimi.Track, len(tracks))
	for i, t := range tracks {
		track := t.Track()
		out[i] = mimi.Track{Min: track.Min.c(), Max: track.Max.c()}
	}
	return mimi.Array(c, out)
}

// GridPlacement is where a grid's child goes: from a line (1 is the first, a
// negative one counts from the end, 0 is the next free) across Span tracks (0
// is 1).
type GridPlacement struct{ Start, Span int }

func (g GridPlacement) c() mimi.GridPlacement {
	return mimi.GridPlacement{Start: int32(g.Start), Span: uint32(g.Span)}
}

func gridPlacementFrom(c mimi.GridPlacement) GridPlacement {
	return GridPlacement{int(c.Start), int(c.Span)}
}

// ── Geometry ────────────────────────────────────────────────────────────────

// Point is a point, or an offset, in points.
type Point struct{ X, Y float64 }

func (p Point) c() mimi.Offset2Df { return mimi.Offset2Df{X: float32(p.X), Y: float32(p.Y)} }

func pointFrom(c mimi.Offset2Df) Point { return Point{float64(c.X), float64(c.Y)} }

// Size is a size in points.
type Size struct{ Width, Height float64 }

func (s Size) c() mimi.Extent2Df {
	return mimi.Extent2Df{Width: float32(s.Width), Height: float32(s.Height)}
}

func sizeFrom(c mimi.Extent2Df) Size { return Size{float64(c.Width), float64(c.Height)} }

// Rect is a rectangle in points, from its top left.
type Rect struct{ X, Y, Width, Height float64 }

func (r Rect) c() mimi.Rect2Df {
	return mimi.Rect2Df{Offset: Point{r.X, r.Y}.c(), Extent: Size{r.Width, r.Height}.c()}
}

func rectFrom(c mimi.Rect2Df) Rect {
	return Rect{float64(c.Offset.X), float64(c.Offset.Y), float64(c.Extent.Width), float64(c.Extent.Height)}
}

// Insets is distances from a box's edges, in points. Start and end follow the
// text's direction.
type Insets struct{ Top, End, Bottom, Start float64 }

func insetsFrom(c mimi.Insets) Insets {
	return Insets{float64(c.Top), float64(c.End), float64(c.Bottom), float64(c.Start)}
}

// SurfaceSize is a GPU surface's size in pixels, and its pixels per point.
type SurfaceSize struct {
	Width, Height int
	Scale         float64
}

func surfaceSizeFrom(c mimi.SurfaceSize) SurfaceSize {
	return SurfaceSize{int(c.Width), int(c.Height), float64(c.Scale)}
}

// ── Colours and pixels ──────────────────────────────────────────────────────

// Color is a colour: one of the platform's own, which follow dark mode, high
// contrast and the accent, or a fixed one.
type Color struct {
	Semantic   SemanticColor // Not SemanticColorNone: the platform's own.
	R, G, B, A uint8
}

// Colorer is what's taken as a colour: a [Color] or a [SemanticColor].
type Colorer interface{ Color() Color }

// Color is itself.
func (c Color) Color() Color { return c }

// Color is the platform's own colour.
func (s SemanticColor) Color() Color { return Color{Semantic: s} }

// RGB is a fixed opaque colour.
func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b, A: 255} }

// RGBA is a fixed colour, its alpha not multiplied in.
func RGBA(r, g, b, a uint8) Color { return Color{R: r, G: g, B: b, A: a} }

func (c Color) String() string {
	if c.Semantic != SemanticColorNone {
		return c.Semantic.String()
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

func (c Color) c() mimi.Color {
	return mimi.Color{Semantic: mimi.SemanticColor(c.Semantic), R: c.R, G: c.G, B: c.B, A: c.A}
}

func colorFrom(c mimi.Color) Color { return Color{SemanticColor(c.Semantic), c.R, c.G, c.B, c.A} }

// Pixels is an image: premultiplied RGBA, row by row, as an image.RGBA's Pix is.
type Pixels struct {
	Width, Height int
	Stride        int     // Bytes from a row to the next; 0 is 4 a pixel.
	Scale         float64 // Pixels per point; 0 is 1.
	Pix           []byte
}

func (p Pixels) with(f func(*mimi.ImagePixels)) {
	// Bounded first, so that no product below overflows, nor a uint32 in C.
	if p.Width <= 0 || p.Height <= 0 || p.Stride < 0 ||
		p.Width > math.MaxInt32/4 || p.Height > math.MaxInt32 || p.Stride > math.MaxInt32 {
		panic(fmt.Sprintf("mitsuami: pixels of %dx%d, %d bytes a row", p.Width, p.Height, p.Stride))
	}
	if p.Stride == 0 {
		p.Stride = p.Width * 4
	}
	if p.Scale == 0 {
		p.Scale = 1
	}
	if p.Stride < p.Width*4 || len(p.Pix) < p.Stride*(p.Height-1)+p.Width*4 {
		panic(fmt.Sprintf("mitsuami: %d bytes of pixels for %dx%d", len(p.Pix), p.Width, p.Height))
	}
	pix := p.Pix
	if missing := p.Stride*p.Height - len(pix); missing > 0 {
		// A sub-image's last row may end early.
		pix = append(slices.Clip(pix), make([]byte, missing)...)
	}
	var c mimi.Arena
	defer c.Free()
	f(&mimi.ImagePixels{
		Type: mimi.TypeImagePixels, Width: uint32(p.Width), Height: uint32(p.Height),
		RowPitch: uint32(p.Stride), Scale: float32(p.Scale), Data: mimi.Array(&c, pix),
	})
}
