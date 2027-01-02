#!/bin/sh
# Makes, signs and checks what an app updates itself from (ADR-0395):
# one archive of a version's programs, `update.json`, which says what is
# in it, and `update.json.sig`. desktop-update.md §What is downloaded and
# what is checked says what each member is for.
#
#   update-bundle.sh make <version> <date> <facts> <programs-dir> <dir>
#     writes the archive and update.json into <dir>. <date> is the UTC
#     time of the release, and the same input gives the same bytes.
#     <facts> is what the code and the release say (update-manifest.mjs).
#   update-bundle.sh sign <dir>
#     signs update.json with every signing subkey in the file
#     PACKAGES_SIGNING_KEY_FILE names, and checks the result. The key is
#     imported into a keyring in a private folder and never printed.
#     Where <dir> holds the packages too, it writes and signs
#     packages.json, which lists them for root's helper. No package can
#     hold its own hash, so that is a file of its own. Where <dir> holds
#     the linux-programs.json or linux-programs-amd64.json of the
#     programs of garam's Linux (ADR-0501, ADR-0507), it signs those too.
#   update-bundle.sh check <dir> [<version>]
#     reads <dir> as an app does, with the public key alone: each
#     signature, the archive's hash and every file in it, and that it is
#     <version>'s where one is given.
#
# The public key is PACKAGES_PUBLIC_KEY_FILE, packaging/packages-key.asc
# where unset: a secret that is not the committed key's fails `sign`.
set -eu
LC_ALL=C
TZ=UTC
export LC_ALL TZ
umask 077

die() {
	echo "update-bundle: $1" >&2
	exit 1
}
usage() {
	echo 'update-bundle: takes make <version> <date> <facts> <programs-dir> <dir>, sign <dir> or check <dir> [<version>]' >&2
	exit 2
}

here=$(cd "$(dirname "$0")" && pwd)
public=${PACKAGES_PUBLIC_KEY_FILE:-$here/../packaging/packages-key.asc}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

make_bundle() {
	version=$1 date=$2 facts=$3 programs=$4 out=$5
	case $version in
	'' | *[!0-9A-Za-z.-]*) die "$version is not a version: nothing made" ;;
	esac
	mkdir "$work/files"
	cp -R -P "$programs/." "$work/files/"
	# The modes and the time are the archive's own and not the build's.
	find "$work/files" -mindepth 1 -type f -exec chmod 0500 {} +
	name=garam-$version-linux-amd64.tar.gz
	(cd "$work/files" && tar --create --format=ustar --sort=name --mtime="$date" \
		--owner=0 --group=0 --numeric-owner -- *) >"$work/archive.tar" ||
		die "the archive cannot be made of $programs"
	gzip -9 -n <"$work/archive.tar" >"$work/$name"
	node "$here/update-manifest.mjs" make "$version" "$date" "$facts" "$work/files" "$work/$name" >"$work/update.json" ||
		die 'nothing made'
	mkdir -p "$out"
	cp "$work/$name" "$work/update.json" "$out/"
	chmod 0644 "$out/$name" "$out/update.json"
	echo "update-bundle: made $name, $(wc -c <"$out/$name" | tr -d ' ') bytes, $(find "$work/files" -type f | wc -l | tr -d ' ') programs"
}

# signers prints the fingerprint of each subkey of the keyring that signs
# now: neither expired nor revoked.
signers() {
	gpg --batch --quiet --with-colons --list-secret-keys |
		awk -F: '$1 == "ssb" { signs = $12 ~ /s/ && $2 !~ /[er]/ } $1 == "sec" { signs = 0 } $1 == "fpr" && signs { print $10; signs = 0 }'
}

