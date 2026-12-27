#!/bin/sh
# Checks how everything written by hand is formatted, and lints it: Go, the code in
# Markdown and in doc comments, C and shell. It also checks that the generated files are
# fresh. tests/run.sh and the pre-commit hook run it.
#
#   scripts/lint.sh [-fix]
#
# -fix writes what can be fixed. Each tool is run at the version here, and nothing has to
# be installed but Go and uv: the module depends on none of them. The first run downloads
# and builds them, which takes a minute.
set -eu
cd "$(dirname "$0")/.."

golangci="go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0"
gofumpt="go run mvdan.cc/gofumpt@v0.12.0"
shfmt="go run mvdan.cc/sh/v3/cmd/shfmt@v3.15.0 -i 4"
shellcheck="go run github.com/wasilibs/go-shellcheck/cmd/shellcheck@v0.12.0"
clang_format="uvx clang-format@23.1.8"

case "${1:-}" in
"") fix= ;;
-fix) fix=1 ;;
*)
    echo "usage: $0 [-fix]" >&2
    exit 2
    ;;
esac

# The C and shell that Git knows, and new files. The rest of the C is generated, or
# libmitsuami's headers.
c="$(git ls-files --cached --others --exclude-standard '*.c' '*.h' ':!*.gen.*' ':!mimi/include')"
sh="$(git ls-files --cached --others --exclude-standard '*.sh')"

logs="$(mktemp -d)"
trap 'rm -rf "$logs"' EXIT
jobs=
failed=
# Runs a check beside the others, and keeps what it says.
check() {
    name="$1"
    shift
    ("$@" >"$logs/$name" 2>&1 || touch "$logs/$name.failed") &
    jobs="$jobs $name"
}

# The showcase is a module of its own.
lint() { (cd "$1" && $golangci run --allow-parallel-runners ${fix:+--fix} ./...); }

# (The tools' commands and the lists of files are split into words.)
# shellcheck disable=SC2086
{
    if [ -n "$fix" ]; then
        # One after the other, as some write the same files.
        go run ./internal/gen
        $golangci fmt ./...
        (cd examples/showcase && $golangci fmt ./...)
        go run ./internal/docfmt -go "$gofumpt" -sh "$shfmt"
        $shfmt -w $sh
        $clang_format -i $c
        lint . || failed=1
        lint examples/showcase || failed=1
        $shellcheck -x $sh || failed=1
        exit "${failed:-0}"
    fi
    check generated go run ./internal/gen -check
    check go lint .
    check showcase lint examples/showcase
    check docs go run ./internal/docfmt -check -go "$gofumpt" -sh "$shfmt"
    check shfmt $shfmt -d $sh
    check shellcheck $shellcheck -x $sh
    check c $clang_format --dry-run -Werror $c
}
wait

for name in $jobs; do
    if [ -e "$logs/$name.failed" ]; then
        echo "== $name" >&2
        cat "$logs/$name" >&2
        failed=1
    fi
done
if [ -n "$failed" ]; then
    echo "scripts/lint.sh -fix fixes what it can" >&2
    exit 1
fi
