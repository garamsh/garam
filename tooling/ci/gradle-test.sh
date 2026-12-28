#!/bin/sh
# Tests tooling/ci/retry-refused.sh and gradle-fetched.sh, and that the
# phone app's Android builds go through the first and the signing
# workflow reads no cache. Run from the repository root.

set -eu

root=$(pwd)
retry=$root/tooling/ci/retry-refused.sh
test -x "$retry" || {
	echo 'gradle-test: run from the repository root' >&2; exit 2
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

fail() {
	echo "gradle-test: $1" >&2
	exit 1
}

# A command that prints $SAY and fails for its first $FAILS runs.
cat >"$tmp/build" <<'END'
#!/bin/sh
echo run >>"$RUNS"
test "$(grep -c '' "$RUNS")" -gt "$FAILS" && exit 0
echo "$SAY"
exit 7
END
chmod +x "$tmp/build"

# attempt <fails> <line>: sets `code` and `runs`.
attempt() {
	: >"$tmp/runs"
	code=0
	RUNS="$tmp/runs" FAILS=$1 SAY=$2 RETRY_REFUSED_WAITS='0 0' \
		"$retry" "$tmp/build" >/dev/null 2>&1 || code=$?
	runs=$(grep -c '' "$tmp/runs")
}

for refusal in \
	'> Received status code 429 from server: Too Many Requests' \
	'> Received status code 403 from server: Forbidden' \
	'java.io.IOException: Server returned HTTP response code: 403 for URL: https://example.invalid/g.zip'; do
	attempt 1 "$refusal"
	test "$code $runs" = '0 2' || fail "a refused download was not asked for again ($code, $runs runs): $refusal"
done

attempt 9 'Received status code 429 from server'
test "$code $runs" = '7 3' || fail "a download refused every time ended with $code after $runs runs"

for other in 'e: Unresolved reference' 'Received status code 404 from server' 'expected 403, got 200'; do
	attempt 1 "$other"
	test "$code $runs" = '7 1' || fail "another failure was run again ($code, $runs runs): $other"
done

# gradle-fetched counts what came after the mark and nothing before it.
home=$tmp/gradle
mkdir -p "$home/caches/modules-2/files-2.1/a" "$home/wrapper/dists/g/h"
: >"$home/caches/modules-2/files-2.1/a/restored.jar"
: >"$home/wrapper/dists/g/h/restored.zip.ok"
sleep 1
: >"$tmp/mark"
sleep 1
got=$(GRADLE_USER_HOME=$home tooling/ci/gradle-fetched.sh "$tmp/mark")
test "$got" = 'gradle-fetched: 0 dependency files and 0 distributions downloaded' ||
	fail "a restored cache was counted as downloaded: $got"
: >"$home/caches/modules-2/files-2.1/a/new.jar"
: >"$home/wrapper/dists/g/h/new.zip.ok"
got=$(GRADLE_USER_HOME=$home tooling/ci/gradle-fetched.sh "$tmp/mark")
test "$got" = 'gradle-fetched: 1 dependency files and 1 distributions downloaded' ||
	fail "what was downloaded was not counted: $got"

# Every Android build is behind the retry: what make would run holds it
# before each `flutter build apk` and `appbundle`.
for target in 'garam-mobile check-android' 'garam-mobile build-android' \
	'garam-mobile build' 'garam-mobile build-keys-android' \
	'garam-mobile/remote build-check-android'; do
	# shellcheck disable=SC2086 # the folder and the target
	set -- $target
	lines=$(make -n -C "$1" "$2" | grep -E 'flutter build (apk|appbundle)' || true)
	test -n "$lines" || fail "make -C $target builds nothing for Android"
	test -z "$(printf '%s\n' "$lines" | grep -v 'retry-refused.sh flutter build' || true)" ||
		fail "make -C $target builds without retry-refused.sh"
done

# The signed builds read nothing that another run saved.
grep -qE 'restore-cache|actions/cache' .github/workflows/mobile-testing.yml &&
	fail 'mobile-testing.yml restores a cache'

echo 'gradle-test: passed'
