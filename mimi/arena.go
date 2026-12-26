package mimi

// #include <stdlib.h>
import "C"

import (
	"strings"
	"unsafe"
)

// Arena gives memory C may read and Go may write, until [Arena.Free]: for a
// call's strings and arrays, and the structs they're in. The zero Arena is
// ready to use. It's for one goroutine at a time.
type Arena struct {
	blocks []unsafe.Pointer
	free   []byte // What's left of the last block.
}

const arenaBlock = 4096

func (a *Arena) alloc(size uintptr) unsafe.Pointer {
	size = (size + 15) &^ 15
	if size == 0 {
		size = 16
	}
	if size > uintptr(len(a.free)) {
		block := max(size, arenaBlock)
		p := C.calloc(1, C.size_t(block)) // It never gives nil: cgo panics first.
		a.blocks = append(a.blocks, p)
		if size == block {
			return p
		}
		a.free = unsafe.Slice((*byte)(p), block)
	}
	p := unsafe.Pointer(&a.free[0])
	a.free = a.free[size:]
	return p
}

// Free frees all it gave.
func (a *Arena) Free() {
	for _, p := range a.blocks {
		C.free(p)
	}
	a.blocks, a.free = nil, nil
}

// String copies a string for C. What follows a NUL in it is lost, as C
// strings end there: refuse one in a path or a URL before, or it names something
// else.
func (a *Arena) String(s string) *byte {
	if i := strings.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	p := (*byte)(a.alloc(uintptr(len(s)) + 1))
	copy(unsafe.Slice(p, len(s)), s)
	return p
}

// Strings copies strings for C, as an array of them: nil for none.
func (a *Arena) Strings(list []string) **byte {
	if len(list) == 0 {
		return nil
	}
	array := make([]*byte, len(list))
	for i, s := range list {
		array[i] = a.String(s)
	}
	return Array(a, array)
}

// New copies a value for C, such as a struct to chain on another's Next.
func New[T any](a *Arena, value T) *T {
	p := (*T)(a.alloc(unsafe.Sizeof(value)))
	*p = value
	return p
}

// Array copies a slice for C: nil for an empty one.
func Array[T any](a *Arena, values []T) *T {
	if len(values) == 0 {
		return nil
	}
	p := (*T)(a.alloc(unsafe.Sizeof(values[0]) * uintptr(len(values))))
	copy(unsafe.Slice(p, len(values)), values)
	return p
}
