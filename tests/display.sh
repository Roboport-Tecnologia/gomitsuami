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
    # Broadway serves its display over HTTP, without a password: only to
    # this machine. A display another run holds makes the daemon quit, so
    # the next one is tried.
    broadway=
    for n in 0 1 2 3 4 5 6 7 8; do
        display=:$((120 + ($$ + n) % 9))
        gtk4-broadwayd --address 127.0.0.1 "$display" >/dev/null 2>&1 &
        broadway=$!
        sleep 1
        kill -0 "$broadway" 2>/dev/null && break
        broadway=
    done
    [ -n "$broadway" ] || { echo "gtk4-broadwayd didn't start on :120 to :128" >&2; exit 1; }
    trap 'kill $broadway 2>/dev/null' EXIT
    export GDK_BACKEND=broadway BROADWAY_DISPLAY="$display"
    # The library has both toolkits and would choose Kirigami in a KDE
    # session: GTK, on this display, unless the run asks for another.
    export MITSUAMI_BACKEND="${MITSUAMI_BACKEND:-gtk}"
    export QT_QPA_PLATFORM="${QT_QPA_PLATFORM:-offscreen}"
    unset DISPLAY WAYLAND_DISPLAY
fi
