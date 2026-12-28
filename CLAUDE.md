# gomitsuami

Go bindings for mitsuami, on libmitsuami's C API (`mimi*`). The repositories it
works with:

- `../mitsuami`, branch `c-api`: the core and the C API, designed in
  `crates/mitsuami-ffi/DESIGN.md`.
- `../libmitsuami`: the C API as one shared library, with its registry and
  headers. Its lock says which mitsuami it holds.
- `../pymitsuami`, `../mitsuamia`: the Python and C# bindings. This project has
  their layers and rules.

Other sessions own those: work only in this one, and build libmitsuami from a
clone of it. A gap in the C API, or a fact the registry lacks, goes to
mitsuami-agent and libmitsuami-agent (ListAgents finds them) with the case and a
proposal. Don't guess and don't patch around it. List it in
`docs/ARCHITECTURE.md` §6 meanwhile.

## Layout

- `registry/*.xml`, `mimi/include/mitsuami/*.h`: copied from a libmitsuami build by
  `scripts/update-registry.sh`. Never edited here. `registry/registry.go`, by hand,
  embeds the registry for `mitsuami-gen`.
- `internal/registry`, `internal/generator`: the generator (`go run ./internal/gen`).
  `raw.go` writes package mimi, `api.go` the root's, `extensions.go` a package
  per extension that makes controls. `features.go` is methods by hand whose
  types are the registry's.
- `mimi/`: the raw layer. `mimi.go`, `loader.*` and `arena.go` are by hand.
- The root: package mitsuami. `*.gen.go` are generated; the rest is by hand.
- `mitsuamitest/`: for apps' tests, and this module's.
- `examples/showcase`: a module of its own, as it draws with wgpu. `go.work` has it run
  from the root by name (`./examples/showcase`), and `./...` leaves it out.
- `cmd/mitsuami-gen`: the raw layer of an extension that isn't libmitsuami's, for an
  app (`internal/generator/extension.go`). `internal/meter` is one, for the tests, and
  `extend.go` what a control on it needs.
- `cmd/mitsuami-bundle`: puts libmitsuami in the folder an app ships in.
- `scripts/lint.sh`: the formatters and linters, pinned there; `-fix` writes what it can.
  `internal/docfmt` is for the code in Markdown and doc comments.

## Rules

- Never edit `*.gen.*`: change the generator. What a type has comes from the
  registry's facts, never from names. How it's called is the vocabulary in
  `api.go`.
- After any change run `tests/run.sh`, and again with `CHECKS=0
  MITSUAMI_BACKEND=kirigami`. They can run at the same time. With a new libmitsuami
  also run everything on Wayland, on both toolkits (`tests/run-wayland.sh`). Never open
  windows on the desktop.
- Nothing unwinds into C: the app's code runs in `guarded` or `followed`. A new
  kind of callback gets a case in `TestPanics`.
- What C keeps is a `mimi.UserData`, never a Go pointer, and is let go where the
  API says it's the last. Structs C reads that point to others are an Arena's.
- This is a public library: it has no dependencies but the standard library's.
- macOS and Windows are the user's to test.
- Commits: imperative, plain subjects. Tags are signed. The
  user lets sessions commit and push to `main` directly (2026-12-26).
- Short, plain sentences that say why.
