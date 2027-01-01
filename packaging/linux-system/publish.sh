#!/bin/sh
# Publishes a signed list of garam's Linux and its files to the release storage (ADR-0231, ADR-0477):
#
#   publish.sh <signed> <builds>
#
# <signed> holds list.json (sign.sh), <builds> the linux-<arch>/ folders the list was made of and
# sources/ (sources.sh). The systems' files go to garam/linux-system/<snapshot>-<release>/, the sources
# to garam/linux-system/sources/<name>/<version>/ (ADR-0493), and none is overwritten: one that is there with the
# listed bytes, as a run that was cut off leaves it, is not sent again. list.json goes last, to
# garam/linux-system/, and is the only one replaced in place (ADR-0487). Nothing is sent where the list
# is not signed, a file is not the one it names, other bytes are published at a file's path, or the list
# published now is newer or allows less. PUBLISH_PAST_KEY is signed.sh's. The storage and its key are
# named as release-publish.sh has them. PUBLISH_PURGE_LIST names a file that gets the addresses written, for release-purge.sh.
set -eu

test $# = 2 || { echo "usage: publish.sh <signed> <builds>" >&2; exit 2; }
signed=$1
builds=$2
: "${RELEASES_ENDPOINT:?publish.sh: RELEASES_ENDPOINT is unset}"
: "${RELEASES_BUCKET:?publish.sh: RELEASES_BUCKET is unset}"
: "${RELEASES_PUBLIC:?publish.sh: RELEASES_PUBLIC is unset}"
: "${AWS_ACCESS_KEY_ID:?publish.sh: the storage key is unset: nothing published}"
: "${AWS_SECRET_ACCESS_KEY:?publish.sh: the storage key is unset: nothing published}"

here=$(cd "$(dirname "$0")" && pwd)
. "$here/../../tooling/release-read.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
die() {
	echo "publish.sh: $1: nothing published" >&2
	exit 1
}

"$here/signed.sh" "$signed/list.json" "$work/list" || die 'the list is not signed'
node "$here/list.mjs" files "$work/list" >"$work/files" || die 'the list cannot be read'
base=$RELEASES_PUBLIC/garam/linux-system

# What is read is asked of the storage itself: the edge holds no answer to a query of this run's own.
now=$(date +%s)
# The published list, which this one is to follow. It is read as it is signed: a list that is not ours
# says nothing about what may replace it, and stops the run.
read_public "$work/published.json" "$base/list.json?t=$now"
case $status in
200)
	"$here/signed.sh" --published "$work/published.json" "$work/published" || die 'the published list is not signed'
	node "$here/list.mjs" follows "$work/list" "$work/published" || die 'the published list is not followed'
	;;
404) node "$here/list.mjs" follows "$work/list" || die 'the list does not hold' ;;
*) die "reading the published list answered $status" ;;
esac

# local_file <path>: where <builds> has the file of a path: sources/<name>/<version>/<file> as it is,
# and <snapshot>-<release>/<arch>/<system>/<name> in linux-<arch>/<system>/<name>.
local_file() {
	case $1 in
	sources/*) echo "$1" ;;
	*) echo "linux-${1#*/}" ;;
	esac
}
# address <path>: a `+` of a source's name or version, which a server may read as a space, is written out.
address() {
	echo "$base/$1" | sed 's/+/%2B/g'
}
# Each file is the one the list names: sha256 and its path a line.
while read -r sha256 path; do
	echo "$sha256  $(local_file "$path")"
done <"$work/files" >"$work/sums"
(cd "$builds" && sha256sum --check --quiet --strict "$work/sums") || die 'a file is not the one the list names'
# What the storage lacks. A file that is there is compared by its bytes.
: >"$work/missing"
while read -r sha256 path; do
	read_public "$work/there" "$(address "$path")?t=$now"
	case $status in
	404) echo "$path" >>"$work/missing" ;;
	200)
		echo "$sha256  $work/there" | sha256sum --check --quiet --strict >/dev/null 2>&1 ||
			die "other bytes are published at $base/$path"
		;;
	*) die "asking $base/$path answered $status" ;;
	esac
	rm -f "$work/there"
done <"$work/files"

aws configure set default.s3.addressing_style path
aws configure set default.s3.max_concurrent_requests 4
export AWS_MAX_ATTEMPTS=10
put() {
	aws --endpoint-url "$RELEASES_ENDPOINT" s3 cp "$1" "s3://$RELEASES_BUCKET/garam/linux-system/$2" --cache-control "$3" </dev/null
	test -z "${PUBLISH_PURGE_LIST:-}" || address "$2" >>"$PUBLISH_PURGE_LIST"
}
while read -r path; do
	put "$builds/$(local_file "$path")" "$path" 'public, max-age=31536000, immutable'
done <"$work/missing"
put "$signed/list.json" list.json 'public, max-age=60'
