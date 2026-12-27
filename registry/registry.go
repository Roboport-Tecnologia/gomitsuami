// Package registry holds mitsuami's registry, as the libmitsuami these bindings are
// for has it: mimi.xml, and a fragment for each extension that comes with it.
package registry

import "embed"

// Files is the registry's files.
//
//go:embed *.xml
var Files embed.FS
