#!/bin/sh
# Opens what tool/lock.sh locked, with the private key (PEM) in
# GARAM_STORE_LOCK_KEY, and keeps it only where its SHA-256 is the one
# the signing job said: CBC alone would not tell a changed file.
#
# Usage: tool/unlock.sh <locked file> <file> <SHA-256>
set -eu
"$(dirname "$0")/require-env.sh" GARAM_STORE_LOCK_KEY
openssl=${OPENSSL:-openssl}
from=$1
to=$2
expected=$3
test -n "$expected" || { echo 'unlock: no SHA-256 to compare with' >&2; exit 1; }

umask 077
work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/unlock.XXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 1' INT TERM
printf '%s\n' "$GARAM_STORE_LOCK_KEY" >"$work/key.pem"
unset GARAM_STORE_LOCK_KEY

"$openssl" cms -decrypt -binary -inform DER -in "$from" \
	-inkey "$work/key.pem" -out "$work/file" 2>"$work/error" \
	|| { echo 'unlock: the file was not opened' >&2; exit 1; }
sum=$("$openssl" dgst -sha256 -r "$work/file")
test "${sum%% *}" = "$expected" \
	|| { echo 'unlock: the file is not the one that was signed' >&2; exit 1; }
mv "$work/file" "$to"
echo "unlock: ${to##*/} opened"
