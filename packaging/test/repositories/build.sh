#!/bin/sh
# Makes a throwaway signing key, shaped like the release's (a primary
# that certifies and a subkey that signs), a second one, and the
# stand-in packages of the releases under <out>. Usage, from the
# repository root: build.sh <out> <nfpm command>...
set -eu

out=$1
shift
nfpm=$*

# The keyring stays short of a socket path's limit, and is removed.
GNUPGHOME=$(mktemp -d)
export GNUPGHOME
trap 'rm -rf "$GNUPGHOME"' EXIT INT TERM
# key <name> <email> <file name>. One call makes the primary and its
# subkey: gpg 2.4.4, the runner's, rewrites the primary's self-signature
# when --quick-add-key adds a subkey, in about one key in ninety with a
# leading zero byte, and the sqv that apt verifies with then reads the
# key as bound by no signature.
key() {
	gpg --batch --quiet --gen-key <<EOF
%no-protection
Key-Type: eddsa
Key-Curve: ed25519
Key-Usage: cert
Subkey-Type: eddsa
Subkey-Curve: ed25519
Subkey-Usage: sign
Name-Real: $1
Name-Email: $2
Expire-Date: 0
%commit
EOF
	fingerprint=$(gpg --list-keys --with-colons "$2" | awk -F: '$1 == "fpr" { print $10; exit }')
	gpg --armor --export-secret-subkeys "$fingerprint" >"$out/$3.sec.asc"
	gpg --armor --export "$fingerprint" >"$out/$3.pub.asc"
	echo "$fingerprint" >"$out/$3.fpr"
}
key throwaway throwaway@test.invalid key
key stranger stranger@test.invalid stranger

# build <version> <key> <dir>
build() {
	mkdir -p "$3"
	echo "$1" >"$out/standin"
	for format in deb rpm archlinux; do
		case $format in
		deb) name=garam_$1_amd64.deb ;;
		rpm) name=garam-$1.x86_64.rpm ;;
		archlinux) name=garam-$1-x86_64.pkg.tar.zst ;;
		esac
		VERSION=$1 STANDIN=$out/standin PACKAGES_SIGNING_KEY_FILE=$out/$2.sec.asc \
			$nfpm package --config packaging/test/repositories/nfpm.yaml --packager "$format" --target "$3/$name" >/dev/null
	done
	arch=$3/garam-$1-x86_64.pkg.tar.zst
	gpg --batch --yes --local-user "$(cat "$out/$2.fpr")" --detach-sign --output "$arch.sig" "$arch"
}

build 0.1.0-dev.1 key "$out/0.1.0-dev.1"
build 0.1.0-dev.2 key "$out/0.1.0-dev.2"
build 0.1.0-rc.1 key "$out/0.1.0-rc.1"
build 0.1.0 key "$out/0.1.0"
build 0.1.1-dev.1 key "$out/0.1.1-dev.1"
build 0.1.1 key "$out/0.1.1"
# Signed by a key the repositories do not trust.
build 0.1.0-rc.2 stranger "$out/0.1.0-rc.2"
