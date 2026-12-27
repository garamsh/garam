#!/bin/sh
# Tests tooling/ci/lint-changed.sh over a throwaway repository of two
# modules, with a make that records what it was asked to lint. Run from
# the repository root.

set -eu

script=$(pwd)/tooling/ci/lint-changed.sh
test -x "$script" || { echo 'lint-changed-test: run from the repository root' >&2; exit 2; }

repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT
repo=$(cd "$repo" && pwd -P)

mkdir -p "$repo/lib/leaf/testdata" "$repo/lib/other" "$repo/lib/helper" "$repo/app/uses" "$repo/app/tested" "$repo/app/alone"
printf 'go 1.27\n\nuse (\n\t./lib\n\t./app\n)\n' >"$repo/go.work"
printf 'module example.com/lib\n\ngo 1.27\n' >"$repo/lib/go.mod"
printf 'module example.com/app\n\ngo 1.27\n' >"$repo/app/go.mod"
printf 'package leaf\n\nconst N = 1\n' >"$repo/lib/leaf/leaf.go"
printf 'x\n' >"$repo/lib/leaf/testdata/case.txt"
printf 'package other\n' >"$repo/lib/other/other.go"
printf 'package helper\n' >"$repo/lib/helper/helper.go"
printf 'package uses\n\nimport "example.com/lib/leaf"\n\nconst N = leaf.N\n' >"$repo/app/uses/uses.go"
printf 'package tested\n' >"$repo/app/tested/tested.go"
printf 'package tested_test\n\nimport _ "example.com/lib/helper"\n' >"$repo/app/tested/tested_test.go"
printf 'package alone\n' >"$repo/app/alone/alone.go"
printf '#!/bin/sh\necho "make $*"\n' >"$repo/fake-make"
chmod +x "$repo/fake-make"
printf 'fake-make\n' >"$repo/.gitignore"

git() { command git -C "$repo" -c user.name=test -c user.email=test@invalid "$@"; }
git init -q
git add -A
git commit -qm base

cases=0
failed=0

# expect <name> <line...>: runs the script over the change in the tree,
# requires the lines it asks make for to be exactly these, and restores
# the tree.
expect() {
	name=$1
	shift
	cases=$((cases + 1))
	got=$(cd "$repo" && LINT_BASE=HEAD MAKE="$repo/fake-make" "$script" 2>&1 | sed -n 's/^make --no-print-directory //p') || true
	want=$(for line; do printf '%s\n' "$line"; done)
	if test "$got" != "$want"; then
		echo "lint-changed-test: $name: wanted" >&2
		printf '%s\n' "$want" >&2
		echo 'got' >&2
		printf '%s\n' "$got" >&2
		failed=$((failed + 1))
	fi
	git reset -q --hard
	git clean -qfd
}

expect 'no change lints nothing'

echo '// more' >>"$repo/lib/leaf/leaf.go"
expect 'a package and what imports it' \
	'-C lib lint GO_SELECT=echo ./leaf' \
	'-C app lint GO_SELECT=echo ./uses'

echo '// more' >>"$repo/lib/helper/helper.go"
expect 'what only a test imports' \
	'-C lib lint GO_SELECT=echo ./helper' \
	'-C app lint GO_SELECT=echo ./tested'

echo 'y' >>"$repo/lib/leaf/testdata/case.txt"
expect 'testdata belongs to the package above it' \
	'-C lib lint GO_SELECT=echo ./leaf' \
	'-C app lint GO_SELECT=echo ./uses'

printf 'package alone\n\nconst M = 2\n' >"$repo/app/alone/more.go"
expect 'an untracked file' '-C app lint GO_SELECT=echo ./alone'

echo '// more' >>"$repo/app/go.mod"
expect 'a go.mod lints every package' '-C lib lint' '-C app lint'

printf 'lint:\n' >"$repo/app/Makefile"
expect 'a Makefile lints every package' '-C lib lint' '-C app lint'

rm "$repo/lib/leaf/leaf.go"
expect 'a deleted package lints its importers whole' '-C lib lint' '-C app lint'

printf '//go:build never\n\npackage tagged\n' >"$repo/app/tagged.go"
expect 'a file a build tag leaves out' '-C app lint'

test "$failed" -eq 0 || { echo "lint-changed-test: $failed of $cases cases failed" >&2; exit 1; }
echo "lint-changed-test: $cases cases passed"
