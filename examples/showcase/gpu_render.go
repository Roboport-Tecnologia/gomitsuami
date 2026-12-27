package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"runtime"
	"time"
	"unsafe"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
	"github.com/oliverbestmann/webgpu/wgpu"
)

//go:embed scene.wgsl
var sceneShader string

// frame is how long to wait while there's nothing to present to.
const frame = 16 * time.Millisecond

// inkFormat is the trail's: it holds more than 1 where strokes cross.
const inkFormat = wgpu.TextureFormatRGBA16Float

// target is a native surface, as wgpu has it.
type target struct {
	instance *wgpu.Instance
	surface  *wgpu.Surface
}

// pointer is a native object's address as wgpu takes it. It's not Go's memory.
func pointer(object uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&object)) }

func newTarget(native *mi.NativeSurface) (t *target, err error) {
	defer recovered(&err)
	var from wgpu.SurfaceDescriptor
	switch h := native.Handles.(type) {
	case mi.WaylandSurface:
		from.WaylandSurface = &wgpu.SurfaceSourceWaylandSurface{Display: pointer(h.Display), Surface: pointer(h.Surface)}
	case mi.XlibSurface:
		from.XlibWindow = &wgpu.SurfaceSourceXlibWindow{Display: pointer(h.Display), Window: uint32(h.Window)}
	case mi.XcbSurface:
		from.XcbWindow = &wgpu.SurfaceSourceXcbWindow{Connection: pointer(h.Connection), Window: h.Window}
	case mi.AppKitSurface: // mitsuami's view has a CAMetalLayer already, sized with it.
		from.MetalLayer = &wgpu.SurfaceSourceMetalLayer{Layer: pointer(ask(h.View, "layer", 0))}
	case mi.Win32Surface:
		from.WindowsHWND = &wgpu.SurfaceSourceWindowsHWND{Hwnd: pointer(h.Hwnd), Hinstance: pointer(h.Hinstance)}
	default:
		return nil, fmt.Errorf("wgpu takes no %v surface", native.Platform)
	}
	instance := wgpu.CreateInstance(nil)
	surface := instance.CreateSurface(&from)
	if surface == nil || !surface.IsValid() {
		return nil, errors.New("wgpu made no surface")
	}
	return &target{instance, surface}, nil
}

// recovered makes an error of a panic: wgpu's, for a call it refused.
func recovered(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("wgpu: %v", r)
	}
}

// trail is the ink's two textures, each drawn to from the other, at half the surface's
// pixels, and the bind groups for each way round.
type trail struct {
	views      [2]*wgpu.TextureView
	draw, show [2]*wgpu.BindGroup // draw[i] draws to i from the other; show[i] shows i.
}

