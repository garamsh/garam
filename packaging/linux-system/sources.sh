#!/bin/sh
# Fetches the source of every package the two builds are made of, for the publication to put beside
# them (ADR-0493):
#
#   sources.sh <snapshot> <builds>
#
# <builds> holds linux-<arch>/source/sources (build.sh), which name each
# source by name and version, and takes sources/<name>/<version>/ with
# the files of each, `:` of an epoch written `_`. apt fetches them from
# the snapshot and holds them to Debian's signature, under the pinned
# keys (keys.sh). The snapshot keeps the versions it held, so no second
# place is asked (ADR-0511 decision 9). Every file is held to the hashes
# of its .dsc (list.mjs), and one source that cannot be had fails the
# whole. It reads no secret.
set -eu
LC_ALL=C
export LC_ALL

die() {
	echo "sources.sh: $1" >&2
	exit 1
}
test $# = 2 || { echo "usage: sources.sh <snapshot> <builds>" >&2; exit 2; }
snapshot=$1
d='[0-9]'
# shellcheck disable=SC2254
case $snapshot in
$d$d$d$d$d$d$d$d'T'$d$d$d$d$d$d'Z') ;;
*) die "$snapshot is no date of a snapshot" ;;
esac
builds=$(cd "$2" && pwd)
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

node "$here/list.mjs" wanted "$builds" >"$work/wanted" || die 'the builds do not say their sources'

# An apt of this script's own, which knows the snapshot's source indexes and nothing of the runner's.
mkdir -p "$work/state/lists/partial" "$work/cache/archives/partial" "$work/parts"
keys=$("$here/keys.sh" "$work/keys")
{
	echo "deb-src [signed-by=$keys] https://snapshot.debian.org/archive/debian/$snapshot trixie main"
	echo "deb-src [signed-by=$keys] https://snapshot.debian.org/archive/debian/$snapshot trixie-updates main"
	echo "deb-src [signed-by=$keys] https://snapshot.debian.org/archive/debian-security/$snapshot trixie-security main"
} >"$work/sources.list"
: >"$work/status"
cat >"$work/apt.conf" <<CONF
Dir::Etc::SourceList "$work/sources.list";
Dir::Etc::SourceParts "$work/parts";
Dir::State "$work/state";
Dir::State::status "$work/status";
Dir::Cache "$work/cache";
Acquire::Check-Valid-Until "false";
Acquire::Retries "5";
APT::Sandbox::User "$(id -un)";
CONF
export APT_CONFIG="$work/apt.conf"
apt-get update --error-on=any -qq || die "the source indexes of $snapshot cannot be had"

while read -r source version folder; do
	mkdir -p "$builds/sources/$folder"
	cd "$builds/sources/$folder"
	# apt takes another version where the one asked for is not listed, so the index is read first.
	apt-cache showsrc --only-source "$source" 2>/dev/null | grep -qxF "Version: $version" ||
		die "the snapshot lists no $source $version"
	apt-get source --download-only --only-source -qq "$source=$version" </dev/null ||
		die "$source $version cannot be had from the snapshot"
	node "$here/list.mjs" source "$builds/sources/$folder" "$source" "$version" >/dev/null ||
		die "the files of $source $version are not those of its .dsc"
done <"$work/wanted"
