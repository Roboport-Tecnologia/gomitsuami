package mitsuami

import (
	"errors"

	"github.com/Roboport-Tecnologia/gomitsuami/internal/bridge"
	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

func init() {
	bridge.Check = check
	bridge.MenuItemID = menuItemID
}

// ── Containers ──────────────────────────────────────────────────────────────

// NewColumn makes a container that lays its children out from top to bottom.
func NewColumn(children ...Node) *Container {
	n := NewContainer(children...)
	n.SetDirection(LayoutDirectionColumn)
	return n
}

// NewRow makes a container that lays its children out side by side, in the
// text's direction.
func NewRow(children ...Node) *Container {
	n := NewContainer(children...)
	n.SetDirection(LayoutDirectionRow)
	return n
}

// NewGrid makes a container that lays its children out in a grid with these
// columns. A child goes in the next free cell, or where its GridRow and
// GridColumn say.
func NewGrid(columns []Tracker, children ...Node) *Container {
	n := NewContainer(children...)
	n.SetDisplay(DisplayGrid)
	n.SetGridColumns(columns...)
	return n
}

// NewScrollView makes a view that scrolls its content, a container the platform
// makes with it: its children go there.
func NewScrollView(children ...Node) *ScrollView {
	instance := verify()
	n := &ScrollView{}
	var view, content mimi.Node
	check(mimi.CreateScrollView(instance, &mimi.ScrollViewCreateInfo{
		Type: mimi.TypeScrollViewCreateInfo, Axes: mimi.ScrollAxesVertical,
	}, &view, &content), "mimiCreateScrollView")
	n.made(n, mimi.NodeKindScrollView, view)
	n.content = Adopt(content).(*Container)
	n.addChildren(children)
	return n
}

// Content is the container it scrolls, to lay its children out.
func (n *ScrollView) Content() *Container { return n.content }

// ── Windows ─────────────────────────────────────────────────────────────────

// WindowOptions is how a window starts.
type WindowOptions struct {
	Title string
	// Size is its content's, in points. A width of 0 is the default, and a
	// height of 0 fits the content.
	Size   Size
	Sizing WindowSizing // How its size follows its content.
	Flags  WindowCreateFlags
}

// NewWindow makes a window as wide as the default and as high as its content. It
// shows at the end of the turn. When the user closes it it's destroyed, unless
// OnCloseRequested has a handler, which then decides. The app ends as its last
// window goes.
func NewWindow(title string, children ...Node) *Window {
	return NewWindowWith(WindowOptions{Title: title}, children...)
}

// NewWindowWith makes a window, as [NewWindow] does, with options. One with a
// height and no Sizing keeps that height.
func NewWindowWith(options WindowOptions, children ...Node) *Window {
	instance := verify()
	if options.Size.Height != 0 && options.Sizing == WindowSizingFitContentHeight {
		options.Sizing = WindowSizingFixed
	}
	var c mimi.Arena
	defer c.Free()
	n := &Window{}
	var handle mimi.Node
	check(mimi.CreateWindow(instance, &mimi.WindowCreateInfo{
		Type: mimi.TypeWindowCreateInfo, Flags: mimi.WindowCreateFlags(options.Flags),
		Title: optional(&c, options.Title), Size: options.Size.c(), Sizing: mimi.WindowSizing(options.Sizing),
	}, &handle), "mimiCreateWindow")
	n.made(n, mimi.NodeKindWindow, handle)
	n.addChildren(children)
	return n
}

// Close closes it now, without asking OnCloseRequested.
func (n *Window) Close() { n.Destroy() }

// ── Suggestions, dropped files ──────────────────────────────────────────────

// Suggestion is what a search field suggests: a title, and a detail or "".
type Suggestion struct{ Title, Detail string }

func (n *NodeBase) suggestions() []Suggestion {
	var count uint32
	check(mimi.GetSuggestionCount(n.handle, &count), "mimiGetSuggestionCount")
	out := make([]Suggestion, count)
	for i := range out {
		out[i].Title = twoCallString("mimiGetSuggestionTitle", func(capacity uint32, size *uint32, b *byte) mimi.Result {
			return mimi.GetSuggestionTitle(n.handle, uint32(i), capacity, size, b)
		})
		out[i].Detail = twoCallString("mimiGetSuggestionDetail", func(capacity uint32, size *uint32, b *byte) mimi.Result {
			return mimi.GetSuggestionDetail(n.handle, uint32(i), capacity, size, b)
		})
	}
	return out
}

func (n *NodeBase) setSuggestions(suggestions []Suggestion) {
	var c mimi.Arena
	defer c.Free()
	titles := make([]string, len(suggestions))
	details := make([]*byte, len(suggestions))
	for i, s := range suggestions {
		titles[i], details[i] = s.Title, optional(&c, s.Detail)
	}
	check(mimi.SetSuggestions(n.handle, uint32(len(titles)), c.Strings(titles), mimi.Array(&c, details)), "mimiSetSuggestions")
}

func (n *NodeBase) acceptFiles(flags FileDropFlags, extensions []string) {
	var c mimi.Arena
	defer c.Free()
	check(mimi.SetFileDrop(n.handle, &mimi.FileDropInfo{
		Type: mimi.TypeFileDropInfo, Flags: mimi.FileDropFlags(flags),
		ExtensionCount: uint32(len(extensions)), Extensions: c.Strings(extensions),
	}), "mimiSetFileDrop")
}

// ── Drawn views ─────────────────────────────────────────────────────────────

// NewDrawnView makes a control the app draws, with its natural size, which its
// layout may change. draw is called whenever the platform needs a frame, with
// the size to draw at. It may only draw. actions are what assistive technology
// may ask of it (OnAccessibilityAction).
func NewDrawnView(size Size, actions DrawnActionFlags, draw func(canvas *Canvas, size Size)) *DrawnView {
	instance := verify()
	n := &DrawnView{}
	n.draw = draw
	data := mimi.NewUserData(mimi.DrawCallback(func(_ mimi.Node, canvas mimi.Canvas, size mimi.Extent2Df) {
		if n.draw == nil {
			return
		}
		c := Canvas{canvas}
		guarded(func() { n.draw(&c, sizeFrom(size)) })
		c.handle = 0
	}))
	var handle mimi.Node
	result := mimi.CreateDrawn(instance, &mimi.DrawnCreateInfo{
		Type: mimi.TypeDrawnCreateInfo, Size: size.c(), ActionFlags: mimi.DrawnActionFlags(actions),
		PfnDraw: mimi.CallDrawCallback, UserData: uintptr(data),
	}, &handle)
	if result.Failed() {
		data.Delete()
	}
	check(result, "mimiCreateDrawn")
	current.listeners[data] = struct{}{}
	n.made(n, mimi.NodeKindDrawn, handle)
	n.OnDestroyed(func() { unlisten(data) })
	return n
}

// Canvas is what a drawn view draws on, while its draw function runs.
type Canvas struct{ handle mimi.Canvas }

// FillRect fills a rectangle, its corners rounded by radius.
func (c *Canvas) FillRect(rect Rect, radius float64, color Colorer) { c.rect(rect, radius, color, 0) }

// StrokeRect draws a rectangle's outline.
func (c *Canvas) StrokeRect(rect Rect, radius, width float64, color Colorer) {
	c.rect(rect, radius, color, width)
}

// FillEllipse fills the ellipse in a rectangle.
func (c *Canvas) FillEllipse(rect Rect, color Colorer) { c.ellipse(rect, color, 0) }

// StrokeEllipse draws the outline of the ellipse in a rectangle.
func (c *Canvas) StrokeEllipse(rect Rect, width float64, color Colorer) {
	c.ellipse(rect, color, width)
}

// FillPath fills a path.
func (c *Canvas) FillPath(path *Path, color Colorer) { c.path(path, color, 0) }

// StrokePath draws a path's lines.
func (c *Canvas) StrokePath(path *Path, width float64, color Colorer) { c.path(path, color, width) }

func (c *Canvas) rect(rect Rect, radius float64, color Colorer, width float64) {
	r := rect.c()
	check(mimi.CanvasDrawRect(c.handle, &r, float32(radius), color.Color().c(), float32(width)), "mimiCanvasDrawRect")
}

func (c *Canvas) ellipse(rect Rect, color Colorer, width float64) {
	r := rect.c()
	check(mimi.CanvasDrawEllipse(c.handle, &r, color.Color().c(), float32(width)), "mimiCanvasDrawEllipse")
}

func (c *Canvas) path(path *Path, color Colorer, width float64) {
	check(mimi.CanvasDrawPath(c.handle, uint32(len(path.elements)), pointer(path.elements),
		color.Color().c(), float32(width)), "mimiCanvasDrawPath")
}

// Path is lines and curves, from a first MoveTo. The zero Path is empty.
type Path struct{ elements []mimi.PathElement }

func (p *Path) add(verb mimi.PathVerb, points ...Point) *Path {
	e := mimi.PathElement{Verb: verb}
	for i, point := range points {
		e.Points[i] = point.c()
	}
	p.elements = append(p.elements, e)
	return p
}

// MoveTo starts a line at a point.
func (p *Path) MoveTo(x, y float64) *Path { return p.add(mimi.PathVerbMoveTo, Point{x, y}) }

// LineTo draws a line to a point.
func (p *Path) LineTo(x, y float64) *Path { return p.add(mimi.PathVerbLineTo, Point{x, y}) }

// CubicTo draws a Bézier curve to end, by two control points.
func (p *Path) CubicTo(control1, control2, end Point) *Path {
	return p.add(mimi.PathVerbCubicTo, control1, control2, end)
}

// Close draws a line back to where the last MoveTo was.
func (p *Path) Close() *Path { return p.add(mimi.PathVerbClose) }

// ── The platform's own objects ──────────────────────────────────────────────

// native is a toolkit's extension for its own objects. Which is which toolkit's
// is a table: the registry says it only in mimiGetToolkit's words.
type native struct {
	toolkit   Toolkit
	extension string
	tweak     func(node mimi.Node, f func(object uintptr), data *mimi.UserData) mimi.Result
	view      func(instance mimi.Instance, create func() uintptr, data *mimi.UserData, node *mimi.Node) mimi.Result
}

var natives = []native{
	{
		ToolkitGtk, mimi.ROPGtkNativeExtensionName,
		func(node mimi.Node, f func(uintptr), data *mimi.UserData) mimi.Result {
			*data = mimi.NewUserData(mimi.GtkTweakCallbackROP(func(_ mimi.Node, o uintptr) { f(o) }))
			return mimi.SetGtkTweakROP(node, mimi.CallGtkTweakCallbackROP, uintptr(*data))
		},
		func(instance mimi.Instance, create func() uintptr, data *mimi.UserData, node *mimi.Node) mimi.Result {
			*data = mimi.NewUserData(mimi.CreateGtkViewCallbackROP(create))
			return mimi.CreateGtkViewROP(instance, &mimi.GtkViewCreateInfoROP{
				Type:     mimi.TypeGtkViewCreateInfoROP,
				UserData: uintptr(*data), PfnCreate: mimi.CallCreateGtkViewCallbackROP,
			}, node)
		},
	},
	{
		ToolkitQt, mimi.ROPQtNativeExtensionName,
		func(node mimi.Node, f func(uintptr), data *mimi.UserData) mimi.Result {
			*data = mimi.NewUserData(mimi.QtTweakCallbackROP(func(_ mimi.Node, o uintptr) { f(o) }))
			return mimi.SetQtTweakROP(node, mimi.CallQtTweakCallbackROP, uintptr(*data))
		},
		func(instance mimi.Instance, create func() uintptr, data *mimi.UserData, node *mimi.Node) mimi.Result {
			*data = mimi.NewUserData(mimi.CreateQtViewCallbackROP(create))
			return mimi.CreateQtViewROP(instance, &mimi.QtViewCreateInfoROP{
				Type:     mimi.TypeQtViewCreateInfoROP,
				UserData: uintptr(*data), PfnCreate: mimi.CallCreateQtViewCallbackROP,
			}, node)
		},
	},
	{
		ToolkitAppkit, mimi.ROPAppkitNativeExtensionName,
		func(node mimi.Node, f func(uintptr), data *mimi.UserData) mimi.Result {
			*data = mimi.NewUserData(mimi.AppKitTweakCallbackROP(func(_ mimi.Node, o uintptr) { f(o) }))
			return mimi.SetAppKitTweakROP(node, mimi.CallAppKitTweakCallbackROP, uintptr(*data))
		},
		func(instance mimi.Instance, create func() uintptr, data *mimi.UserData, node *mimi.Node) mimi.Result {
			*data = mimi.NewUserData(mimi.CreateAppKitViewCallbackROP(create))
			return mimi.CreateAppKitViewROP(instance, &mimi.AppKitViewCreateInfoROP{
				Type:     mimi.TypeAppKitViewCreateInfoROP,
				UserData: uintptr(*data), PfnCreate: mimi.CallCreateAppKitViewCallbackROP,
			}, node)
		},
	},
	{
		ToolkitWinui, mimi.ROPWinuiNativeExtensionName,
		func(node mimi.Node, f func(uintptr), data *mimi.UserData) mimi.Result {
			*data = mimi.NewUserData(mimi.WinUiTweakCallbackROP(func(_ mimi.Node, o uintptr) { f(o) }))
			return mimi.SetWinUiTweakROP(node, mimi.CallWinUiTweakCallbackROP, uintptr(*data))
		},
		func(instance mimi.Instance, create func() uintptr, data *mimi.UserData, node *mimi.Node) mimi.Result {
			*data = mimi.NewUserData(mimi.CreateWinUiViewCallbackROP(create))
			return mimi.CreateWinUiViewROP(instance, &mimi.WinUiViewCreateInfoROP{
				Type:     mimi.TypeWinUiViewCreateInfoROP,
				UserData: uintptr(*data), PfnCreate: mimi.CallCreateWinUiViewCallbackROP,
			}, node)
		},
	},
	{
		ToolkitWin32, mimi.ROPWin32NativeExtensionName,
		func(node mimi.Node, f func(uintptr), data *mimi.UserData) mimi.Result {
			*data = mimi.NewUserData(mimi.Win32TweakCallbackROP(func(_ mimi.Node, o uintptr) { f(o) }))
			return mimi.SetWin32TweakROP(node, mimi.CallWin32TweakCallbackROP, uintptr(*data))
		}, nil,
	},
}

// NativeExtensions names the native extensions the library has, which
// [NodeBase.SetNativeTweak] and [NewNativeView] need, for [App.Extensions].
func NativeExtensions() []string {
	var names []string
	for _, n := range natives {
		names = append(names, n.extension)
	}
	return available(names)
}

func runningNative() *native {
	for i := range natives {
		if natives[i].toolkit == RunningToolkit() {
			return &natives[i]
		}
	}
	return nil
}

// SetNativeTweak runs tweak on the node's own object of the platform when it's
// there, if the app runs on that toolkit: a GtkWidget *, a QObject *, an NSView *,
// a UIElement's IInspectable * or an HWND, borrowed for the call. It must make
// no calls to mitsuami. Its toolkit's extension must be enabled: see
// [NativeExtensions].
func (n *NodeBase) SetNativeTweak(toolkit Toolkit, tweak func(object uintptr)) {
	verify()
	running := runningNative()
	if running == nil || running.toolkit != toolkit {
		return // Another toolkit's: an app gives one for each.
	}
	n.tweak = tweak
	if n.tweaking != 0 {
		return // The one that's set calls the new one from now on.
	}
	var data mimi.UserData
	result := running.tweak(n.handle, func(object uintptr) {
		if f := n.tweak; f != nil {
			guarded(func() { f(object) })
		}
	}, &data)
	if result.Failed() {
		data.Delete()
		check(result, "mimiSet"+toolkit.String()+"Tweak")
	}
	current.listeners[data] = struct{}{}
	n.tweaking = data
}

// NewNativeView hosts an object of the platform's own that create gives, as
// [NodeBase.SetNativeTweak] says which. create is called once, when the platform
// makes the node, and must make no calls to mitsuami. 0 is an empty view.
func NewNativeView(create func() (object uintptr)) (*NodeBase, error) {
	instance := verify()
	running := runningNative()
	if running == nil || running.view == nil {
		return nil, &Error{
			Result: ErrorFeatureUnsupported, Function: "NewNativeView",
			Message: RunningToolkit().String() + " has no native views",
		}
	}
	var data mimi.UserData
	var handle mimi.Node
	result := running.view(instance, func() (object uintptr) {
		guarded(func() { object = create() })
		return object
	}, &data, &handle)
	if err := callError(result, "NewNativeView"); err != nil {
		data.Delete()
		return nil, err
	}
	current.listeners[data] = struct{}{}
	n := Adopt(handle).Base()
	n.OnDestroyed(func() { unlisten(data) })
	return n, nil
}

// ── GPU surfaces ────────────────────────────────────────────────────────────

// The surface extensions, one for each platform a surface may be of.
var surfaces = map[SurfacePlatform]struct {
	extension string
	handles   func(surface mimi.Surface) (any, mimi.Result)
}{
	SurfacePlatformWayland: {mimi.ROPWaylandSurfaceExtensionName, func(s mimi.Surface) (any, mimi.Result) {
		h := mimi.WaylandSurfaceROP{Type: mimi.TypeWaylandSurfaceROP}
		r := mimi.GetWaylandSurfaceROP(s, &h)
		return WaylandSurface{h.Display, h.Surface}, r
	}},
	SurfacePlatformXlib: {mimi.ROPXlibSurfaceExtensionName, func(s mimi.Surface) (any, mimi.Result) {
		h := mimi.XlibSurfaceROP{Type: mimi.TypeXlibSurfaceROP}
		r := mimi.GetXlibSurfaceROP(s, &h)
		return XlibSurface{h.Display, h.Window}, r
	}},
	SurfacePlatformXcb: {mimi.ROPXcbSurfaceExtensionName, func(s mimi.Surface) (any, mimi.Result) {
		h := mimi.XcbSurfaceROP{Type: mimi.TypeXcbSurfaceROP}
		r := mimi.GetXcbSurfaceROP(s, &h)
		return XcbSurface{h.Connection, h.Window}, r
	}},
	SurfacePlatformAppkit: {mimi.ROPAppkitSurfaceExtensionName, func(s mimi.Surface) (any, mimi.Result) {
		h := mimi.AppKitSurfaceROP{Type: mimi.TypeAppKitSurfaceROP}
		r := mimi.GetAppKitSurfaceROP(s, &h)
		return AppKitSurface{h.View}, r
	}},
	SurfacePlatformWin32: {mimi.ROPWin32SurfaceExtensionName, func(s mimi.Surface) (any, mimi.Result) {
		h := mimi.Win32SurfaceROP{Type: mimi.TypeWin32SurfaceROP}
		r := mimi.GetWin32SurfaceROP(s, &h)
		return Win32Surface{h.Hwnd, h.Hinstance}, r
	}},
}

// A native surface's handles, by its platform: pointers, as numbers, and X11's
// window ids.
type (
	WaylandSurface struct{ Display, Surface uintptr } // wl_display *, wl_surface *.
	XlibSurface    struct {                           // Display *, Window.
		Display uintptr
		Window  uint64
	}
	XcbSurface struct { // xcb_connection_t *, xcb_window_t.
		Connection uintptr
		Window     uint32
	}
	AppKitSurface struct{ View uintptr }            // NSView *: its layer is a CAMetalLayer.
	Win32Surface  struct{ Hwnd, Hinstance uintptr } // HWND, HINSTANCE.
)

// SurfaceExtensions names the surface extensions the library has, which
// [GPUSurface.Acquire] needs, for [App.Extensions].
func SurfaceExtensions() []string {
	var names []string
	for _, s := range surfaces {
		names = append(names, s.extension)
	}
	return available(names)
}

// NativeSurface is a GPU surface's native surface, held for a renderer. It stays
// until Release, after its node or the app is gone too. Any goroutine may use
// it.
type NativeSurface struct {
	Platform SurfacePlatform
	// Handles is a [WaylandSurface], [XlibSurface], [XcbSurface],
	// [AppKitSurface] or [Win32Surface], as Platform says.
	Handles any
	handle  mimi.Surface
}

func acquireSurface(node mimi.Node) (*NativeSurface, error) {
	s := &NativeSurface{}
	if err := callError(mimi.AcquireSurface(node, &s.handle), "mimiAcquireSurface"); err != nil {
		return nil, err
	}
	var platform mimi.SurfacePlatform
	result := mimi.GetSurfacePlatform(s.handle, &platform)
	if !result.Failed() {
		s.Platform = SurfacePlatform(platform)
		if from, ok := surfaces[s.Platform]; ok {
			s.Handles, result = from.handles(s.handle)
		}
	}
	if err := callError(result, "GPUSurface.Acquire"); err != nil {
		s.Release()
		var e *Error
		if errors.As(err, &e) && e.Result == ErrorFunctionUnsupported && e.Message == "" {
			e.Message = "it needs " + surfaces[s.Platform].extension + " in App.Extensions (SurfaceExtensions)"
		}
		return nil, err
	}
	return s, nil
}

// Size is its size now, kept current as the platform lays it out. It may be 0 by
// 0 at first, before the platform has: there's nothing to draw on yet.
func (s *NativeSurface) Size() SurfaceSize {
	var size mimi.SurfaceSize
	check(mimi.GetSurfaceSize(s.handle, &size), "mimiGetSurfaceSize")
	return surfaceSizeFrom(size)
}

// Release lets it go, once what was made on it is gone. Releasing it again does
// nothing.
func (s *NativeSurface) Release() {
	if s.handle != 0 {
		mimi.ReleaseSurface(s.handle)
		s.handle = 0
	}
}
