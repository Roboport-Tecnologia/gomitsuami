// Package mimi is mitsuami's C API (mimi*), one to one, in Go's names:
// mimiCreateNode is [CreateNode], MimiNodeCreateInfo [NodeCreateInfo], and
// MIMI_NODE_KIND_BUTTON [NodeKindButton]. mitsuami-ffi's documentation and C
// examples carry over line by line. Most apps want package mitsuami instead,
// which stands on this one.
//
// The library, libmitsuami, is loaded as the app runs: [Load], which
// [CreateInstance] calls. Until then every function returns
// [ErrorFunctionUnsupported], as a function of an extension the instance
// didn't enable does.
//
// # Memory
//
// What a struct points to must be memory C may read: an [Arena] gives it,
// for strings, arrays and chained structs. The structs passed directly to a
// function may be Go's.
//
// # Threads
//
// Nearly every call is for the thread that made the instance, which on macOS
// must be the process's main one: lock it with runtime.LockOSThread in an
// init function. Those any thread may call say so.
//
// # Callbacks
//
// A Go function goes to C as a pair: the pointer for its type
// ([CallEventCallback]) and a userData for the function ([NewUserData]).
package mimi

// #cgo CFLAGS: -std=gnu11 -I${SRCDIR}/include
// #cgo linux freebsd netbsd openbsd LDFLAGS: -ldl
// #include <stdlib.h>
// #include "bridge.gen.h"
// #include "loader.h"
import "C"

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/cgo"
	"runtime/debug"
	"strings"
	"sync"
	"unsafe"

	// The headers, so that vendoring takes them.
	_ "github.com/Roboport-Tecnologia/gomitsuami/mimi/include/mitsuami"
)

// NullHandle is no handle.
const NullHandle = 0

// MakeVersion makes a [Version], as [ApplicationInfo.ApiVersion] takes.
func MakeVersion(major, minor uint16, patch uint32) Version {
	return Version(major)<<48 | Version(minor)<<32 | Version(patch)
}

// Major is a version's first number.
func (v Version) Major() uint16 { return uint16(v >> 48) }

// Minor is a version's second number.
func (v Version) Minor() uint16 { return uint16(v >> 32) }

// Patch is a version's third number.
func (v Version) Patch() uint32 { return uint32(v) }

func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major(), v.Minor(), v.Patch())
}

// Succeeded says whether a call succeeded: [Success], or a positive result
// with something to know.
func (r Result) Succeeded() bool { return r >= 0 }

// Failed says whether a call failed. It changed nothing then.
func (r Result) Failed() bool { return r < 0 }

func (r Result) String() string {
	var buffer [MaxResultStringSize]byte
	if ResultToString(r, &buffer) == Success {
		return GoString(&buffer[0])
	}
	return fmt.Sprintf("MimiResult(%d)", int32(r))
}

// FromBool is a bool for C.
func FromBool(b bool) Bool32 {
	if b {
		return True
	}
	return False
}

// Bool is whether it's true: any value but 0.
func (b Bool32) Bool() bool { return b != 0 }

// GoString copies a string the library gave; nil is "".
func GoString(s *byte) string { return C.GoString((*C.char)(unsafe.Pointer(s))) }

// GoStrings copies an array of strings the library gave.
func GoStrings(array **byte, count uint32) []string {
	if count == 0 {
		return nil
	}
	out := make([]string, count)
	for i, s := range unsafe.Slice(array, count) {
		out[i] = GoString(s)
	}
	return out
}

// ── The library ─────────────────────────────────────────────────────────────

var library struct {
	sync.Mutex
	loaded bool
	path   string
}

// Load loads libmitsuami, once: the file MITSUAMI_LIBRARY names if it's set,
// else a copy beside the program (or in its ../lib, or a macOS bundle's
// Frameworks), else the system's (libmitsuami.so.1, libmitsuami.1.dylib,
// mitsuami.dll). Any goroutine may call it.
func Load() error {
	library.Lock()
	defer library.Unlock()
	if library.loaded {
		return nil
	}
	named := os.Getenv("MITSUAMI_LIBRARY")
	if strings.ContainsRune(named, filepath.Separator) || strings.ContainsRune(named, '/') {
		// Windows looks for what the library needs beside it only by a full path.
		if full, err := filepath.Abs(named); err == nil {
			named = full
		}
	}
	candidates := []string{named}
	if named == "" {
		candidates = libraryCandidates()
	}
	var tried []string
	for _, path := range candidates {
		handle, err := openLibrary(path)
		if err != nil {
			tried = append(tried, err.Error())
			continue
		}
		C.go_load_library(handle)
		// One found by search may be another major's, or not the library.
		if v := GetApiVersion(); v.Major() != CurrentAPIVersion.Major() {
			tried = append(tried, fmt.Sprintf("%s: its API is %v, and these bindings' is %v", path, v, CurrentAPIVersion))
			continue
		}
		library.loaded, library.path = true, path
		return nil
	}
	C.go_forget_library()
	return errors.New("mitsuami: libmitsuami couldn't be loaded:\n\t" + strings.Join(tried, "\n\t"))
}

// LibraryPath is the file [Load] loaded, as it named it, or "".
func LibraryPath() string {
	library.Lock()
	defer library.Unlock()
	return library.path
}

