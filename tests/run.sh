#!/bin/sh
# The bindings' tests: the generated files are fresh, the code is formatted
# and vetted, and the tests pass, on a private display.
#
#   MITSUAMI_LIBRARY=/path/to/libmitsuami.so tests/run.sh [go test's arguments]
#
# Without MITSUAMI_LIBRARY, the installed libmitsuami.so.1 is used. On Linux
# the library is libmitsuami's gtk-kde one. GTK is asked for;
# MITSUAMI_BACKEND=kirigami runs the tests on Kirigami, offscreen.
#
# CHECKS=0 leaves the checks of the code itself out: for a second run beside a
# first, as on another toolkit.
set -e
cd "$(dirname "$0")/.."
if [ "${CHECKS:-1}" != 0 ]; then
    go run ./internal/gen -check
    unformatted="$(gofmt -l .)"
    [ -z "$unformatted" ] || { echo "gofmt: $unformatted" >&2; exit 1; }
    go vet ./... ./examples/showcase
fi
. tests/display.sh
# The showcase is a module of its own, which ./... leaves out.
[ $# -gt 0 ] || set -- ./... ./examples/showcase
# One package at a time: each is an app on the one display.
go test -count=1 -p 1 -timeout 60s "$@"
