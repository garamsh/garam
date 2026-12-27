#!/bin/sh
# Tests tooling/ci/warm.sh root over a throwaway table of modules, with
# a make that records what it was asked for. Run from the repository
# root.

set -eu

script=$(pwd)/tooling/ci/warm.sh
test -x "$script" || {
	echo 'warm-test: run from the repository root' >&2; exit 2
}

repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT

mkdir -p "$repo/tooling/ci" "$repo/bin" "$repo/gomod" "$repo/web" "$repo/phone"
printf '# modules\ngomod\nweb gomod\nphone\n' >"$repo/tooling/ci/modules"
: >"$repo/gomod/go.mod"
: >"$repo/web/package.json"
printf '#!/bin/sh\necho "make $*" >>"$LOG"\ntest "$*" != "${FAIL:-}"\n' >"$repo/bin/make"
chmod +x "$repo/bin/make"

warm() {
	: >"$repo/log"
	(cd "$repo" && PATH="$repo/bin:$PATH" LOG="$repo/log" "$script" root >/dev/null 2>&1)
}

fail() {
	echo "warm-test: $1" >&2
	exit 1
}

warm || fail 'a warm whose commands all succeed failed'
got=$(head -n 1 "$repo/log")
test "$got" = 'make ci MODULES=gomod web' ||
	fail "wanted the modules with a go.mod or a package.json, got: $got"

if FAIL=package warm; then fail 'a command failed and the warm succeeded, which would save its cache'; fi
test "$(grep -c '' "$repo/log")" -eq 3 || fail 'the warm stopped at a failed command'

echo 'warm-test: 2 cases passed'
