#!/bin/sh
# Checks keys.sh over copies of it and of its keys. Every refusal is
# read beside the accepted control.
set -eu

here=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
fail() {
	echo "keys.sh test: $*" >&2
	exit 1
}

# fresh: a copy as the repository holds it.
fresh() {
	rm -rf "$work/copy" "$work/out"
	mkdir -p "$work/copy"
	cp -R "$here/keys.sh" "$here/keys" "$work/copy/"
}
run() { "$work/copy/keys.sh" "$work/out" >"$work/list" 2>/dev/null; }

fresh
run || fail 'the pinned keys were refused'
test "$(cat "$work/list")" = "$work/out/debian-13-archive.asc,$work/out/debian-13-security.asc" ||
	fail "apt is not given the pinned keys: $(cat "$work/list")"

fresh
cp "$work/copy/keys/debian-13-security.asc" "$work/copy/keys/debian-13-archive.asc"
! run || fail 'a file that holds another key passed'
fresh
cat "$work/copy/keys/debian-13-security.asc" >>"$work/copy/keys/debian-13-archive.asc"
! run || fail 'a file that holds a second key passed'
fresh
cp "$work/copy/keys/debian-13-archive.asc" "$work/copy/keys/other.asc"
! run || fail 'a key that is not pinned passed'
fresh
rm "$work/copy/keys/debian-13-security.asc"
! run || fail 'a build with a pinned key missing passed'
echo 'keys.sh: ok'
