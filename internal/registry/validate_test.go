package registry

import (
	"testing"

	files "github.com/Roboport-Tecnologia/gomitsuami/registry"
)

// The core's own passes what a fragment must.
func TestValidate(t *testing.T) {
	r, err := Load(files.Files)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.validate(); err != nil {
		t.Error(err)
	}
}
