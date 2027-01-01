#!/bin/sh
# Checks which caches tooling/ci/cache-prune.sh deletes, against a `gh`
# of the test's own that answers a fixed list and records each deletion.
set -eu

guard=tooling/ci/cache-prune.sh
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT INT TERM

a=aaaaaaaaaaaaaaaa
b=bbbbbbbbbbbbbbbb

# The list is newest first, as the script asks for it.
cat >"$dir/list" <<LIST
1 1000 go-root-$a-20270101-fresh
2 1000 go-bot-$a-20270101
3 1000 go-root-$b-20261231-fresh
4 1000 gradle-mobile-$a
5 1000 pnpm-lockfile-verified-Linux-x64-$a$a
6 1000 pnpm-lockfile-verified-Linux-x64-$b$b
7 1000 go-bot-$a-20261231
8 1000 go-root-cafe-20261231
9 1000 go-root-cafe-20261230
10 1000 gradle-mobile-$b
11 1000 go-bot-$b-20261231
LIST

cat >"$dir/gh" <<'GH'
#!/bin/sh
case "$*" in
*'-X DELETE'*) for last; do :; done; echo "${last##*/}" >>"$FAKE_DIR/deleted" ;;
*'ref=refs/heads/dev&sort=created_at&direction=desc'*)
	test -z "${FAKE_FAIL:-}" || exit 1
	cat "$FAKE_DIR/list"
	;;
*) echo "fake gh: a list not of dev's, newest first: $*" >&2; exit 1 ;;
esac
GH
chmod +x "$dir/gh"

run() { PATH="$dir:$PATH" FAKE_DIR="$dir" GITHUB_REPOSITORY=o/r "$guard"; }

fail() { echo "cache-prune-test: $1" >&2; exit 1; }

: >"$dir/deleted"
run >"$dir/out" || fail "the run failed"
got=$(tr '\n' ' ' <"$dir/deleted")
test "$got" = '3 7 10 11 ' || fail "deleted '$got', where the older caches are 3, 7, 10 and 11"

# A list that cannot be read deletes nothing and fails.
: >"$dir/deleted"
FAKE_FAIL=1 run >"$dir/out" 2>&1 && fail "a failed list passed"
test ! -s "$dir/deleted" || fail "a failed list deleted something"

echo 'cache-prune-test: 2 cases passed'
