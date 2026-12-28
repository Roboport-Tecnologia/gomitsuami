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

Work in progress: mitsuami's C API isn't released, and this module isn't either, so
both may still change. It's tested on Linux (GTK and Kirigami), macOS (AppKit) and Windows
(WinUI). It also runs on Win32, mitsuami's second and experimental Windows toolkit, where
trees and native views don't work yet.

## Getting started

There's no tagged version yet: this takes the newest commit.

```sh
go get github.com/Roboport-Tecnologia/gomitsuami@latest
```

An app loads libmitsuami as it runs, which has no releases yet either. Build it and
install it into a folder:

```sh
git clone https://github.com/Roboport-Tecnologia/libmitsuami
cd libmitsuami
cmake -S . -B build
cmake --build build
cmake --install build --prefix "$HOME/mitsuami"
```

[Its README](https://github.com/Roboport-Tecnologia/libmitsuami#getting-started) says what
that needs: Rust, a C compiler (Visual Studio's on Windows), and on Linux the development
files of GTK and of Qt with Kirigami. Then say where the library is, and run the app:

```sh
export MITSUAMI_LIBRARY="$HOME/mitsuami/lib/libmitsuami.so.1"
go run .
```

On macOS it's `lib/libmitsuami.1.dylib`, and on Windows `bin\mitsuami.dll`. An app that's
shipped has its own copy and needs no variable: see [Shipping an app](#shipping-an-app).

## Packages

| Package | For |
|---|---|
| `mitsuami` (the root) | Apps: a type per kind of control, with its properties and events. |
| `mimi` | The C API one to one, in Go's names. |
| `extras` | [mitsuami-extras](https://github.com/Roboport-Tecnologia/mitsuami-extras)' controls, from its plug-in. |
| `mitsuamitest` | Tests that drive an app as its user would. |

[`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) has the design and why.

In a checkout, `go run ./examples/showcase` shows every control and what it can do, with a GPU surface
drawn by wgpu, and `examples/counter` is the program above.

## Requirements

- Go 1.26, and a C compiler for cgo: on Windows MinGW-w64's gcc or llvm-mingw, as
  cgo can't use MSVC. Building needs no libmitsuami: the headers are here.
- macOS 12, the oldest Go 1.26 runs on. What Linux and Windows need is under
  [Shipping an app](#shipping-an-app).
- Running needs libmitsuami 1.x. The file `MITSUAMI_LIBRARY` names is taken, else
  a copy beside the program (or in its `../lib`, or a macOS bundle's
  `Frameworks`), else the system's.
- 64-bit targets only.

## Extensions of other libraries

mitsuami's C API can be extended by plug-ins that aren't libmitsuami's. `mitsuami-gen`
writes the raw layer of one, as package `mimi` has the rest, from the registry fragment
its author gives. In the app's module:

```sh
go run github.com/Roboport-Tecnologia/gomitsuami/cmd/mitsuami-gen mimi_acme_charts.xml charts
```

`charts/acmecharts.gen.go` then has its types, functions and callbacks. It needs none
of the extension's headers. Commit it; `-check` fails if it's stale. Enable the
extension by its name, in `App.Extensions`.

The app's own type for the extension's control goes on top:

```go
type Chart struct{ *mitsuami.DrawnView }

func NewChart(title string) *Chart {
	var c mimi.Arena
	defer c.Free()
	var node mimi.Node
	mitsuami.Check(charts.CreateChartACME(mitsuami.Instance(), &charts.ChartCreateInfoACME{
		Type: charts.TypeChartCreateInfoACME, Title: c.String(title),
	}, &node), "mimiCreateChartACME")
	return &Chart{mitsuami.Adopt(node).(*mitsuami.DrawnView)}
}
```

`OnEvent` hears its events, `Ask` makes its requests a `Request`, and `Guard` runs the
app's code in its callbacks. `internal/meter` is a small extension with all of them.

The plug-in is a library of its own. libmitsuami loads those in `mitsuami/extensions`
beside itself, which is where an app ships one, and in `MIMI_EXTENSION_PATH`'s folders.

## Shipping an app

`go build` makes the program and nothing else, so libmitsuami is to be put with it.
`mitsuami-bundle` does that, from a libmitsuami release or the folder one is installed
under, for the platform that library is for:

```sh
go build -o dist/myapp/bin/myapp .
go run github.com/Roboport-Tecnologia/gomitsuami/cmd/mitsuami-bundle \
    libmitsuami-1.0.0-linux-x86_64.tar.xz dist/myapp
```

| | The app's folder | The program, in it |
|---|---|---|
| Linux | `dist/myapp` | `bin/myapp` |
| macOS | `dist/MyApp.app` | `Contents/MacOS/myapp` |
| Windows | `dist\myapp` | `myapp.exe` |

It then runs from wherever it's put. It has the library, extras' plug-in
(`-extras=false` leaves it out) and the licences to ship with them.

libmitsuami has no releases to download yet. Its `packaging/release-linux.sh` makes
one for Linux; elsewhere, install it into a folder, as above, and give that. What else the user's
system needs:

- **Linux:** GTK 4.10 and libadwaita 1.4, or newer. It runs on Kirigami in a KDE session
  that has Kirigami 6.13 and Qt 6.8, or newer, and on GTK elsewhere. Don't ship a library
  built on your own system, which may not load on an older one. The program
  too needs a glibc as new as what it was built with asks for, as any that uses cgo
  does: build it on the oldest system you support.
- **macOS:** nothing. Sign after bundling, what's inside first: the plug-in, the
  library, then the app, with one identity. The bundle's `Info.plist` is yours.
- **Windows:** the Visual C++ runtime, and for WinUI Windows 11 24H2 or newer, with the
  Windows App Runtime 2.4 or newer. An app packaged as MSIX runs from Windows 10 1809.
  libmitsuami can also be built with `win32-fallback`, to run on Win32 where WinUI can't.
  That isn't the default: Win32 lacks some controls, and nothing says beforehand whether
  an app uses one. Choose it only for an app you've tested there.

## Developing

Build libmitsuami with both of Linux's toolkits, in a checkout of it:

```sh
cargo build --release -p libmitsuami -p libmitsuami-files -p mitsuami-extras-ffi \
    --no-default-features --features extras,gtk-kde
```

Then, here:

```sh
export MITSUAMI_LIBRARY=/path/to/libmitsuami/target/release/libmitsuami.so
tests/run.sh                                        # the checks, and the tests on GTK
CHECKS=0 MITSUAMI_BACKEND=kirigami tests/run.sh     # the tests on Kirigami
tests/run-wayland.sh                                # GPU surfaces, on a headless sway
tests/run-wayland.sh -p 1 ./... ./examples/showcase # everything, on Wayland
```

They open nothing on the desktop. The checks are `scripts/lint.sh`, which formats and
lints the Go, C and shell here, and the code in these documents and in doc comments.
`scripts/lint.sh -fix` writes what it can. It needs Go and [uv](https://docs.astral.sh/uv/)
installed, and runs each tool at a version it pins. `pre-commit install` has it run before
each commit.

To take a newer registry, from a libmitsuami build or install:

```sh
scripts/update-registry.sh "$(pkg-config --variable=registrydir mitsuami)"
```

## Other languages

[mitsuami](https://github.com/Roboport-Tecnologia/mitsuami) itself is for Rust.
[libmitsuami](https://github.com/Roboport-Tecnologia/libmitsuami) is for C and C++,
[pymitsuami](https://github.com/Roboport-Tecnologia/pymitsuami) for Python, and
[mitsuamia](https://github.com/Roboport-Tecnologia/mitsuamia) for C#.

## License

[MIT](LICENSE-MIT) or [Apache-2.0](LICENSE-APACHE), at your option.
