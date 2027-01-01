#!/bin/sh
# Signs garam.app with the Developer ID Application certificate and puts
# it in a signed disk image, on a Mac. It builds nothing and runs nothing
# of the app: what holds the key is this script and the system's tools.
# The keychain and every file made from the secrets are removed however
# it ends.
#
# Usage: sign.sh <garam.app> <garam.dmg to write>
set -eu
here=$(cd "$(dirname "$0")" && pwd)
fail() {
	echo "sign: $1" >&2
	exit 1
}
. "$here/bundle.sh"
app=$1
dmg=$2

for name in GARAM_MAC_SIGNING_P12_BASE64 GARAM_MAC_SIGNING_P12_PASSWORD \
	GARAM_MAC_SIGNING_FINGERPRINT; do
	eval "test -n \"\${$name:-}\"" || fail "missing $name"
done
only_garam "$app"

umask 077
work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/signing.XXXXXX")
keychain=$work/signing.keychain-db
cleanup() {
	security delete-keychain "$keychain" >/dev/null 2>&1 || true
	rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

printf '%s' "$GARAM_MAC_SIGNING_P12_BASE64" | base64 --decode >"$work/developer-id.p12"
kpass=$(uuidgen)
security create-keychain -p "$kpass" "$keychain"
security set-keychain-settings -lut 3600 "$keychain"
security unlock-keychain -p "$kpass" "$keychain"
security import "$work/developer-id.p12" -k "$keychain" \
	-P "$GARAM_MAC_SIGNING_P12_PASSWORD" -T /usr/bin/codesign >/dev/null
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$kpass" \
	"$keychain" >/dev/null
security list-keychains -d user -s "$keychain" login.keychain-db
unset GARAM_MAC_SIGNING_P12_BASE64 GARAM_MAC_SIGNING_P12_PASSWORD

# One line of it reads: 1) <SHA-1> "Developer ID Application: <name> (<team>)"
security find-identity -v -p codesigning "$keychain" >"$work/identities"
line=$(grep -m1 '"Developer ID Application: ' "$work/identities") ||
	fail "the certificate gives no Developer ID Application identity"
identity=$(printf '%s\n' "$line" | awk '{print $2}')
name=$(printf '%s\n' "$line" | sed 's/^[^"]*"\(.*\)".*/\1/')
holder=${name#*: }
team=${holder##*(}
mask "$identity"
mask "$name"
mask "${holder% (*}"
mask "${team%)}"

# Inside out, each signed by itself: codesign's --deep would give what is
# inside the flags of what is around it.
sign() {
	codesign --force --timestamp --options runtime --sign "$identity" \
		--keychain "$keychain" "$@"
}
sign --entitlements "$here/entitlements.plist" "$app/Contents/MacOS/garam-desktop"
sign --entitlements "$here/entitlements.plist" "$app"

codesign --verify --strict --verbose=2 "$app" || fail "the signature does not verify"
codesign -d --entitlements - --xml "$app" >"$work/signed.plist"
# An empty set of entitlements can be read back as nothing at all.
test -s "$work/signed.plist" ||
	echo '<plist version="1.0"><dict/></plist>' >"$work/signed.plist"
plutil -convert xml1 -o "$work/signed.xml" "$work/signed.plist"
plutil -convert xml1 -o "$work/wanted.xml" "$here/entitlements.plist"
cmp -s "$work/signed.xml" "$work/wanted.xml" ||
	fail "the signed app's entitlements are not entitlements.plist"

codesign -d --extract-certificates="$work/certificate" "$app"
print() { printf '%s' "$1" | tr -d ': \n' | tr 'A-F' 'a-f'; }
signed=$(openssl dgst -sha256 -r "$work/certificate0")
test "$(print "${signed%% *}")" = "$(print "$GARAM_MAC_SIGNING_FINGERPRINT")" ||
	fail "the app is signed by another certificate than GARAM_MAC_SIGNING_FINGERPRINT names"
only_garam "$app"

mkdir "$work/image"
cp -R "$app" "$work/image/"
ln -s /Applications "$work/image/Applications"
# The size is given: hdiutil's estimate leaves too little room.
size=$(($(du -sm "$work/image" | cut -f1) + 50))
hdiutil create -volname garam -srcfolder "$work/image" -fs HFS+ -size "${size}m" -ov -format UDZO "$dmg"
codesign --force --timestamp --sign "$identity" --keychain "$keychain" "$dmg"
codesign --verify --strict --verbose=2 "$dmg" || fail "the disk image's signature does not verify"
echo "sign: signed the app and the disk image"
