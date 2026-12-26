//go:build !darwin

package main

func ask(uintptr, string, int) uintptr { return 0 }
