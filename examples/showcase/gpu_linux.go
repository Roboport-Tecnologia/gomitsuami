package main

// #include <dlfcn.h>
// #include <stdint.h>
// #include <stdlib.h>
//
// // What it takes of EGL and OpenGL ES 2, whose ABI is fixed: declared here, and
// // loaded as it runs, so that building the example needs neither.
// typedef struct {
//   void* (*GetDisplay)(void*);
//   unsigned (*Initialize)(void*, int*, int*);
//   unsigned (*BindAPI)(unsigned);
//   unsigned (*ChooseConfig)(void*, const int*, void**, int, int*);
//   void* (*CreateContext)(void*, void*, void*, const int*);
//   void* (*CreateWindowSurface)(void*, void*, void*, const int*);
//   unsigned (*MakeCurrent)(void*, void*, void*, void*);
//   unsigned (*SwapInterval)(void*, int);
//   unsigned (*SwapBuffers)(void*, void*);
//   unsigned (*DestroySurface)(void*, void*);
//   unsigned (*DestroyContext)(void*, void*);
//   int (*GetError)(void);
//   void* (*window_create)(void*, int, int);
//   void (*window_resize)(void*, int, int, int, int);
//   void (*window_destroy)(void*);
//   unsigned (*CreateShader)(unsigned);
//   void (*ShaderSource)(unsigned, int, const char* const*, const int*);
//   void (*CompileShader)(unsigned);
//   void (*GetShaderiv)(unsigned, unsigned, int*);
//   void (*GetShaderInfoLog)(unsigned, int, int*, char*);
//   unsigned (*CreateProgram)(void);
//   void (*AttachShader)(unsigned, unsigned);
//   void (*LinkProgram)(unsigned);
//   void (*UseProgram)(unsigned);
//   int (*GetUniformLocation)(unsigned, const char*);
//   void (*Uniform4f)(int, float, float, float, float);
//   void (*Viewport)(int, int, int, int);
//   void (*DrawArrays)(unsigned, int, int);
//   void (*VertexAttribPointer)(unsigned, int, unsigned, unsigned char, int, const void*);
//   void (*EnableVertexAttribArray)(unsigned);
// } gl_t;
// static gl_t gl;
// static void *egl_lib, *way_lib, *gles_lib;
//
// // Gives what's missing, or NULL.
// static const char* load(void) {
//   if (!(egl_lib = dlopen("libEGL.so.1", RTLD_NOW))) return "libEGL.so.1";
//   if (!(way_lib = dlopen("libwayland-egl.so.1", RTLD_NOW))) return "libwayland-egl.so.1";
//   if (!(gles_lib = dlopen("libGLESv2.so.2", RTLD_NOW))) return "libGLESv2.so.2";
// #define TAKE(lib, prefix, name) \
//   if (!(*(void**)&gl.name = dlsym(lib, prefix #name))) return prefix #name;
//   TAKE(egl_lib, "egl", GetDisplay) TAKE(egl_lib, "egl", Initialize) TAKE(egl_lib, "egl", BindAPI)
//   TAKE(egl_lib, "egl", ChooseConfig) TAKE(egl_lib, "egl", CreateContext)
//   TAKE(egl_lib, "egl", CreateWindowSurface) TAKE(egl_lib, "egl", MakeCurrent)
//   TAKE(egl_lib, "egl", SwapInterval) TAKE(egl_lib, "egl", SwapBuffers)
//   TAKE(egl_lib, "egl", DestroySurface) TAKE(egl_lib, "egl", DestroyContext) TAKE(egl_lib, "egl", GetError)
//   TAKE(way_lib, "wl_egl_", window_create) TAKE(way_lib, "wl_egl_", window_resize)
//   TAKE(way_lib, "wl_egl_", window_destroy)
//   TAKE(gles_lib, "gl", CreateShader) TAKE(gles_lib, "gl", ShaderSource) TAKE(gles_lib, "gl", CompileShader)
//   TAKE(gles_lib, "gl", GetShaderiv) TAKE(gles_lib, "gl", GetShaderInfoLog) TAKE(gles_lib, "gl", CreateProgram)
//   TAKE(gles_lib, "gl", AttachShader) TAKE(gles_lib, "gl", LinkProgram) TAKE(gles_lib, "gl", UseProgram)
//   TAKE(gles_lib, "gl", GetUniformLocation) TAKE(gles_lib, "gl", Uniform4f) TAKE(gles_lib, "gl", Viewport)
//   TAKE(gles_lib, "gl", DrawArrays) TAKE(gles_lib, "gl", VertexAttribPointer)
//   TAKE(gles_lib, "gl", EnableVertexAttribArray)
//   return NULL;
// }
//
// static int egl_error(void) { return gl.GetError(); }
//
// typedef struct { void *display, *context, *surface, *window; int place, turn; } target;
//
// static unsigned compile(unsigned kind, const char* source, char* log, int size) {
//   unsigned shader = gl.CreateShader(kind);
//   int ok = 0;
//   gl.ShaderSource(shader, 1, &source, NULL);
//   gl.CompileShader(shader);
//   gl.GetShaderiv(shader, 0x8B81 /* COMPILE_STATUS */, &ok);
//   if (ok) return shader;
//   gl.GetShaderInfoLog(shader, size, NULL, log);
//   return 0;
// }
//
// // Gives the step that failed, or NULL.
// static const char* start(target* t, uintptr_t wl_display, uintptr_t wl_surface, int width, int height,
//                          const char* fragment, char* log, int size) {
//   static const int config_wants[] = {0x3033, 0x0004 /* SURFACE_TYPE: WINDOW */, 0x3040, 0x0004 /* RENDERABLE: ES2 */,
//                                      0x3024, 8, 0x3023, 8, 0x3022, 8, 0x3038};
//   static const int context_wants[] = {0x3098, 2, 0x3038};
//   void* config = NULL;
//   int count = 0;
//   if (!(t->display = gl.GetDisplay((void*)wl_display))) return "eglGetDisplay";
//   if (!gl.Initialize(t->display, NULL, NULL)) return "eglInitialize";
//   gl.BindAPI(0x30A0 /* OPENGL_ES_API */);
//   if (!gl.ChooseConfig(t->display, config_wants, &config, 1, &count) || !count) return "eglChooseConfig";
//   if (!(t->context = gl.CreateContext(t->display, config, NULL, context_wants))) return "eglCreateContext";
//   if (!(t->window = gl.window_create((void*)wl_surface, width, height))) return "wl_egl_window_create";
//   if (!(t->surface = gl.CreateWindowSurface(t->display, config, t->window, NULL))) return "eglCreateWindowSurface";
//   if (!gl.MakeCurrent(t->display, t->surface, t->surface, t->context)) return "eglMakeCurrent";
//   // It paces itself: a hidden surface's frames never come, and a swap that
//   // waits for one would hold up the page's end.
//   gl.SwapInterval(t->display, 0);
//   unsigned vertex = compile(0x8B31, "attribute vec2 at; void main() { gl_Position = vec4(at, 0.0, 1.0); }", log, size);
//   unsigned shade = compile(0x8B30, fragment, log, size);
//   if (!vertex || !shade) return "the shader";
//   unsigned program = gl.CreateProgram();
//   gl.AttachShader(program, vertex);
//   gl.AttachShader(program, shade);
//   gl.LinkProgram(program);
//   gl.UseProgram(program);
//   t->place = gl.GetUniformLocation(program, "place");
//   t->turn = gl.GetUniformLocation(program, "turn");
//   static const float corners[] = {-1, -1, 3, -1, -1, 3};
//   gl.VertexAttribPointer(0, 2, 0x1406, 0, 0, corners);
//   gl.EnableVertexAttribArray(0);
//   return NULL;
// }
//
// static int frame(target* t, int width, int height, float time, float yaw, float pitch, float glow) {
//   gl.window_resize(t->window, width, height, 0, 0);
//   gl.Viewport(0, 0, width, height);
//   gl.Uniform4f(t->place, width, height, time, glow);
//   gl.Uniform4f(t->turn, yaw, pitch, 0, 0);
//   gl.DrawArrays(4, 0, 3);
//   return gl.SwapBuffers(t->display, t->surface);
// }
//
// static void finish(target* t) {
//   if (t->display) gl.MakeCurrent(t->display, NULL, NULL, NULL);
//   if (t->surface) gl.DestroySurface(t->display, t->surface);
//   if (t->window) gl.window_destroy(t->window);
//   if (t->context) gl.DestroyContext(t->display, t->context);
// }
import "C"

