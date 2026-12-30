# shellcheck shell=sh
# Sourced by the test scripts: where the library's plug-ins are, and a private
# display, so nothing opens on the desktop.

# A build's plug-ins (libmitsuami_extras) sit beside its library, where an
# install puts them in mitsuami/extensions: the library looks there itself.
if [ -n "$MITSUAMI_LIBRARY" ] && [ -z "$MIMI_EXTENSION_PATH" ]; then
    built="$(dirname "$MITSUAMI_LIBRARY")"
    if ls "$built"/*mitsuami_extras* >/dev/null 2>&1; then
        export MIMI_EXTENSION_PATH="$built"
    fi
fi

if [ "$(uname -s)" = Linux ]; then
    # A runtime folder of its own, and Broadway's page on a socket in it, not a
    # port. A display's number is a socket in that folder: a daemon started on
    # one that's taken removes the first one's as it quits, and runs of this or
    # another project beside each other lost theirs.
    runtime="$(mktemp -d)"
    chmod 700 "$runtime"
    export XDG_RUNTIME_DIR="$runtime"
    gtk4-broadwayd --unixsocket "$runtime/http" :5 >"$runtime/log" 2>&1 &
    broadway=$!
    # shellcheck disable=SC2154 # The trap sets it.
    trap 'status=$?; kill $broadway 2>/dev/null || :; wait $broadway 2>/dev/null || :; rm -rf "$runtime"; exit $status' EXIT
    for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do
        [ -S "$runtime/broadway6.socket" ] && break
        sleep 0.1
    done
    [ -S "$runtime/broadway6.socket" ] || {
        cat "$runtime/log" >&2
        echo "gtk4-broadwayd didn't start" >&2
        exit 1
    }
    export GDK_BACKEND=broadway BROADWAY_DISPLAY=:5
    # The library has both toolkits and would choose Kirigami in a KDE
    # session: GTK, on this display, unless the run asks for another.
    export MITSUAMI_BACKEND="${MITSUAMI_BACKEND:-gtk}"
    # And the other can't start: a test that ran on the wrong one would pass.
    if [ "$MITSUAMI_BACKEND" = kirigami ]; then
        export QT_QPA_PLATFORM="${QT_QPA_PLATFORM:-offscreen}" BROADWAY_DISPLAY=:99
    else
        export QT_QPA_PLATFORM=none
    fi
    unset DISPLAY WAYLAND_DISPLAY
fi
