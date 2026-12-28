# Architecture

## 1. Layers

```
 Go app
 ─────────────────────────
 mitsuami       a type per kind of node, handlers, requests, the app's goroutine
 ─────────────────────────
 mimi           mimi*, one to one, in Go's names
 bridge.gen.c   a table of the library's functions, checked by the C compiler
 ─────────────────────────
 libmitsuami    the core, the platform's extensions, plug-ins
```

On libmitsuami, as the other bindings are: one core per process, extensions
through `mimiGetInstanceProcAddr`, and a registry to generate from.

## 2. The raw layer

**cgo, linking nothing.** The library is loaded as the app runs (`mimi.Load`), so
an app builds without it, and can ship it beside itself. `bridge.gen.c` includes
the header, holds a table of its `PFN_*`s and has a C function per command that
calls through it. A missing function gives `MIMI_ERROR_FUNCTION_UNSUPPORTED`, as
the library does for an extension that isn't enabled. An extension's functions
are taken as an instance enables it, and forgotten as it's destroyed.

Not purego: it would spare a C compiler, but nothing would check a signature or a
layout, and callbacks with structs by value depend on each platform's ABI.

**Go's own structs**, not cgo's, as cgo's types can't be used from another
package. The generator computes each layout. Go's compiler checks the Go struct
against it (`types.gen.go`'s end) and C's checks the header's (`bridge.gen.c`'s),
with every constant's value.

**What crosses the bridge:**

- A handle and a `void *` are `uintptr`. They're ids, the app's numbers and the
  platform's objects: in a Go pointer the garbage collector would trip on them.
- A struct by value goes by its address, so its C type stays in C.
- A pointer to what holds no pointers goes as `uint8_t *`. cgo checks what a
  `void *` argument is in for Go pointers, all of it, so `&s.count` would be
  refused for `s`'s other fields. `TestOutputBesidePointers` holds it.
- What a struct points to is C memory, from an `Arena`: calloc'd blocks, freed
  together. `runtime.Pinner` would do, but strings are copied for their NUL
  anyway.

**Callbacks** are a pair: a static C function per `PFN_*`, and a `userData` that
is a `cgo.Handle` to the Go function. Those without a userData (a plug-in's
`mimiExtensionMain`) have no Go side: writing plug-ins in Go isn't bound.

## 3. Package mitsuami

- **A type per kind** that embeds `NodeBase`, with the properties and events the
  registry gives the kind. A property is `Enabled()` and `SetEnabled(v)`. One the
  platform picks until it's set gives `(value, set)`.
- **`Node` is an interface with one method, `Base`**, so a type of the app's that
  embeds a control is a node too. That's how a control is made of others.
- **Setters, not options.** Go has no keyword arguments, and functional options
  for some 90 properties would be a second name for each. `With` sets a node up
  in place. A node's layout, which takes several fields at once nearly always, has
  a struct too: `Lay(node, Layout{Gap: SpacingMd})`, whose zero fields are left as
  they are.
- **Lengths are interfaces** (`Lengther`, `Edger`, `Tracker`), so
  `SetGap(SpacingMd)`, `SetPadding(Points(8))` and `SetGridColumns(Fr(1),
  MaxContent)` all read as they should, and a bare number doesn't compile: it
  would hide its unit.
- **Handlers add.** `OnClicked(f)` gives what takes `f` away. A property that has
  a node send an event (`enabledby`) is on while there's a handler, and isn't
  exposed.
- **A refused call panics**, with the messenger's words. The API's own design
  calls these programming mistakes, and an error from each of hundreds of setters
  would go unread. What a right program can meet gives an error.
- **A handler's panic** is recovered at the callback, the app ends, and `Run`
  panics with it and its stack. `App.OnPanic` takes it instead. A build or draw
  callback may not call `mimiRequestExit`, so ending is posted.
