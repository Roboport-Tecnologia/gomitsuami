//go:build !linux

package main

import (
	"errors"

	mi "github.com/Roboport-Tecnologia/gomitsuami"
)

func render(*mi.NativeSurface, *scene, <-chan struct{}) error {
	return errors.New("This example renders on Wayland only: its input works here")
}
