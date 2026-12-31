#!/bin/sh
# Publishes a signed list of garam's Linux and its files to the release storage (ADR-0231, ADR-0477):
#
#   publish.sh <signed> <builds>
#
# <signed> holds list.json and list.json.sig (sign.sh), <builds> the linux-<arch>/ folders the list was
# made of. The files go to garam/linux-system/<snapshot>-<release>/ and are never overwritten. The list
# and its signature go last, to garam/linux-system/, and are the only two replaced in place. Nothing is
# sent where the list is not signed, a file is not the one it names, a file is published already, or the
# list published now is newer or allows less. The storage and its key are named as release-publish.sh
# has them. PUBLISH_PURGE_LIST names a file that gets the addresses written, for release-purge.sh.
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

"$here/signed.sh" "$signed" || die 'the list is not signed'
node "$here/list.mjs" files "$signed/list.json" >"$work/files" || die 'the list cannot be read'
base=$RELEASES_PUBLIC/garam/linux-system

# The published list, which this one is to follow. It is read as it is signed: a list that is not ours
# says nothing about what may replace it, and stops the run.
mkdir "$work/published"
read_public "$work/published/list.json" "$base/list.json"
case $status in
200)
	read_public "$work/published/list.json.sig" "$base/list.json.sig"
	test "$status" = 200 || die "reading the published signature answered $status"
	"$here/signed.sh" "$work/published" || die 'the published list is not signed'
	node "$here/list.mjs" follows "$signed/list.json" "$work/published/list.json" || die 'the published list is not followed'
	;;
404) node "$here/list.mjs" follows "$signed/list.json" || die 'the list does not hold' ;;
*) die "reading the published list answered $status" ;;
esac

# Each file is the one the list names, and no file of its name is there.
node -e '
const list = JSON.parse(require("node:fs").readFileSync(process.argv[1]));
for (const [arch, { files }] of Object.entries(list.architectures))
  for (const f of files) console.log(`${f.sha256}  linux-${arch}/${f.system}/${f.name}`);
' "$signed/list.json" >"$work/sums"
(cd "$builds" && sha256sum --check --quiet --strict "$work/sums") || die 'a file is not the one the list names'
while read -r path; do
	read_public /dev/null "$base/$path" --head
	case $status in
	404) ;;
	200) die "$base/$path is already published" ;;
	*) die "asking $base/$path answered $status" ;;
	esac
done <"$work/files"

aws configure set default.s3.addressing_style path
aws configure set default.s3.max_concurrent_requests 4
export AWS_MAX_ATTEMPTS=10
put() {
	aws --endpoint-url "$RELEASES_ENDPOINT" s3 cp "$1" "s3://$RELEASES_BUCKET/garam/linux-system/$2" --cache-control "$3" </dev/null
	test -z "${PUBLISH_PURGE_LIST:-}" || echo "$base/$2" >>"$PUBLISH_PURGE_LIST"
}
while read -r path; do
	# <snapshot>-<release>/<arch>/<system>/<name>
	file=${path#*/}
	put "$builds/linux-$file" "$path" 'public, max-age=31536000, immutable'
done <"$work/files"
put "$signed/list.json.sig" list.json.sig 'public, max-age=60'
put "$signed/list.json" list.json 'public, max-age=60'
