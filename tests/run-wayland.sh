#!/bin/sh
# The tests on a compositor, a private headless sway, for what Broadway can't
# show: GPU surfaces. Nothing opens on the desktop.
#
#   MITSUAMI_LIBRARY=/path/to/libmitsuami.so tests/run-wayland.sh [go test's arguments]
#
# Without arguments, the GPU surface tests, the showcase's rendering one too.
# Everything runs on it too, and finds what Broadway doesn't:
#
#   tests/run-wayland.sh -p 1 ./... ./examples/showcase
set -e
cd "$(dirname "$0")/.."
if [ -n "$MITSUAMI_LIBRARY" ] && [ -z "$MIMI_EXTENSION_PATH" ]; then
    built="$(dirname "$MITSUAMI_LIBRARY")"
    if ls "$built"/*mitsuami_extras* >/dev/null 2>&1; then
        export MIMI_EXTENSION_PATH="$built"
    fi
fi

# A runtime folder of its own, so its socket can't be another compositor's.
work="$(mktemp -d)"
chmod 700 "$work"
export XDG_RUNTIME_DIR="$work"
: >"$work/config"
unset DISPLAY WAYLAND_DISPLAY SWAYSOCK
WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1 sway -c "$work/config" >"$work/log" 2>&1 &
sway=$!
# shellcheck disable=SC2154 # The trap sets it.
trap 'status=$?; kill $sway 2>/dev/null || :; wait $sway 2>/dev/null || :; rm -rf "$work"; exit $status' EXIT
display=
for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do
    sleep 0.2
    for socket in "$work"/wayland-*; do
        case "$socket" in
        *.lock | *'*') ;;
        *) display="${socket##*/}" ;;
        esac
    done
    [ -n "$display" ] && break
done
[ -n "$display" ] || {
    cat "$work/log" >&2
    echo "headless sway didn't start" >&2
    exit 1
}
export WAYLAND_DISPLAY="$display" MITSUAMI_BACKEND="${MITSUAMI_BACKEND:-gtk}"
# The other toolkit can't start, as in tests/display.sh.
if [ "$MITSUAMI_BACKEND" = kirigami ]; then
    # (In a GNOME session Qt would load its GTK theme, which ends the process as it has no
    # display. The session here is sway's.)
    export QT_QPA_PLATFORM=wayland GDK_BACKEND=broadway BROADWAY_DISPLAY=:99 XDG_CURRENT_DESKTOP=sway
else
    export GDK_BACKEND=wayland QT_QPA_PLATFORM=none
fi
[ $# -gt 0 ] || set -- -run 'TestSurface|TestGPUSurfaceRenders' -v . ./examples/showcase
# As long as a loaded machine takes for all of it, the showcase on Kirigami most.
go test -count=1 -timeout 180s "$@"