func openLibrary(path string) (unsafe.Pointer, error) {
	c := C.CString(path)
	defer C.free(unsafe.Pointer(c))
	var message *C.char
	handle := C.go_open_library(c, &message)
	if handle == nil {
		defer C.free(unsafe.Pointer(message))
		return nil, errors.New(C.GoString(message))
	}
	return handle, nil
}

// CreateInstance starts the app: one instance per process. It loads the
// library if [Load] hasn't, and takes the functions of the extensions the
// create info enables. See [InstanceCreateInfo].
func CreateInstance(createInfo *InstanceCreateInfo, instance *Instance) Result {
	if err := Load(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ErrorRuntimeFailure
	}
	result := createInstance(createInfo, instance)
	if result.Failed() {
		return result
	}
	for _, name := range GoStrings(createInfo.EnabledExtensionNames, createInfo.EnabledExtensionCount) {
		bindExtension(*instance, name)
		if extensionCommands[name] == 0 {
			continue // Another author's: see BindExtension.
		}
		c := C.CString(name)
		C.go_load_extension(C.uintptr_t(*instance), c)
		C.free(unsafe.Pointer(c))
	}
	return result
}

// DestroyInstance ends the app and destroys what's left of it. Its
// extensions' functions are unsupported again: they were that instance's.
func DestroyInstance(instance Instance) Result {
	result := destroyInstance(instance)
	if !result.Failed() {
		C.go_forget_extensions()
		forgetExtensions()
	}
	return result
}

// bound is the extensions that packages beside this one have.
var bound struct {
	sync.Mutex
	extensions map[string][]boundExtension
}

type boundExtension struct {
	names     []string
	functions []uintptr
}

// BindExtension has [CreateInstance] find the functions of an extension this package
// doesn't have, by their C names, whenever an instance enables it, and put each in
// functions, at its name's place. They're 0 while no instance has them. What
// mitsuami-gen writes for an extension calls it as the program starts.
func BindExtension(name string, names []string, functions []uintptr) {
	if len(names) != len(functions) {
		panic("mimi: BindExtension takes a function for each name")
	}
	bound.Lock()
	defer bound.Unlock()
	if bound.extensions == nil {
		bound.extensions = map[string][]boundExtension{}
	}
	bound.extensions[name] = append(bound.extensions[name], boundExtension{names, functions})
}

func bindExtension(instance Instance, name string) {
	bound.Lock()
	defer bound.Unlock()
	for _, e := range bound.extensions[name] {
		for i, name := range e.names {
			c := C.CString(name)
			var function PFNVoidFunction
			if GetInstanceProcAddr(instance, (*byte)(unsafe.Pointer(c)), &function) == Success {
				e.functions[i] = uintptr(function)
			}
			C.free(unsafe.Pointer(c))
		}
	}
}

func forgetExtensions() {
	bound.Lock()
	defer bound.Unlock()
	for _, extensions := range bound.extensions {
		for _, e := range extensions {
			clear(e.functions)
		}
	}
}

// ── Callbacks ───────────────────────────────────────────────────────────────

// UserData is what C keeps for a Go function or value, and gives back. It's
// a number, not a pointer.
type UserData uintptr

// NewUserData keeps a value, usually a callback's function (an
// [EventCallback], a [DrawCallback]…), until [UserData.Delete]: do that when
// the API gives it back for the last time, such as a node's
// NODE_DESTROYED or a request's answer.
func NewUserData(value any) UserData { return UserData(cgo.NewHandle(value)) }

// Value is what it was made with.
func (u UserData) Value() any { return cgo.Handle(u).Value() }

// Delete lets the value go. C must not give it back again.
func (u UserData) Delete() { cgo.Handle(u).Delete() }

func userDataValue(u uintptr) any {
	if u == 0 {
		return nil
	}
	return UserData(u).Value()
}

// guard keeps a callback from unwinding into C, whose frames would be left
// half done: a panic nobody recovered in the callback ends the process, as
// Go's own do, even where a caller of the library's loop would recover it.
func guard() func() {
	return func() {
		if r := recover(); r != nil {
			callbackPanicked(r)
		}
	}
}

// CallbackValue is the value a callback's userData stands for (see [NewUserData]),
// or nil. It's for the callbacks mitsuami-gen writes.
func CallbackValue(userData uintptr) any { return userDataValue(userData) }

// EndCallback is deferred by a callback that C calls, so that a panic in it ends the
// process instead of unwinding into C. It's for those mitsuami-gen writes.
func EndCallback() {
	if r := recover(); r != nil {
		callbackPanicked(r)
	}
}

func callbackPanicked(r any) {
	fmt.Fprintf(os.Stderr, "panic: %v [in a mitsuami callback]\n\n%s", r, debug.Stack())
	os.Exit(2)
}

// ReadString reads a string by the API's two calls: for how large it is, then
// for it. call makes either with the buffer it's given.
func ReadString(call func(capacity uint32, count *uint32, buffer *byte) Result) (string, Result) {
	var count uint32
	if result := call(0, &count, nil); result.Failed() || count == 0 {
		return "", result
	}
	buffer := make([]byte, count)
	if result := call(count, &count, &buffer[0]); result.Failed() {
		return "", result
	}
	return GoString(&buffer[0]), Success
}
