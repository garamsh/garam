#!/bin/sh
# Purges Cloudflare's cache of what release-publish.sh just wrote: each
# file of the release and garam/index.json, so that no edge serves a 404
# it cached before the file or the index existed. Usage:
# release-purge.sh <version> <dist-dir>
#
# The URLs are RELEASES_PUBLIC's, the index last, and at most 30 go in a
# request (the API's cap on a free zone). The token reaches curl in a
# config file in a private temporary directory and not in an argument, so
# no process list and no echoed command line shows it; curl's -f keeps
# the API's answer, which can echo a request, out of the log.
set -eu
LC_ALL=C
export LC_ALL

test $# -eq 2 ||
	{
		echo 'release-purge: takes <version> <dist-dir>' >&2; exit 2
	}
version=$1
dist=$2
: "${RELEASES_PUBLIC:?release-purge: RELEASES_PUBLIC is unset}"
: "${CLOUDFLARE_ZONE_ID:?release-purge: CLOUDFLARE_ZONE_ID is unset}"
: "${CLOUDFLARE_PURGE_TOKEN:?release-purge: CLOUDFLARE_PURGE_TOKEN is unset: nothing purged}"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
chmod 700 "$work"

# One URL a line, the files in name order and the index after them.
for file in "$dist"/*; do
	test -f "$file" && printf '%s\n' "$RELEASES_PUBLIC/garam/$version/${file##*/}"
done >"$work/urls"
test -s "$work/urls" ||
	{
		echo "release-purge: no file in $dist: nothing purged" >&2; exit 1
	}
printf '%s\n' "$RELEASES_PUBLIC/garam/index.json" >>"$work/urls"

# A URL goes into JSON as it is, so one that needs escaping is refused.
if grep -qv '^[A-Za-z0-9:/._~%+-]*$' "$work/urls"; then
	echo 'release-purge: a URL holds a character that is not safe to send as it is: nothing purged' >&2
	exit 1
fi

umask 077
printf 'header = "Authorization: Bearer %s"\nheader = "Content-Type: application/json"\n' "$CLOUDFLARE_PURGE_TOKEN" >"$work/curl.conf"

split -l 30 "$work/urls" "$work/batch."
for batch in "$work"/batch.*; do
	{
		printf '{"files":['
		sed -e 's/.*/"&"/' "$batch" | paste -sd, - | tr -d '\n'
		printf ']}'
	} >"$work/body"
	curl --fail --silent --show-error --request POST \
		--config "$work/curl.conf" --data "@$work/body" \
		"https://api.cloudflare.com/client/v4/zones/$CLOUDFLARE_ZONE_ID/purge_cache" >/dev/null
	echo "release-purge: purged $(wc -l <"$batch" | tr -d ' ') URLs"
done
