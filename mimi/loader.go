package mimi

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// libraryCandidates is where Load looks, in order. Never the working
// directory: a library there may be anyone's.
func libraryCandidates() []string {
	major := CurrentAPIVersion.Major()
	var name string
	var beside []string
	switch runtime.GOOS {
	case "windows":
		name, beside = "mitsuami.dll", []string{"."}
	case "darwin":
		name = fmt.Sprintf("libmitsuami.%d.dylib", major)
		beside = []string{".", "../Frameworks", "../lib"}
	default:
		name, beside = fmt.Sprintf("libmitsuami.so.%d", major), []string{".", "../lib"}
	}
	var out []string
	if program, err := os.Executable(); err == nil {
		if target, err := filepath.EvalSymlinks(program); err == nil {
			program = target
		}
		for _, dir := range beside {
			path := filepath.Join(filepath.Dir(program), dir, name)
			if _, err := os.Stat(path); err == nil {
				out = append(out, path)
			}
		}
	}
	if runtime.GOOS != "darwin" {
		return append(out, name)
	}
	// macOS' dlopen looks in the working directory for a bare name: full
	// paths don't.
	dirs := filepath.SplitList(os.Getenv("DYLD_LIBRARY_PATH"))
	dirs = append(dirs, "/opt/homebrew/lib", "/usr/local/lib")
	for _, dir := range dirs {
		if filepath.IsAbs(dir) {
			out = append(out, filepath.Join(dir, name))
		}
	}
	return out
}
