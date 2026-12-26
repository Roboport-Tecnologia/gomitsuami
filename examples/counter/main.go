// Counter is a window with a button that counts its clicks. examples/rawcounter
// is the same on the C API.
package main

import (
	"fmt"
	"log"

	"github.com/Roboport-Tecnologia/gomitsuami"
)

func build() {
	clicks := 0
	label := mitsuami.NewText("Not clicked yet")
	button := mitsuami.NewButton("Click me")
	button.OnClicked(func() {
		clicks++
		label.SetText(fmt.Sprintf("Clicked %d times", clicks))
	})
	column := mitsuami.NewColumn(label, button)
	column.SetGap(mitsuami.SpacingMd)
	column.SetPadding(mitsuami.SpacingLg)
	mitsuami.NewWindowWith(mitsuami.WindowOptions{
		Title: "Counter",
		Size:  mitsuami.Size{Width: 320},
	}, column)
}

func main() {
	if err := mitsuami.Run(mitsuami.App{ID: "com.example.Counter", Name: "Counter"}, build); err != nil {
		log.Fatal(err)
	}
}
