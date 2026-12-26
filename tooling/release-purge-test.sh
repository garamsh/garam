#!/bin/sh
# Checks tooling/release-purge.sh against a stand-in curl on the PATH:
# which URLs it sends and in what order, that no request carries more
# than 30, that the index is in the last, and that the token is in no
# argument and no output. Each refusal is read beside the accepted
# control one edit away.
set -eu

root=$(pwd)
script=$root/tooling/release-purge.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

mkdir "$work/bin" "$work/dist"

# The stand-in curl logs its arguments, and copies the body and the
# config it was given, one pair per request.
cat >"$work/bin/curl" <<'STUB'
#!/bin/sh
echo "$*" >>"$STUB_DIR/args.log"
n=$(($(cat "$STUB_DIR/count" 2>/dev/null || echo 0) + 1))
echo "$n" >"$STUB_DIR/count"
while [ $# -gt 0 ]; do
	case $1 in
	--data) cp "${2#@}" "$STUB_DIR/body.$n"; shift ;;
	--config) cp "$2" "$STUB_DIR/conf.$n"; shift ;;
	esac
	shift
done
test -z "${STUB_FAIL:-}" || exit 22
STUB
chmod +x "$work/bin/curl"

cases=0
failed=0
fail() {
	echo "release-purge-test: $1" >&2
	failed=$((failed + 1))
}

# run <dist>: runs the script, leaving its status in $status.
run() {
	cases=$((cases + 1))
	rm -f "$work"/args.log "$work"/count "$work"/body.* "$work"/conf.*
	if env PATH="$work/bin:$PATH" STUB_DIR="$work" \
		RELEASES_PUBLIC=https://dl.test CLOUDFLARE_ZONE_ID=zone1 CLOUDFLARE_PURGE_TOKEN=tok-secret-1 \
		"$script" 0.1.0 "$1" >"$work/out" 2>&1; then
		status=0
	else
		status=$?
	fi
}

printf 'deb' >"$work/dist/garam_0.1.0_amd64.deb"
printf 'arch' >"$work/dist/garam-0.1.0-x86_64.pkg.tar.zst"

# Control: two files and the index, in one request, the index last.
run "$work/dist"
test "$status" -eq 0 || fail "the accepted release was refused"
test "$(cat "$work/count")" -eq 1 || fail "expected one request"
test "$(cat "$work/body.1")" = '{"files":["https://dl.test/garam/0.1.0/garam-0.1.0-x86_64.pkg.tar.zst","https://dl.test/garam/0.1.0/garam_0.1.0_amd64.deb","https://dl.test/garam/index.json"]}' ||
	fail "the body is not the files and then the index: $(cat "$work/body.1")"
grep -q 'zones/zone1/purge_cache' "$work/args.log" || fail "the zone was not used"
grep -q 'Authorization: Bearer tok-secret-1' "$work/conf.1" || fail "the token did not reach curl"
if grep -q 'tok-secret-1' "$work/args.log" "$work/out"; then fail "the token is in an argument or the output"; fi

# A pin directory adds the pin and its signature before the index.
cases=$((cases + 1))
rm -f "$work"/args.log "$work"/count "$work"/body.* "$work"/conf.*
env PATH="$work/bin:$PATH" STUB_DIR="$work" \
	RELEASES_PUBLIC=https://dl.test CLOUDFLARE_ZONE_ID=zone1 CLOUDFLARE_PURGE_TOKEN=tok-secret-1 \
	"$script" 0.1.0 "$work/dist" "$work/dist" >"$work/out" 2>&1 || fail "a release with a pin was refused"
test "$(cat "$work/body.1")" = '{"files":["https://dl.test/garam/0.1.0/garam-0.1.0-x86_64.pkg.tar.zst","https://dl.test/garam/0.1.0/garam_0.1.0_amd64.deb","https://dl.test/garam/browser/browser-pin.json","https://dl.test/garam/browser/browser-pin.json.sig","https://dl.test/garam/index.json"]}' ||
	fail "the body is not the files, the pin and then the index: $(cat "$work/body.1")"

# Sixty-one URLs: three requests of at most 30, the index alone in the last.
mkdir "$work/many"
i=0
while [ "$i" -lt 60 ]; do
	printf 'x' >"$work/many/file-$(printf '%02d' "$i").bin"
	i=$((i + 1))
