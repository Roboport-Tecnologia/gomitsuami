// Command gen writes both layers' generated files from registry/. Run it from
// the repository's root: go run ./internal/gen, or with -check to fail when a
// file is stale.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Roboport-Tecnologia/gomitsuami/internal/generator"
)

func main() {
	check := flag.Bool("check", false, "fail if a generated file is stale, and write nothing")
	flag.Parse()
	err := generator.Bindings(*check)
	if err == nil { // The tests' extension, as an app would have it.
		_, err = generator.Extension("internal/meter/testdata/mimi_xgo_meter.xml", "internal/meter", "", *check, "go run ./internal/gen")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}
