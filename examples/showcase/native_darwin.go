package main

// #cgo LDFLAGS: -lobjc
// #include <stdint.h>
// #include <stdlib.h>
//
// typedef struct objc_selector* SEL;
// extern void objc_msgSend(void);
// extern SEL sel_registerName(const char*);
//
// // Sends a setter with an integer, or an object's getter, if the object has it.
// static uintptr_t send_message(uintptr_t object, const char* name, long value) {
//   SEL selector = sel_registerName(name);
//   signed char responds = ((signed char (*)(uintptr_t, SEL, SEL))objc_msgSend)(
//       object, sel_registerName("respondsToSelector:"), selector);
//   if (!responds) return 0;
//   return ((uintptr_t (*)(uintptr_t, SEL, long))objc_msgSend)(object, selector, value);
// }
import "C"

import "unsafe"

const (
	gtkLibrary   = ""
	adwLibrary   = ""
	pangoLibrary = ""
)

// send sends an object a setter with an integer or a BOOL, if it has it.
func send(object uintptr, selector string, value int) { ask(object, selector, value) }

// ask sends an object a getter of an object, or 0 if it hasn't it.
func ask(object uintptr, selector string, value int) uintptr {
	if object == 0 {
		return 0
	}
	c := C.CString(selector)
	defer C.free(unsafe.Pointer(c))
	return uintptr(C.send_message(C.uintptr_t(object), c, C.long(value)))
}

func callC(string, string, ...any) uintptr { return 0 }
func delayState(uintptr)                   {}