done
run "$work/many"
test "$status" -eq 0 || fail "sixty files were refused"
test "$(cat "$work/count")" -eq 3 || fail "expected three requests"
for n in 1 2 3; do
	test "$(grep -o 'https' "$work/body.$n" | wc -l)" -le 30 || fail "request $n holds more than 30 URLs"
done
grep -q 'garam/index.json' "$work/body.3" || fail "the index is not in the last request"
if grep -q 'garam/index.json' "$work/body.1" "$work/body.2"; then fail "the index is before the last request"; fi
test "$(cat "$work"/body.* | grep -o 'https' | wc -l)" -eq 61 || fail "not every URL was sent once"

# Refusals, each sending nothing.
refused() {
	test "$status" -eq 0 || fail "$1: failed the run, not a warning"
	grep -q '^::warning::' "$work/out" || fail "$1: no warning"
	test ! -e "$work/count" || fail "$1: something was sent"
}
mkdir "$work/empty"
run "$work/empty"
refused "no file"
mkdir "$work/odd"
printf 'x' >"$work/odd/a\"b.deb"
run "$work/odd"
refused "a name that needs escaping"

cases=$((cases + 1))
rm -f "$work/count"
if ! env -u CLOUDFLARE_PURGE_TOKEN PATH="$work/bin:$PATH" STUB_DIR="$work" \
	RELEASES_PUBLIC=x CLOUDFLARE_ZONE_ID=x "$script" 0.1.0 "$work/dist" >"$work/out" 2>&1; then
	fail "an unset token failed the run"
fi
grep -q '^::warning::.*CLOUDFLARE_PURGE_TOKEN' "$work/out" || fail "an unset token gave no warning"
test ! -e "$work/count" || fail "an unset token still sent"

# A refused purge is a warning, every batch is tried, and no output holds the token.
cases=$((cases + 1))
rm -f "$work/count"
if ! env STUB_FAIL=1 PATH="$work/bin:$PATH" STUB_DIR="$work" \
	RELEASES_PUBLIC=https://dl.test CLOUDFLARE_ZONE_ID=zone1 CLOUDFLARE_PURGE_TOKEN=tok-secret-1 \
	"$script" 0.1.0 "$work/many" >"$work/out" 2>&1; then
	fail "a refused purge failed the run"
fi
grep -q '^::warning::' "$work/out" || fail "a refused purge gave no warning"
test "$(cat "$work/count")" -eq 3 || fail "a refused batch stopped the rest"
if grep -q 'tok-secret-1' "$work/out"; then fail "the token is in the output of a failure"; fi

# A list of addresses (ADR-0376): sent as listed, in order.
cases=$((cases + 1))
rm -f "$work"/args.log "$work"/count "$work"/body.* "$work"/conf.*
printf '%s\n' https://dl.test/garam/apt/dists/stable/InRelease https://dl.test/garam/arch/x86_64/garam.db >"$work/list"
env PATH="$work/bin:$PATH" STUB_DIR="$work" \
	RELEASES_PUBLIC=https://dl.test CLOUDFLARE_ZONE_ID=zone1 CLOUDFLARE_PURGE_TOKEN=tok-secret-1 \
	"$script" --urls "$work/list" >"$work/out" 2>&1 || fail "a list was refused"
test "$(cat "$work/body.1")" = '{"files":["https://dl.test/garam/apt/dists/stable/InRelease","https://dl.test/garam/arch/x86_64/garam.db"]}' ||
	fail "the body is not the list: $(cat "$work/body.1" 2>/dev/null)"
: >"$work/list"
rm -f "$work/count"
env PATH="$work/bin:$PATH" STUB_DIR="$work" \
	RELEASES_PUBLIC=https://dl.test CLOUDFLARE_ZONE_ID=zone1 CLOUDFLARE_PURGE_TOKEN=tok-secret-1 \
	"$script" --urls "$work/list" >"$work/out" 2>&1 || fail "an empty list failed the run"
test ! -e "$work/count" || fail "an empty list was sent"

test "$failed" -eq 0 || exit 1
echo "release-purge-test: $cases runs ok"
