#!/bin/sh
# Copies mitsuami's registry and its ABI headers from a libmitsuami build or
# install into registry/ and mimi/include/mitsuami/, then regenerates the
# bindings.
#
#   scripts/update-registry.sh ../libmitsuami/target/release/share/mitsuami/registry
#   scripts/update-registry.sh "$(pkg-config --variable=registrydir mitsuami)"
#
# The headers are found beside the registry, in <prefix>/include/mitsuami/ for
# <prefix>/share/mitsuami/registry/, where a build and an install both put them.
set -e
from="${1:?usage: $0 <registry folder>}"
root="$(cd "$(dirname "$0")/.." && pwd)"
headers="$from/../../../include/mitsuami"
[ -f "$from/mimi.xml" ] || {
    echo "no mimi.xml in $from" >&2
    exit 1
}
[ -f "$headers/mitsuami.h" ] || {
    echo "no mitsuami.h in $headers" >&2
    exit 1
}
# Copied aside first: a failed copy leaves both as they were.
new="$(mktemp -d)"
trap 'rm -rf "$new"' EXIT
mkdir "$new/registry" "$new/include"
cp "$from"/mimi.xml "$from"/mimi_*.xml "$new/registry/"
# Only the ABI's headers: the helpers are libmitsuami's wrappers for C.
for h in "$headers"/mitsuami.h "$headers"/mitsuami_*.h; do
    case "$h" in *_helpers.h) continue ;; esac
    cp "$h" "$new/include/"
done
rm -f "$root"/registry/*.xml "$root"/mimi/include/mitsuami/*.h
cp "$new"/registry/*.xml "$root/registry/"
cp "$new"/include/*.h "$root/mimi/include/mitsuami/"
cd "$root"
go run ./internal/gen
