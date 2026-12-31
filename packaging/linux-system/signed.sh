#!/bin/sh
# Fails unless the list in the published file is signed with the committed packages key
# (PACKAGES_PUBLIC_KEY_FILE in its place where set), and writes the signed bytes to <list> only then:
#
#   signed.sh <list.json> <list>              a list just signed: every signature holds
#   signed.sh --published <list.json> <list>  the list now published: one signature holds
#
# A published list outlives the subkeys it was signed with. Where PUBLISH_PAST_KEY is `true`, one whose
# only good signatures are of an expired or revoked subkey of the key is read as well.
set -eu
LC_ALL=C
export LC_ALL

published=
if [ "${1-}" = --published ]; then
	published=1
	shift
fi
test $# = 2 || { echo "usage: signed.sh [--published] <list.json> <list>" >&2; exit 2; }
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
code=0
gpgv --quiet --status-fd 3 --homedir "$work" --keyring "$work/public.gpg" "$work/signature" "$work/list" \
	2>"$work/log" 3>"$work/status" || code=$?
# said <words>: a signature of the list is of one of these kinds. Each says that its bytes verified.
said() { grep -qE "^\[GNUPG:\] ($1) " "$work/status"; }
refuse() {
	cat "$work/log" >&2
	echo "signed.sh: $1 $2" >&2
	exit 1
}
if [ -z "$published" ]; then
	# Every signature has to hold, and none of an expired or revoked subkey.
	test "$code" = 0 && ! said 'EXPKEYSIG|REVKEYSIG|EXPSIG' || refuse "$1" 'is not signed by the committed key'
elif ! said GOODSIG; then
	said 'EXPKEYSIG|REVKEYSIG' || refuse "$1" 'is not signed by the committed key'
	test "${PUBLISH_PAST_KEY:-}" = true ||
		refuse "$1" 'is signed only by an expired or revoked subkey of the key: publish_past_key publishes over it'
fi
cp "$work/list" "$2"