sign_bundle() {
	: "${PACKAGES_SIGNING_KEY_FILE:?update-bundle: PACKAGES_SIGNING_KEY_FILE is unset: nothing signed}"
	test -r "$PACKAGES_SIGNING_KEY_FILE" || die 'the signing key file is not readable: nothing signed'
	test -s "$1/update.json" || die "$1 holds no update.json: nothing signed"
	mkdir "$work/sign"
	GNUPGHOME=$work/sign
	export GNUPGHOME
	gpg --batch --quiet --import "$PACKAGES_SIGNING_KEY_FILE" || die 'the signing key cannot be read: nothing signed'
	set -- "$1" --
	for key in $(signers); do
		set -- "$@" --local-user "$key!"
	done
	test $# -gt 2 || die 'the signing key file holds no subkey that signs: nothing signed'
	dir=$1
	shift 2
	made=$work/made
	mkdir "$made"
	cp "$dir/update.json" "$made/"
	node "$here/update-manifest.mjs" packages "$dir/update.json" "$dir" >"$made/packages.json" || die 'nothing signed'
	test -s "$made/packages.json" || rm "$made/packages.json"
	for list in linux-programs.json linux-programs-amd64.json; do
		test ! -e "$dir/$list" || cp "$dir/$list" "$made/"
	done
	for file in "$made"/*.json; do
		gpg --batch --quiet --yes --detach-sign "$@" --output "$file.sig" "$file" || die 'nothing signed'
	done
	unset GNUPGHOME
	(check_bundle "$dir" "$made") || die 'what was signed does not pass the check: nothing written'
	for file in "$made"/*; do
		install -m 0644 "$file" "$dir/"
	done
	echo "update-bundle: signed $(cd "$made" && echo *.json) with $(($# / 2)) subkey(s)"
}

# signed <dir> <name> dies where the file is not signed by the public key.
signed() {
	test -s "$1/$2" || die "it holds no $2"
	test -s "$1/$2.sig" || die "it holds no $2.sig"
	# Every signature has to hold, and not one of them alone: a release
	# signed by two subkeys is checked by apps that know either.
	gpgv --quiet --status-fd 3 --homedir "$work/check" --keyring "$work/check/public.gpg" "$1/$2.sig" "$1/$2" 2>"$work/check/log" 3>"$work/check/status" ||
		{
			cat "$work/check/log" >&2
			die "$2 is not signed by the committed key"
		}
	# gpgv passes these, and the time in a signature is its maker's word.
	! grep -qE '^\[GNUPG:\] (EXPKEYSIG|REVKEYSIG|EXPSIG) ' "$work/check/status" ||
		die "$2 is signed by a subkey that expired or was revoked"
}

# programs_of <dir> <folder of what was signed> holds each image of the
# programs of garam's Linux to its signed list: neither is published without
# the other. What the list says beside the file is held by the app's own code
# (garam-desktop/cmd/linux-programs-check), which the release runs.
programs_of() {
	# An image of another name would be published with nothing held to it.
	for image in "$1"/*-programs.img; do
		case ${image##*/} in
		'*-programs.img' | *-linux-arm64-programs.img | *-linux-amd64-programs.img) ;;
		*) die "no list is for ${image##*/}" ;;
		esac
	done
	programs_for "$1" "$2" arm64 linux-programs.json
	programs_for "$1" "$2" amd64 linux-programs-amd64.json
}

programs_for() {
	of=$1 made_in=$2 arch=$3 list=$4
	set -- "$of"/*-linux-"$arch"-programs.img
	if test ! -e "$1" && test ! -e "$made_in/$list"; then
		return
	fi
	test $# = 1 && test -e "$1" || die "it holds no one image of the programs for $arch"
	image=$1
	signed "$made_in" "$list"
	cmp -s "$made_in/$list" "$of/$list" || die "$list is another"
	grep -qF "\"name\":\"${image##*/}\",\"size\":$(wc -c <"$image" | tr -d ' '),\"sha256\":\"$(sha256sum "$image" | cut -d ' ' -f 1)\"" \
		"$made_in/$list" || die "$list does not list ${image##*/}"
}

# check_bundle <dir> <folder of what was signed> [<version>]
check_bundle() {
	test -r "$public" || die "the public key file $public is not readable"
	mkdir "$work/check"
	gpg --batch --quiet --homedir "$work/check" --dearmor <"$public" >"$work/check/public.gpg" || die "$public is no armored key"
	signed "$2" update.json
	cmp -s "$2/update.json" "$1/update.json" || die 'update.json is another'
	node "$here/update-manifest.mjs" packages "$1/update.json" "$1" >"$work/check/packages.json" || die 'the packages cannot be read'
	if test -s "$work/check/packages.json" || test -e "$2/packages.json"; then
		signed "$2" packages.json
		node "$here/update-manifest.mjs" check-packages "$2/packages.json" "$1/update.json" "$1" ||
			die 'packages.json does not list these packages'
	fi
	programs_of "$1" "$2"
	# Nothing is read of the archive before its hash holds.
	archive=$(node "$here/update-manifest.mjs" archive "$1/update.json" "$1") || die 'the archive is not the one update.json names'
	# gzip fails on data after its end, and tar reads none after its own.
	gzip --decompress --stdout <"$1/$archive" >"$work/check/tar" || die "$archive is no archive, or holds data after its end"
	tar --list --verbose --numeric-owner --file "$work/check/tar" >"$work/check/list" || die "$archive is no archive"
	mkdir "$work/check/files"
	tar --extract --no-same-owner --preserve-permissions --directory "$work/check/files" --file "$work/check/tar"
	node "$here/update-manifest.mjs" check "$1/update.json" "$work/check/files" "$work/check/list" "$work/check/tar" || die 'the archive is not what update.json says'
	test -z "${3:-}" || test "$archive" = "garam-$3-linux-amd64.tar.gz" || die "$archive is not $3's"
	echo "update-bundle: $archive is what its signed update.json says"
}

test $# -ge 1 || usage
verb=$1
shift
case $verb:$# in
make:5) make_bundle "$@" ;;
sign:1) sign_bundle "$1" ;;
check:1 | check:2) check_bundle "$1" "$1" "${2:-}" ;;
*) usage ;;
esac
