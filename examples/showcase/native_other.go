//go:build !linux && !darwin

package main

const (
	gtkLibrary   = ""
	adwLibrary   = ""
	pangoLibrary = ""
)

func callC(string, string, ...any) uintptr { return 0 }
func delayState(uintptr)                   {}
func send(uintptr, string, int)            {}
