#!/bin/sh
# Purges Cloudflare's cache of what release-publish.sh just wrote: each
# file of the release and garam/index.json, so that no edge serves a 404
# it cached before the file or the index existed. Usage:
# release-purge.sh <version> <dist-dir> [<pin-dir>]
#
# With --urls <file> it purges the addresses the file lists instead, one
# a line: what repo-publish.sh wrote (ADR-0376).
#
# Given a pin directory, the browser target's pin and its signature are
# purged too, at RELEASES_PUBLIC/garam/browser/: the two files that
# release-publish.sh replaces in place (ADR-0368), and the only ones a
# purge is owed for beyond a release's own.
#
# The URLs are RELEASES_PUBLIC's, the index last, and at most 30 go in a
# request (the API's cap on a free zone). The token reaches curl in a
# config file in a private temporary directory and not in an argument, so
# no process list and no echoed command line shows it; curl's -f keeps
# the API's answer, which can echo a request, out of the log.
#
# The files are published before this runs and a rerun cannot undo
# that, so a purge that cannot be made is a ::warning:: and the script
# ends 0: the cache then expires by its own lifetime.
set -eu
LC_ALL=C
export LC_ALL

list=
if test "${1-}" = --urls; then
	test $# -eq 2 ||
		{
			echo 'release-purge: --urls takes <file>' >&2; exit 2
		}
	list=$2
else
	{ test $# -eq 2 || test $# -eq 3; } ||
		{
			echo 'release-purge: takes <version> <dist-dir> [<pin-dir>]' >&2; exit 2
		}
	version=$1
	dist=$2
	pin=${3:-}
fi

warn() {
	echo "::warning::release-purge: $1: the cache expires by its own lifetime"
	exit 0
}
test -n "${RELEASES_PUBLIC:-}" || warn 'RELEASES_PUBLIC is unset, nothing purged'
test -n "${CLOUDFLARE_ZONE_ID:-}" || warn 'CLOUDFLARE_ZONE_ID is unset, nothing purged'
test -n "${CLOUDFLARE_PURGE_TOKEN:-}" || warn 'CLOUDFLARE_PURGE_TOKEN is unset, nothing purged'

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
chmod 700 "$work"

# One URL a line. A release's: its files in name order, the pin and its
# signature, and the index last.
if test -n "$list"; then
	test -s "$list" || warn "$list lists no address, nothing purged"
	cp "$list" "$work/urls"
else
	for file in "$dist"/*; do
		test -f "$file" && printf '%s\n' "$RELEASES_PUBLIC/garam/$version/${file##*/}"
	done >"$work/urls"
	test -s "$work/urls" || warn "no file in $dist, nothing purged"
	if test -n "$pin"; then
		printf '%s\n' "$RELEASES_PUBLIC/garam/browser/browser-pin.json" "$RELEASES_PUBLIC/garam/browser/browser-pin.json.sig" >>"$work/urls"
	fi
	printf '%s\n' "$RELEASES_PUBLIC/garam/index.json" >>"$work/urls"
fi

# A URL goes into JSON as it is, so one that needs escaping is refused.
if grep -qv '^[A-Za-z0-9:/._~%+-]*$' "$work/urls"; then
	warn 'a URL holds a character that is not safe to send as it is, nothing purged'
fi

umask 077
printf 'header = "Authorization: Bearer %s"\nheader = "Content-Type: application/json"\n' "$CLOUDFLARE_PURGE_TOKEN" >"$work/curl.conf"

failed=0
split -l 30 "$work/urls" "$work/batch."
for batch in "$work"/batch.*; do
	{
		printf '{"files":['
		sed -e 's/.*/"&"/' "$batch" | paste -sd, - | tr -d '\n'
		printf ']}'
	} >"$work/body"
	if curl --fail --silent --show-error --request POST \
		--config "$work/curl.conf" --data "@$work/body" \
		"https://api.cloudflare.com/client/v4/zones/$CLOUDFLARE_ZONE_ID/purge_cache" >/dev/null 2>"$work/err"; then
		echo "release-purge: purged $(wc -l <"$batch" | tr -d ' ') URLs"
	else
		failed=1
	fi
done
test "$failed" -eq 0 || warn "a purge request was refused, curl said: $(tr '\n' ' ' <"$work/err" | cut -c1-200)"
