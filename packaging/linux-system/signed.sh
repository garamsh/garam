#!/bin/sh
# Fails unless the list in the published file is signed with the committed packages key
# (PACKAGES_PUBLIC_KEY_FILE in its place where set), and writes the signed bytes to <list> only then:
#
#   signed.sh <list.json> <list>
set -eu
LC_ALL=C
export LC_ALL

test $# = 2 || { echo "usage: signed.sh <list.json> <list>" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
public=${PACKAGES_PUBLIC_KEY_FILE:-$here/../packages-key.asc}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

gpg --batch --quiet --homedir "$work" --dearmor <"$public" >"$work/public.gpg" || {
	echo "signed.sh: $public is no armored key" >&2
	exit 1
}
node "$here/list.mjs" open "$1" "$work/list" "$work/signature" 2>/dev/null || {
	echo "signed.sh: $1 is no signed list" >&2
	exit 1
}
# Every signature has to hold, and none of an expired or revoked subkey.
if ! gpgv --quiet --status-fd 3 --homedir "$work" --keyring "$work/public.gpg" "$work/signature" "$work/list" \
	2>"$work/log" 3>"$work/status" || grep -qE '^\[GNUPG:\] (EXPKEYSIG|REVKEYSIG|EXPSIG) ' "$work/status"; then
	cat "$work/log" >&2
	echo "signed.sh: $1 is not signed by the committed key" >&2
	exit 1
fi
cp "$work/list" "$2"
