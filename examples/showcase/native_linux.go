package main

// #cgo LDFLAGS: -ldl
// #include <dlfcn.h>
// #include <stdint.h>
// #include <stdlib.h>
//
// // A function that takes integers and pointers takes each in a register of its
// // own, as wide as a pointer, on every 64-bit Linux Go runs on.
// static uintptr_t call(void* f, uintptr_t a, uintptr_t b, uintptr_t c) {
//   return ((uintptr_t (*)(uintptr_t, uintptr_t, uintptr_t))f)(a, b, c);
// }
// static void call_double(void* f, uintptr_t a, double b) {
//   ((void (*)(uintptr_t, double))f)(a, b);
// }
//
// // A switch that takes its state a second after it's flipped, as GNOME shows a
// // setting that takes time to apply: GtkSwitch's state-set handler holds the
// // state back, and a timeout lands it.
// static struct {
//   void* (*ref)(void*);
//   void (*unref)(void*);
//   unsigned (*timeout_add_once)(unsigned, void (*)(void*), void*);
//   void (*set_state)(void*, int);
// } g;
// struct landing { void* sw; int on; };
// static void land(void* data) {
//   struct landing* l = data;
//   g.set_state(l->sw, l->on);
//   g.unref(l->sw);
//   free(l);
// }
// static int state_set(void* sw, int on, void* data) {
//   struct landing* l = malloc(sizeof *l);
//   if (!l) return 0;
//   *l = (struct landing){g.ref(sw), on};
//   g.timeout_add_once(1000, land, l);
//   return 1;
// }
// static void delay_state(void* gtk, void* glib, void* gobject, uintptr_t sw) {
//   g.ref = dlsym(gobject, "g_object_ref");
//   g.unref = dlsym(gobject, "g_object_unref");
//   g.timeout_add_once = dlsym(glib, "g_timeout_add_once");
//   g.set_state = dlsym(gtk, "gtk_switch_set_state");
//   unsigned long (*connect)(void*, const char*, void*, void*, void*, int) =
//       dlsym(gobject, "g_signal_connect_data");
//   if (g.ref && g.unref && g.timeout_add_once && g.set_state && connect)
//     connect((void*)sw, "state-set", (void*)state_set, NULL, NULL, 0);
// }
import "C"

import (
	"fmt"
	"unsafe"
)

const (
	gtkLibrary   = "libgtk-4.so.1"
	adwLibrary   = "libadwaita-1.so.0"
	pangoLibrary = "libpango-1.0.so.0"
)

var libraries = map[string]unsafe.Pointer{}

// library is one mitsuami has loaded already.
func library(name string) unsafe.Pointer {
	if l, ok := libraries[name]; ok {
		return l
	}
	c := C.CString(name)
	defer C.free(unsafe.Pointer(c))
	l := C.dlopen(c, C.RTLD_NOW)
	if l == nil {
		panic(fmt.Sprintf("%s: %s", name, C.GoString(C.dlerror())))
	}
	libraries[name] = l
	return l
}

func function(from, name string) unsafe.Pointer {
	c := C.CString(name)
	defer C.free(unsafe.Pointer(c))
	f := C.dlsym(library(from), c)
	if f == nil {
		panic(from + " has no " + name)
	}
	return f
}

// callC calls a C function with up to three integers, bools, strings or objects,
// or an object and a float64.
func callC(from, name string, args ...any) uintptr {
	f := function(from, name)
	var words [3]C.uintptr_t
	for i, arg := range args {
		switch v := arg.(type) {
		case uintptr:
			words[i] = C.uintptr_t(v)
		case int:
			words[i] = C.uintptr_t(v)
		case bool:
			if v {
				words[i] = 1
			}
		case string:
			c := C.CString(v)
			defer C.free(unsafe.Pointer(c))
			words[i] = C.uintptr_t(uintptr(unsafe.Pointer(c)))
		case float64:
			C.call_double(f, words[0], C.double(v))
			return 0
		default:
			panic(fmt.Sprintf("%s: an argument is a %T", name, arg))
		}
	}
	return uintptr(C.call(f, words[0], words[1], words[2]))
}

var delayed = map[uintptr]bool{}

// delayState holds a switch's state back a second. A tweak runs again whenever its
// node's properties change: it's connected once.
func delayState(widget uintptr) {
	if name := "delayed"; !delayed[widget] {
		delayed[widget] = true
		callC(gtkLibrary, "gtk_widget_set_name", widget, name)
		C.delay_state(library(gtkLibrary), library("libglib-2.0.so.0"), library("libgobject-2.0.so.0"), C.uintptr_t(widget))
	}
}

func send(uintptr, string, int) {}
