#!/bin/sh
# Makes the list of the two builds of garam's Linux and signs it as a release's files are signed
# (ADR-0464), with every signing subkey of the packages key:
#
#   sign.sh <snapshot> <release> <builds> <out>
#
# <out> takes list.json and list.json.sig. The key is read from the file PACKAGES_SIGNING_KEY_FILE
# names, imported into a keyring in a private folder and never printed, and the signature is checked
# against packaging/packages-key.asc, or PACKAGES_PUBLIC_KEY_FILE, before anything is written.
set -eu
LC_ALL=C
export LC_ALL
umask 077

die() {
	echo "sign.sh: $1" >&2
	exit 1
}
test $# = 4 || { echo "usage: sign.sh <snapshot> <release> <builds> <out>" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
: "${PACKAGES_SIGNING_KEY_FILE:?sign.sh: PACKAGES_SIGNING_KEY_FILE is unset: nothing signed}"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

node "$here/list.mjs" make "$1" "$(cat "${LINUX_OLDEST_FILE:-$here/oldest}")" "$2" "$3" >"$work/list.json" ||
	die 'no list: nothing signed'
mkdir "$work/sign"
export GNUPGHOME="$work/sign"
gpg --batch --quiet --import "$PACKAGES_SIGNING_KEY_FILE" || die 'the signing key cannot be read: nothing signed'
# The subkeys that sign now: neither expired nor revoked.
keys=$(gpg --batch --quiet --with-colons --list-secret-keys |
	awk -F: '$1 == "ssb" { signs = $12 ~ /s/ && $2 !~ /[er]/ } $1 == "sec" { signs = 0 } $1 == "fpr" && signs { print $10; signs = 0 }')
test -n "$keys" || die 'the signing key file holds no subkey that signs: nothing signed'
out=$4
set --
for key in $keys; do
	set -- "$@" --local-user "$key!"
done
gpg --batch --quiet --detach-sign "$@" --output "$work/list.json.sig" "$work/list.json" || die 'nothing signed'
unset GNUPGHOME
"$here/signed.sh" "$work" || die 'what was signed does not pass the check: nothing written'
mkdir -p "$out"
install -m 644 "$work/list.json" "$work/list.json.sig" "$out/"