// render draws the world until quit.
func (t *target) render(native *mi.NativeSurface, w *world, quit <-chan struct{}) (err error) {
	defer t.instance.Release()
	defer t.surface.Release()
	defer recovered(&err)
	options := wgpu.RequestAdapterOptions{CompatibleSurface: t.surface}
	if runtime.GOOS == "windows" {
		// After fast resizes, NVIDIA's Vulkan presents to a child window of a XAML
		// window at 2 frames a second.
		options.BackendType = wgpu.BackendTypeD3D12
	}
	adapter, err := t.instance.RequestAdapter(&options)
	if err != nil {
		return err
	}
	defer adapter.Release()
	device, err := adapter.RequestDevice(nil)
	if err != nil {
		return err
	}
	defer device.Release()
	queue := device.GetQueue()
	defer queue.Release()

	// The shader gives linear colour: an sRGB format encodes it.
	formats := t.surface.GetCapabilities(adapter).Formats
	if len(formats) == 0 {
		return errors.New("the GPU can't present to this surface")
	}
	format := formats[0]
	for _, f := range formats {
		if f == wgpu.TextureFormatBGRA8UnormSrgb || f == wgpu.TextureFormatRGBA8UnormSrgb {
			format = f
			break
		}
	}
	module := device.CreateShaderModule(&wgpu.ShaderModuleDescriptor{WGSLSource: &wgpu.ShaderSourceWGSL{Code: sceneShader}})
	pipeline := func(fragment string, format wgpu.TextureFormat) *wgpu.RenderPipeline {
		return device.CreateRenderPipeline(&wgpu.RenderPipelineDescriptor{
			Label:  fragment,
			Vertex: wgpu.VertexState{Module: module, EntryPoint: "vs"},
			Fragment: &wgpu.FragmentState{
				Module: module, EntryPoint: fragment,
				Targets: []wgpu.ColorTargetState{{Format: format, WriteMask: wgpu.ColorWriteMaskAll}},
			},
			Primitive:   wgpu.PrimitiveState{Topology: wgpu.PrimitiveTopologyTriangleList},
			Multisample: wgpu.MultisampleState{Count: 1, Mask: 0xffffffff},
		})
	}
	inkPipeline, scenePipeline := pipeline("trail", inkFormat), pipeline("scene", format)
	var values [40]float32
	params := device.CreateBuffer(&wgpu.BufferDescriptor{Size: uint64(unsafe.Sizeof(values)), Usage: wgpu.BufferUsageUniform | wgpu.BufferUsageCopyDst})
	sampler := device.CreateSampler(&wgpu.SamplerDescriptor{MagFilter: wgpu.FilterModeLinear, MinFilter: wgpu.FilterModeLinear, MaxAnisotropy: 1})
	group := func(p *wgpu.RenderPipeline, ink *wgpu.TextureView) *wgpu.BindGroup {
		return device.CreateBindGroup(&wgpu.BindGroupDescriptor{Layout: p.GetBindGroupLayout(0), Entries: []wgpu.BindGroupEntry{
			{Binding: 0, Buffer: params, Size: wgpu.WholeSize}, {Binding: 1, TextureView: ink}, {Binding: 2, Sampler: sampler},
		}})
	}
	newTrail := func(size mi.SurfaceSize) (made trail) {
		for i := range made.views {
			made.views[i] = device.CreateTexture(&wgpu.TextureDescriptor{
				Size:      wgpu.Extent3D{Width: uint32(size.Width+1) / 2, Height: uint32(size.Height+1) / 2, DepthOrArrayLayers: 1},
				Dimension: wgpu.TextureDimension2D, Format: inkFormat, MipLevelCount: 1, SampleCount: 1,
				Usage: wgpu.TextureUsageRenderAttachment | wgpu.TextureUsageTextureBinding,
			}).CreateView(nil)
		}
		for i := range made.views {
			made.draw[i], made.show[i] = group(inkPipeline, made.views[1-i]), group(scenePipeline, made.views[i])
		}
		return made
	}
	pass := func(encoder *wgpu.CommandEncoder, to *wgpu.TextureView, p *wgpu.RenderPipeline, g *wgpu.BindGroup) {
		pass := encoder.BeginRenderPass(&wgpu.RenderPassDescriptor{ColorAttachments: []wgpu.RenderPassColorAttachment{
			{View: to, LoadOp: wgpu.LoadOpClear, StoreOp: wgpu.StoreOpStore, ClearValue: wgpu.Color{A: 1}},
		}})
		defer pass.Release()
		pass.SetPipeline(p)
		pass.SetBindGroup(0, g, nil)
		pass.Draw(3, 1, 0, 0)
		pass.End()
	}

	var ink trail
	var inked, configured mi.SurfaceSize
	newest := 0
	log := os.Getenv("GPU_SURFACE_LOG") != ""
	start := time.Now()
	last, since, frames := start, start, 0
	for {
		select {
		case <-quit:
			return nil
		default:
		}
		size := native.Size()
		if size.Width == 0 || size.Height == 0 {
			time.Sleep(frame)
			continue
		}
		if size != configured {
			t.surface.Configure(device, &wgpu.SurfaceConfiguration{
				Usage: wgpu.TextureUsageRenderAttachment, Format: format,
				Width: uint32(size.Width), Height: uint32(size.Height), PresentMode: wgpu.PresentModeFifo, DesiredMaximumFrameLatency: 2,
			})
			configured = size
		}
		if size != inked {
			ink, inked = newTrail(size), size
		}
		shown := t.surface.GetCurrentTexture()
		if s := shown.Status; s != wgpu.SurfaceGetCurrentTextureStatusSuccessOptimal && s != wgpu.SurfaceGetCurrentTextureStatusSuccessSuboptimal {
			// Hidden, or out of date: wait a frame, and configure again.
			if shown.Texture != nil {
				shown.Texture.Release()
			}
			configured = mi.SurfaceSize{}
			time.Sleep(frame)
			continue
		}
		now := time.Now()
		dt := min(now.Sub(last).Seconds(), 0.1) // A long pause doesn't jump the world on.
		last = now
		w.with(func() {
			w.step(dt)
			values = w.params(size, now.Sub(start).Seconds(), dt)
		})
		queue.WriteBuffer(params, 0, unsafe.Slice((*byte)(unsafe.Pointer(&values)), unsafe.Sizeof(values)))
		newest = 1 - newest
		view := shown.Texture.CreateView(nil)
		encoder := device.CreateCommandEncoder(nil)
		pass(encoder, ink.views[newest], inkPipeline, ink.draw[newest])
		pass(encoder, view, scenePipeline, ink.show[newest])
		commands := encoder.Finish(nil)
		queue.Submit(commands)
		t.surface.Present()
		commands.Release()
		encoder.Release()
		view.Release()
		shown.Texture.Release()
		w.with(func() { w.frames++ })
		if frames++; log && frames == 120 {
			fmt.Fprintf(os.Stderr, "%d × %d @%gx: %.1f frames a second\n", size.Width, size.Height, size.Scale, 120/time.Since(since).Seconds())
			frames, since = 0, time.Now()
		}
	}
}
