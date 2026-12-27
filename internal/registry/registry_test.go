package registry

import (
	"testing"

	files "github.com/Roboport-Tecnologia/gomitsuami/registry"
)

func TestLoad(t *testing.T) {
	r, err := Load(files.Files)
	if err != nil {
		t.Fatal(err)
	}
	if r.Version[0] != 1 {
		t.Errorf("API version %v", r.Version)
	}
	draw := r.FuncPointer("PFN_mimiDrawCallback")
	if draw == nil || len(draw.Params) != 4 || draw.Params[2].Type != "MimiExtent2Df" ||
		draw.Params[3].Pointers != 1 {
		t.Errorf("PFN_mimiDrawCallback: %+v", draw)
	}
	view := r.FuncPointer("PFN_mimiCreateGtkViewCallbackROP")
	if view == nil || view.Returns.Pointers != 1 || len(view.Params) != 1 {
		t.Errorf("PFN_mimiCreateGtkViewCallbackROP: %+v", view)
	}
	event := r.FuncPointer("PFN_mimiEventCallback")
	if event == nil || !event.Params[0].Const || event.Params[0].Pointers != 1 {
		t.Errorf("PFN_mimiEventCallback: %+v", event)
	}
	path := r.Struct("MimiPathElement")
	if path == nil || path.Members[1].Array != "3" {
		t.Errorf("MimiPathElement: %+v", path)
	}
	paths := r.Struct("MimiTrashInfo").Members[6]
	if paths.Name != "paths" || paths.Pointers != 2 || !paths.Const || paths.Counted() != "pathCount" {
		t.Errorf("MimiTrashInfo.paths: %+v", paths)
	}
}
