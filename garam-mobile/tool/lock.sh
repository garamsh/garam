#!/bin/sh
# Locks a signed app to the certificates in GARAM_LOCK_CERTS (PEM, one or
# more) as CMS with AES-256-GCM, and says the SHA-256 of what went in.
# Only a holder of one of their keys opens it, with
# `openssl cms -decrypt -binary -inform DER -recip <cert> -inkey <key>`.
#
# Usage: tool/lock.sh <file> <locked file>
set -eu
"$(dirname "$0")/require-env.sh" GARAM_LOCK_CERTS
# LibreSSL, which a Mac calls openssl, writes no AES-GCM here.
openssl=${OPENSSL:-openssl}
from=$1
to=$2

certs=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/certs.XXXXXX")
trap 'rm -rf "$certs"' EXIT
printf '%s\n' "$GARAM_LOCK_CERTS" | tr -d '\r' | awk -v dir="$certs" '
	/-----BEGIN CERTIFICATE-----/ { n++; out = dir "/" n ".pem" }
	out { print >out }
	/-----END CERTIFICATE-----/ { close(out); out = "" }'

set --
for cert in "$certs"/*.pem; do
	text=$("$openssl" x509 -in "$cert" -noout -text) \
		|| { echo 'lock: a certificate could not be read' >&2; exit 1; }
	set -- "$@" -recip "$cert"
	case $text in
	*'Public Key Algorithm: rsaEncryption'*)
		set -- "$@" -keyopt rsa_padding_mode:oaep -keyopt rsa_oaep_md:sha256
		;;
	esac
done

sum=$("$openssl" dgst -sha256 -r "$from")
# Written under another name, so that what carries the locked file's name
# is whole and locked.
"$openssl" cms -encrypt -binary -aes-256-gcm -outform DER \
	-in "$from" -out "$to.part" "$@"
mv "$to.part" "$to"
echo "lock: ${to##*/} holds a file of SHA-256 ${sum%% *}"