- **Lifetimes are explicit.** The tree owns its nodes, and a loose one lives until
  `Destroy`. pymitsuami destroys a loose node as its object is collected. Go
  could, by a weak table and a cleanup that posts, but when that runs is less
  sure than CPython's counts, and a closure keeps more alive than it looks to.
  The library warns about nodes left out as the app ends.
- **Rows are generic**: `ListView[T]`. An item is the same as another by `Key`,
  or by itself. T isn't `comparable`, as an item with a slice in it is common and
  has a key.
- **Menus follow state** by `Update` on an item or a submenu, called on a copy
  each time the menu is read. They're read again once a turn that had an event is
  over, and sent only if something changed: also after one no handler heard, as a
  menu may read what the user typed. Not at once, as what a handler destroyed is
  gone before its `OnDestroyed` handlers take away a menu that reads it. Python's items take a value or a
  function for each field: Go has no such union.

### 3.1 Extensions that aren't libmitsuami's

`cmd/mitsuami-gen` writes an app the raw layer of one, by the generator that writes
package mimi's (`internal/generator`), from the extension's fragment. It carries the
core's registry (`registry/registry.go` embeds it), so it runs from the app's module, at
the version the app uses. As in mitsuamia, it's the raw layer alone. An extension's
create call takes flags, paths and lists that only its author knows how to say in Go,
and extras' generated controls would refuse most of them.

- **No header.** cgo can't be told where another module's headers are, and the app
  would have to keep the extension's too. The file calls each function by the C ABI,
  through a pointer, and has C only for the structs that go by value.
- **Functions** are found by `mimi.BindExtension`, as an instance enables the extension,
  and forgotten as it ends, as mimi's own are.
- **Names** keep their tag (`CreateEditorBTV`), so two extensions fit in one package. The
  file's name has no underscore: Go takes `_windows` there for a constraint.
- `extend.go` is what a hand-written control needs of package mitsuami, by hand too.

`internal/meter` tests it with a plug-in in C, built by the test with cgo's compiler:
structs by value both ways, arrays, a callback, events, a request and an error of its
own. It passes on Linux and, run on 2026-12-27 at `9ae0015`, on macOS (arm64, by
mitsuami-mac-agent, libmitsuami `355f029`) and on WinUI and Win32 (by
mitsuami-windows-agent, libmitsuami `7988a1d`), where MinGW's plug-in works in MSVC's
library. On 2026-12-26 bemtvi's editor (`MIMI_BTV_editor`) ran on Linux from a module
apart, on GTK and Kirigami: its config, messages, Lua and exit.

## 4. Goroutines

- The main goroutine is locked to the main thread by an `init`, and `Run` gives it
  to the platform's loop. No other goroutine can be on that thread, so
  `mimiIsInstanceThread` tells the app's goroutine from others.
- `Post` and `Do` go through `mimiPostCallback`, not `mimiPostEvent`, whose event
  is the app's. Posted functions wait in a Go slice, so an app that ends leaks no
  handle.
- Requests and timers are heard by listeners of their own, not the app's
  callback.
- A `Request` can be made on any goroutine. `Then` is for the app's, `Wait(ctx)`
  for others. `Wait` on the app's would never return, so it panics.

## 5. Tests

`mitsuamitest` gives each test's app the main goroutine and the test its own, so
`t.Fatal` never unwinds a callback. Finding waits, so there are no sleeps.

Run on 2026-12-28 on Linux, with libmitsuami `bbdf479`: everything on GTK
(Broadway) and Kirigami (offscreen); on GTK also with `-race`, and with `GOGC=1`
and `GOEXPERIMENT=cgocheck2`; the GPU surface test on a headless sway, on both.

**The code itself** is checked by `scripts/lint.sh`, before the tests and each commit:

- gofumpt and golangci-lint (`.golangci.yml`), clang-format in Google's style as
  mitsuami's C is, shfmt and ShellCheck. The module depends on nothing, so they aren't
  its tools in `go.mod`: each is run at a version the script pins.
