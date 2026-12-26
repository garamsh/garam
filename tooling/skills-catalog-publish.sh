#!/bin/sh
# Publishes the list of public skills (ADR-0431 decision 6) and reads it
# back. Usage: skills-catalog-publish.sh <catalog.json>
#
# The file goes to garam/skills/v1/catalog.json of the release storage,
# over what is there, with a lifetime of five minutes; the storage is
# written as release-publish.sh writes it. The edge's cache of it is then
# purged, and the public address is asked until it answers the same
# bytes, past the lifetime, so that a list that did not change what apps
# read fails the run.
set -eu

test $# -eq 1 ||
	{
		echo 'skills-catalog-publish: takes <catalog.json>' >&2; exit 2
	}
file=$1
: "${RELEASES_ENDPOINT:?skills-catalog-publish: RELEASES_ENDPOINT is unset}"
: "${RELEASES_BUCKET:?skills-catalog-publish: RELEASES_BUCKET is unset}"
: "${RELEASES_PUBLIC:?skills-catalog-publish: RELEASES_PUBLIC is unset}"
: "${AWS_ACCESS_KEY_ID:?skills-catalog-publish: the storage key is unset: nothing published}"
: "${AWS_SECRET_ACCESS_KEY:?skills-catalog-publish: the storage key is unset: nothing published}"
test -s "$file" ||
	{
		echo "skills-catalog-publish: $file is empty: nothing published" >&2; exit 1
	}

here=$(dirname "$0")
. "$here/release-read.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

key=garam/skills/v1/catalog.json
url=$RELEASES_PUBLIC/$key
aws configure set default.s3.addressing_style path
aws configure set default.s3.max_concurrent_requests 4
export AWS_MAX_ATTEMPTS=10
aws --endpoint-url "$RELEASES_ENDPOINT" s3 cp "$file" "s3://$RELEASES_BUCKET/$key" \
	--content-type application/json --cache-control 'public, max-age=300'

printf '%s\n' "$url" >"$work/urls"
"$here/release-purge.sh" --urls "$work/urls"

# 24 waits of 15 seconds outlast the five minutes an edge may keep the
# list where the purge was not made.
tries=0
while :; do
	read_public "$work/published.json" "$url"
	if test "$status" = 200 && cmp -s "$file" "$work/published.json"; then
		echo "skills-catalog-publish: $url answers the list that was published"
		exit 0
	fi
	tries=$((tries + 1))
	test "$tries" -le 24 || break
	sleep 15
done
echo "skills-catalog-publish: $url does not answer the list that was published (last status $status)" >&2
exit 1
