#!/bin/sh
# Fails unless <dir>/list.json is signed, by list.json.sig beside it, with the committed packages key
# (PACKAGES_PUBLIC_KEY_FILE in its place where set):
#
#   signed.sh <dir>
set -eu
LC_ALL=C
export LC_ALL

test $# = 1 || { echo "usage: signed.sh <dir>" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
public=${PACKAGES_PUBLIC_KEY_FILE:-$here/../packages-key.asc}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

gpg --batch --quiet --homedir "$work" --dearmor <"$public" >"$work/public.gpg" || {
	echo "signed.sh: $public is no armored key" >&2
	exit 1
}
# Every signature has to hold, and none of an expired or revoked subkey.
if ! gpgv --quiet --status-fd 3 --homedir "$work" --keyring "$work/public.gpg" "$1/list.json.sig" "$1/list.json" \
	2>"$work/log" 3>"$work/status" || grep -qE '^\[GNUPG:\] (EXPKEYSIG|REVKEYSIG|EXPSIG) ' "$work/status"; then
	cat "$work/log" >&2
	echo "signed.sh: $1/list.json is not signed by the committed key" >&2
	exit 1
fi