- gofumpt leaves the code in documents alone, so `internal/docfmt` gives it that: the Go
  and shell in Markdown, and the Go in doc comments. A whole program in a document must
  build.
- What's left out of the linters is what's wrong here by nature: gosec minds each
  `unsafe`, and exhaustive each switch on an event's type.

### 5.1 Windows and macOS

**Windows** works. Run on 2026-12-26 by mitsuami-windows-agent: `39f9119` with
libmitsuami `731ece9` (`win32-fallback`), Go 1.26.1 and MinGW-w64's gcc 13.2.0
(UCRT). cgo needs such a compiler and libmitsuami is MSVC's, but they never link:
the DLL is loaded as the app runs and called by the C ABI both share.

| Toolkit | Passed | Failed |
|---|---|---|
| WinUI | 31 | 0 |
| Win32 | 29 | 2 |

Two are counted as they passed since, run alone: `TestRequests` at `826aee8`, and
`TestSurface` at `e287089` with libmitsuami `52fd5e3`. What fails on Win32 are its own gaps (mitsuami's
`docs/ARCHITECTURE.md`, "Known gaps"). They stay failing, as in mitsuami's tests,
until they're filled:

- `TestTreeView`: Win32 has no tree yet.
- `TestPanics/native_view`: Win32 has no native views.

**macOS** works. Run on 2026-12-26 by mitsuami-mac-agent: `826aee8` with
libmitsuami `7f77f71`, Go 1.27.5 on arm64 and Xcode's command line tools. 30
passed and none failed; `TestSurface` passed since, at `4586f51`. AppKit needs the
process's main thread: `Run` has it by the `init` that locks it, and in tests
`mitsuamitest.Main` keeps the main goroutine there and runs each test's app on it.

**GPU surfaces** pass `TestSurface` on every toolkit. On WinUI one has no size
until a few milliseconds after it's ready, which the test waits for. On Win32 one
that was a window's whole content never heard its size, a bug of mitsuami's that
the test found (fixed in c-api `ce61b083`). The test only acquires a surface.
The showcase renders on one (§5.2).

On both, with libmitsuami built and `MITSUAMI_LIBRARY` its path, and
`MIMI_EXTENSION_PATH` the folder of its extras plug-in:

```sh
go vet ./... && go test -count=1 -p 1 -timeout 120s ./...
```

### 5.2 The showcase

`examples/showcase` is mitsuami's Rust showcase, its 48 pages, ported from
pymitsuami's. `TestEveryPageOpens` opens each and fails on any warning of the
library's; `TestEveryPageUsed` uses each control that's enabled once; `TestFlows`
goes through a few as a user does. Four pages have none to use so (Moving rows,
Menus, Shortcuts, Dragging files out), and are only opened, scrolled and left;
`TestFlows` has Menus. Each platform's option is there in full: mitsuami's
Qt and WinUI extensions set a property by name, and GTK and AppKit are called
through cgo, with nothing linked.

It changed the library: `Layout` and `Lay`, when menus are read, `Destroyed` as
soon as a node is gone, and menu bars' ids, which a window's shared with the app's.

The GPU page is Rust's (`examples/gpu-surface`), its shader as it is, drawn with wgpu on
every platform from a goroutine of its own. mitsuami names no renderer: what's bound is
the surface and its handles, which wgpu takes as they are, AppKit's view with the
`CAMetalLayer` it has. On Windows it asks for Direct3D 12, as Rust's does.

The showcase is a module of its own for that, as Rust's is a crate of its own: the
library depends on nothing. wgpu is `oliverbestmann/webgpu`, wgpu-native linked in, so
nothing is shipped beside it. `cogentcore/webgpu`, which it's a fork of, drops the status
of a hidden surface's frame, and the frame is null then.

The rendering has run on Wayland, on GTK and Kirigami, and at 60 frames a second at some
2160 × 1200 on macOS, WinUI and Win32 (2026-12-27). Those three logs have one size each:
no resize has been measured.

