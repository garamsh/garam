#!/bin/sh
# Fetches the source of every package the two builds are made of, for the publication to put beside
# them (ADR-0493):
#
#   sources.sh <snapshot> <builds>
#
# <builds> holds linux-<arch>/source/sources (build.sh), which name each source by name and version,
# and takes sources/<name>/<version>/ with the files of each, `:` of an epoch written `_`. apt fetches
# them from the snapshot and holds them to Ubuntu's signature. A version the snapshot no longer lists
# is fetched from Launchpad. Every file is held to the hashes of its .dsc (list.mjs), and one source
# that cannot be had fails the whole. It reads no secret.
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
launchpad=https://api.launchpad.net/1.0/ubuntu/+archive/primary

node "$here/list.mjs" wanted "$builds" >"$work/wanted" || die 'the builds do not say their sources'

# An apt of this script's own, which knows the snapshot's source indexes and nothing of the runner's.
mkdir -p "$work/state/lists/partial" "$work/cache/archives/partial" "$work/parts"
for suite in noble noble-updates noble-security; do
	echo "deb-src [signed-by=/usr/share/keyrings/ubuntu-archive-keyring.gpg] https://snapshot.ubuntu.com/ubuntu/$snapshot $suite main universe"
done >"$work/sources.list"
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

# fetch <url> <file>
fetch() {
	curl --fail --silent --show-error --location --proto '=https' --retry 5 --retry-all-errors \
		--connect-timeout 30 --output "$2" "$1" || die "$1 cannot be had"
}
# from_launchpad <source> <version>: into the current folder.
from_launchpad() {
	query=$(node -e 'console.log(new URLSearchParams({ "ws.op": "getPublishedSources", source_name: process.argv[1], version: process.argv[2], exact_match: "true" }).toString())' "$1" "$2")
	fetch "$launchpad?$query" "$work/published"
	publication=$(node -e 'const [entry] = JSON.parse(require("node:fs").readFileSync(process.argv[1])).entries; if (!entry) process.exit(1); console.log(entry.self_link)' "$work/published") ||
		die "neither the snapshot nor Launchpad has $1 $2"
	fetch "$publication?ws.op=sourceFileUrls" "$work/urls"
	# Each address with the file's name, which is a name in this folder and nothing else.
	node -e '
for (const url of JSON.parse(require("node:fs").readFileSync(process.argv[1]))) {
  const name = decodeURIComponent(new URL(url).pathname.split("/").pop());
  if (!/^[A-Za-z0-9][A-Za-z0-9.+~_-]*$/.test(name)) process.exit(1);
  console.log(`${url} ${name}`);
}' "$work/urls" >"$work/files" || die "Launchpad's files of $1 $2 are not named as a source's are"
	while read -r url name; do
		fetch "$url" "$name"
	done <"$work/files"
}

while read -r source version folder; do
	mkdir -p "$builds/sources/$folder"
	cd "$builds/sources/$folder"
	# apt takes another version where the one asked for is not listed, so the index is read first.
	if apt-cache showsrc --only-source "$source" 2>/dev/null | grep -qxF "Version: $version"; then
		apt-get source --download-only --only-source -qq "$source=$version" </dev/null ||
			die "$source $version cannot be had from the snapshot"
	else
		echo "sources.sh: the snapshot lists no $source $version: from Launchpad" >&2
		from_launchpad "$source" "$version"
	fi
	node "$here/list.mjs" source "$builds/sources/$folder" "$source" "$version" >/dev/null ||
		die "the files of $source $version are not those of its .dsc"
done <"$work/wanted"
