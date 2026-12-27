#!/bin/sh
# Names one cache of the pipeline: the folders it holds and the keys it
# is restored and saved under, written to $GITHUB_OUTPUT or printed.
# The workflows restore and save with these, so the two cannot differ.
#
# Usage: tooling/ci/cache-key.sh go-root|go-bot
#
# A key holds the module files' digest and the day, so dev saves one
# cache a day and one more when a dependency moves; a restore takes the
# newest one where the day's is not there. go-root's also ends in
# `-fresh`: cache.yml fills it from an empty runner.
set -eu

name=${1:-}
cd "$(git rev-parse --show-toplevel)"

digest() { git ls-files -z -- "$@" | xargs -0 cat | sha256sum | cut -c1-16; }

case $name in
go-root | go-bot)
	if [ "$name" = go-root ]; then
		sum=$(digest '*go.mod' '*go.sum' 'go.work' ':!:bot')
	else
		sum=$(digest 'bot/*go.mod' 'bot/*go.sum')
	fi
	paths="$(go env GOMODCACHE)
$(go env GOCACHE)"
	key="$name-$sum-$(date -u +%Y%m%d)"
	[ "$name" = go-bot ] || key="$key-fresh"
	prefixes="$name-$sum-
$name-"
	;;
*)
	echo "cache-key: usage: tooling/ci/cache-key.sh go-root|go-bot" >&2
	exit 2
	;;
esac

printf 'path<<END\n%s\nEND\nkey=%s\nrestore-keys<<END\n%s\nEND\n' \
	"$paths" "$key" "$prefixes" >>"${GITHUB_OUTPUT:-/dev/stdout}"
echo "cache-key: $name is $key"
