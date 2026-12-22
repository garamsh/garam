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
key() {
	gpg --batch --quiet --passphrase '' --quick-gen-key "$1" ed25519 cert never
	fingerprint=$(gpg --list-keys --with-colons "$1" | awk -F: '$1 == "fpr" { print $10; exit }')
	gpg --batch --quiet --passphrase '' --quick-add-key "$fingerprint" ed25519 sign 2y
	gpg --armor --export-secret-subkeys "$fingerprint" >"$out/$2.sec.asc"
	gpg --armor --export "$fingerprint" >"$out/$2.pub.asc"
	echo "$fingerprint" >"$out/$2.fpr"
}
key 'throwaway <throwaway@test.invalid>' key
key 'stranger <stranger@test.invalid>' stranger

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
