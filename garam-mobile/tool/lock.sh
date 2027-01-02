#!/bin/sh
# Locks a signed app to the certificates in GARAM_LOCK_CERTS (PEM, one or
# more) as CMS EnvelopedData with AES-256-CBC, and says the SHA-256 of
# what went in. Only a holder of one of their keys opens it, with
# `openssl cms -decrypt -binary -inform DER -recip <cert> -inkey <key>`.
# CBC does not tell a changed file from the locked one: whoever opens it
# compares the SHA-256 of what came out with the one said here, and uses
# nothing that differs.
#
# The LibreSSL that a Mac calls openssl opens no AuthEnvelopedData, which
# is what AES-GCM makes, hence CBC. It opens this with an RSA key and not
# with an EC one.
#
# Usage: tool/lock.sh <file> <locked file>
set -eu
"$(dirname "$0")/require-env.sh" GARAM_LOCK_CERTS
openssl=${OPENSSL:-openssl}
from=$1
to=$2

certs=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/certs.XXXXXX")
trap 'rm -rf "$certs"' EXIT
printf '%s\n' "$GARAM_LOCK_CERTS" | tr -d '\r' | awk -v dir="$certs" '
	/-----BEGIN CERTIFICATE-----/ { n++; out = dir "/" n ".pem" }
	out { print >out }
	/-----END CERTIFICATE-----/ { close(out); out = "" }'

# One under another heading would be left out, and its holder could not
# open the file.
given=$(printf '%s\n' "$GARAM_LOCK_CERTS" | grep -c -e '-----BEGIN ') || true
found=$(find "$certs" -name '*.pem' | wc -l)
test "$given" -eq "$found" && test "$found" -gt 0 \
	|| { echo 'lock: not every block is a certificate' >&2; exit 1; }

set --
for cert in "$certs"/*.pem; do
	text=$("$openssl" x509 -in "$cert" -noout -text) \
		|| { echo 'lock: a certificate could not be read' >&2; exit 1; }
	# Which key it is locked to; its names are not written.
	print=$("$openssl" x509 -in "$cert" -noout -fingerprint -sha256)
	echo "lock: to the certificate of SHA-256 ${print#*=}"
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
"$openssl" cms -encrypt -binary -aes-256-cbc -outform DER \
	-in "$from" -out "$to.part" "$@"
mv "$to.part" "$to"
echo "lock: ${to##*/} holds a file of SHA-256 ${sum%% *}"
