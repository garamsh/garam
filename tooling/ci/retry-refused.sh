#!/bin/sh
# Runs a command that downloads with Gradle, and runs it again after a
# wait where a server refused a download with 429 or 403. Gradle gives
# up on either, and Flutter asks once more 0.1 seconds later. Any other
# failure, of the build or of a check, ends here at once.
#
# Usage: tooling/ci/retry-refused.sh <command>...
#
# RETRY_REFUSED_WAITS is the seconds waited before each further run.
set -u

# What Gradle says of a dependency, and its wrapper of the distribution.
refused='Received status code (429|403) from server|Server returned HTTP response code: (429|403) for URL'

log=$(mktemp) || exit 1
status=$(mktemp) || exit 1
trap 'rm -f "$log" "$status"' EXIT
trap 'exit 1' INT TERM

waits=${RETRY_REFUSED_WAITS-30 90 180}
while :; do
	{
		"$@" 2>&1
		echo $? >"$status"
	} | tee "$log"
	code=$(cat "$status")
	[ "$code" -ne 0 ] || exit 0
	grep -qE "$refused" "$log" || exit "$code"
	[ -n "$waits" ] || exit "$code"
	wait=${waits%% *}
	case $waits in
	*' '*) waits=${waits#* } ;;
	*) waits='' ;;
	esac
	echo "retry-refused: a download was refused; running again in ${wait}s" >&2
	sleep "$wait"
done