It passes on macOS, nothing skipped: run on 2026-12-27 by mitsuami-mac-agent, `9a74f99`
with libmitsuami `355f029`. The user looked at the GPU page there. Nobody has looked at
what AppKit's options do.

On Windows, run on 2026-12-27 by mitsuami-windows-agent, `9a74f99` with libmitsuami
`7988a1d`, nothing skipped: on WinUI all of its 6 tests and 101 subtests pass, and on
Win32 all but `TestFlows`' tree, one of §5.1's gaps. The library's tests, at `611c689`
with `355f029`, fail there on the others: `TestTreeView` and `TestPanics/native_view`.
The showcase found two
bugs of mitsuami's on WinUI, fixed since libmitsuami `7ec8914`: closing a window with a dialog
open on it crashed (c-api `73f79723`), and a number input's `SpinButtonPlacementMode`
was refused (`f712e4d2`).

A platform option that's refused fails its page's test. That says nothing of a
name Qt's objects haven't, which Qt takes as a new property, nor of AppKit's: one its
object doesn't respond to is skipped in silence (`native_darwin.go`). Win32 has no
options: Windows' are WinUI's.

### 5.3 Shipping

`cmd/mitsuami-bundle` puts a libmitsuami release where `mimi.Load` looks: Go has no
step of an install or a build that could. It's a command, not files in the module:
everyone would download every platform's library. It reads `.tar.xz` by the `xz` program, as Go's library can't and the module has
no dependencies. An archive can't write outside its folder nor have a file from
outside it shipped.

One command does every platform, as an install differs only in names and folders. It
goes by the library it finds, so a Linux app can be bundled on a Mac. In a macOS bundle
the plug-in is under `Contents/Frameworks` too, as the library looks for it beside
itself, and the licences are in `Contents/Resources`, where signing wants data.

**On Windows an app ships the WinUI library, without `win32-fallback`** (the user's
decision, 2026-12-27). Win32 lacks some of WinUI's controls, and there's no way to know
that an app uses none of them: with the fallback it would open on an older Windows and
fail there on one. An app that's been tested on Win32 may still choose it. When
`mitsuami-bundle` downloads releases, WinUI's is the one it takes.

`TestShipped` ships its own program with a real libmitsuami, moves the folder and runs
it: the library and extras must come from there. On macOS it's a bundle signed ad hoc,
which `codesign` checks. It needs `MITSUAMI_RELEASE`, a release or an install's folder.
It passed on 2026-12-28 on GTK and Kirigami, with a release made from libmitsuami
`bbdf479`, and before on WinUI and Win32 with `355f029`, installed by CMake (run by
mitsuami-windows-agent, at `d966f98`), and on macOS, installed by `make` (run by
mitsuami-mac-agent, at `44d22cc`). `TestPlatforms` checks every platform's layout on any
of them, with files that stand for the real ones. No app signed with a Developer ID or
notarized has been tried.

## 6. What the C API or the registry lacks

Nothing now.

`mimiPressKeyROP` refused a menu bar's shortcut on WinUI and AppKit, so a test couldn't
press one there: fixed in c-api `dd18b58c` (libmitsuami `355f029`).

The showcase found that `mimiGetVisibleRect` wasn't empty for a node on a tab not
chosen, a bug of the core's, and that `mimiGetNodeFrame` said its frame is from the
window's content, where it's from the parent: fixed in c-api `20b4a536`
(libmitsuami `25fd1ac`).

Found while writing these bindings, and added in mitsuami c-api
`7c85548a` (libmitsuami `89e94e4`): `mimiClickROP`, a single click on a box that
hears clicks, and which menu each `BUILDS_*` property builds (`target=`).

## 7. Left

- Embedded mode (`mimiPumpEvents`), for a host with a loop of its own. The raw
  layer has it.
- `mitsuami-bundle` downloading a release by a checksum kept here, once libmitsuami
  publishes them.
