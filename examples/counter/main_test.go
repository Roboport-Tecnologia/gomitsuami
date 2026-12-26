package main

import (
	"testing"

	"github.com/Roboport-Tecnologia/gomitsuami/mitsuamitest"
)

func TestMain(m *testing.M) { mitsuamitest.Main(m) }

func TestCounts(t *testing.T) {
	mitsuamitest.Run(t, mitsuamitest.Options{}, build, func(ui *mitsuamitest.UI) {
		ui.Find(mitsuamitest.Text("Not clicked yet"))
		button := ui.Find(mitsuamitest.Text("Click me"))
		button.Activate()
		ui.Find(mitsuamitest.Text("Clicked 1 times"))
		button.Activate()
		ui.Find(mitsuamitest.Text("Clicked 2 times"))
	})
}
