#!/bin/sh
# Checks how tooling/ci/apt-install.sh retries: the time each try has,
# the mirror it asks, and the mirror file it leaves behind. sudo, timeout
# and apt-get are stand-ins, so nothing is installed.
set -eu

script=$(pwd)/tooling/ci/apt-install.sh
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT INT TERM
mkdir "$scratch/bin"

printf '#!/bin/sh\nexec "$@"\n' >"$scratch/bin/sudo"
# timeout records the limit and the mirror asked first, and ends the
# first $STALLS download-only calls as one that ran out of time would.
cat >"$scratch/bin/timeout" <<'STUB'
#!/bin/sh
limit=$1
shift
case " $* " in
*' --download-only '*)
	echo "$limit $(sed -n '1s/[[:space:]].*//p' "$APT_MIRRORS" 2>/dev/null)" >>"$LOG"
	test "$(grep -c . "$LOG")" -gt "$STALLS" || exit 124
	;;
esac
exec "$@"
STUB
printf '#!/bin/sh\ncase " $* " in *" --download-only "*) ;; *" install "*) echo installed >>"$LOG.installed" ;; esac\n' >"$scratch/bin/apt-get"
chmod +x "$scratch/bin/sudo" "$scratch/bin/timeout" "$scratch/bin/apt-get"

printf 'http://one/\tpriority:1\nhttp://two/\tpriority:2\nhttp://three/\tpriority:3\n' >"$scratch/list"

cases=0
failed=0
fail() {
	echo "apt-install-test: $1" >&2
	failed=$((failed + 1))
}

# run <stalls> <mirror file>: the exit status in $status, the tries in $scratch/log.
run() {
	cases=$((cases + 1))
	rm -f "$scratch/log" "$scratch/log.installed"
	status=0
	PATH="$scratch/bin:$PATH" LOG="$scratch/log" STALLS=$1 APT_MIRRORS=$2 \
		"$script" some-package >"$scratch/out" 2>&1 || status=$?
}

# tries <status> <line>...: the run ended so, after exactly these tries.
tries() {
	test "$status" -eq "$1" || fail "expected exit $1, got $status: $(cat "$scratch/out")"
	shift
	printf '%s\n' "$@" | cmp -s - "$scratch/log" || fail "expected the tries $*, got: $(cat "$scratch/log")"
}

# restored: the mirror file reads as it did.
restored() {
	cmp -s "$scratch/list" "$scratch/mirrors" || fail "the mirror file was left changed: $(cat "$scratch/mirrors")"
}

cp "$scratch/list" "$scratch/mirrors"
run 0 "$scratch/mirrors"
tries 0 '90 http://one/'
restored

run 1 "$scratch/mirrors"
tries 0 '90 http://one/' '240 http://two/'
test -f "$scratch/log.installed" || fail 'nothing was installed after the second try'
restored

run 3 "$scratch/mirrors"
tries 1 '90 http://one/' '240 http://two/' '240 http://three/'
test ! -f "$scratch/log.installed" || fail 'installed although no download finished'
restored

# Without the file a retry asks what the sources name.
run 1 "$scratch/absent"
tries 0 '90 ' '240 '
test ! -e "$scratch/absent" || fail 'a mirror file was made'

[ "$failed" -eq 0 ] || {
	echo "apt-install-test: $failed failures over $cases cases" >&2
	exit 1
}
echo "apt-install-test: $cases cases passed"
