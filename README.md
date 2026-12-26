# mitsuami for Go

Go apps on every desktop platform with each platform's own controls: GTK 4 or
Kirigami on Linux, AppKit on macOS, WinUI 3 on Windows. These are the Go bindings
for [mitsuami](https://github.com/Roboport-Tecnologia/mitsuami), on libmitsuami,
its C API as one shared library.

```go
package main

import (
	"fmt"
	"log"

	"github.com/Roboport-Tecnologia/gomitsuami"
)

func main() {
	err := mitsuami.Run(mitsuami.App{ID: "com.example.Counter", Name: "Counter"}, func() {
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
		mitsuami.NewWindow("Counter", column)
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

Work in progress: mitsuami's C API isn't released, and this module isn't either.
It's tested on Linux (GTK and Kirigami), macOS (AppKit) and Windows (WinUI). On
Win32, which lacks a few controls, trees and native views don't work yet.

## Packages

| Package | For |
|---|---|
| `mitsuami` (the root) | Apps: a type per kind of control, with its properties and events. |
| `mimi` | The C API one to one, in Go's names. |
| `extras` | mitsuami-extras' controls, from its plug-in. |
| `mitsuamitest` | Tests that drive an app as its user would. |

`docs/ARCHITECTURE.md` has the design and why.

`go run ./examples/showcase` shows every control and what it can do, and
`examples/counter` is the program above.

## Requirements

- Go 1.26, and a C compiler for cgo: on Windows MinGW-w64's gcc or llvm-mingw, as
  cgo can't use MSVC. Building needs no libmitsuami: the headers
  are here.
- Running needs libmitsuami 1.x. The file `MITSUAMI_LIBRARY` names is taken, else
  a copy beside the program (or in its `../lib`, or a macOS bundle's
  `Frameworks`), else the system's.
- 64-bit targets only.

## Shipping an app

`go build` makes the program and nothing else, so libmitsuami is to be put beside it.
On Linux, `mitsuami-bundle` does that, from a libmitsuami release or its folder:

```sh
go build -o dist/myapp/bin/myapp .
go run github.com/Roboport-Tecnologia/gomitsuami/cmd/mitsuami-bundle \
    libmitsuami-1.0.0-linux-x86_64.tar.xz dist/myapp
```

`dist/myapp` then runs from wherever it's put. It has the library and extras' plug-in
in `lib/`, and in `share/licenses/mitsuami/` the licences to ship with them.
`-extras=false` leaves the plug-in out.

- libmitsuami has no releases to download yet: its `packaging/release-linux.sh`
  makes one. Don't ship a library built on your own system, which may not load on an
  older one.
- GTK 4 and libadwaita, or Qt 6.8 or newer with Kirigami, are the user's system's.
- The program itself needs a glibc as new as what it was built with asks for, as any
  that uses cgo does: build it on the oldest system you support.

For macOS and Windows there's no such command yet: put the library where
Requirements says.

## Developing

Build libmitsuami with both of Linux's toolkits, in a checkout of it:

```sh
cargo build --release -p libmitsuami -p libmitsuami-files -p mitsuami-extras-ffi \
    --no-default-features --features extras,gtk-kde
```

Then, here:

```sh
export MITSUAMI_LIBRARY=/path/to/libmitsuami/target/release/libmitsuami.so
tests/run.sh                                     # the checks, and the tests on GTK
CHECKS=0 MITSUAMI_BACKEND=kirigami tests/run.sh  # the tests on Kirigami
tests/run-wayland.sh                             # GPU surfaces, on a headless sway
```

They open nothing on the desktop. To take a newer registry, from a libmitsuami
build or install:

```sh
scripts/update-registry.sh "$(pkg-config --variable=registrydir mitsuami)"
```

## License

MIT or Apache-2.0, at your option.