import (
	_ "embed"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

//go:embed cube.frag
var cubeShader string

var loadGL = sync.OnceValue(func() error {
	if missing := C.load(); missing != nil {
		return fmt.Errorf("this example needs %s", C.GoString(missing))
	}
	return nil
})

// render draws the scene until quit. An OpenGL context is a thread's, so it keeps
// its own.
func render(native *mi.NativeSurface, s *scene, quit <-chan struct{}) error {
	handles, ok := native.Handles.(mi.WaylandSurface)
	if !ok {
		return fmt.Errorf("this example renders on Wayland only, and this is %v: its input works here", native.Platform)
	}
	if err := loadGL(); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	source := C.CString(cubeShader)
	defer C.free(unsafe.Pointer(source))
	var t C.target
	defer func() { C.finish(&t) }()
	started, begun, last := false, time.Now(), time.Now()
	pace := time.NewTicker(time.Second / 60)
	defer pace.Stop()
	for {
		select {
		case <-quit:
			return nil
		case <-pace.C:
		}
		size := native.Size()
		if size.Width == 0 || size.Height == 0 {
			continue // Not laid out yet, or not shown.
		}
		if !started {
			var log [512]C.char
			if failed := C.start(&t, C.uintptr_t(handles.Display), C.uintptr_t(handles.Surface),
				C.int(size.Width), C.int(size.Height), source, &log[0], C.int(len(log))); failed != nil {
				return fmt.Errorf("%s failed: EGL error %#x %s", C.GoString(failed), int(C.egl_error()), C.GoString(&log[0]))
			}
			started = true
		}
		now := time.Now()
		yaw, pitch, glow := s.step(min(now.Sub(last).Seconds(), 0.1))
		last = now
		if C.frame(&t, C.int(size.Width), C.int(size.Height), C.float(now.Sub(begun).Seconds()), C.float(yaw), C.float(pitch), C.float(glow)) == 0 {
			return errors.New("eglSwapBuffers failed")
		}
	}
}
