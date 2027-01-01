#!/bin/sh
# Signs garam.app with the Developer ID Application certificate and puts
# it in a signed disk image, on a Mac. The app and the program in it that
# holds garam's Linux each get the provisioning profile of their bundle
# ID, by which they share the keychain's item (ADR-0477 decision 38). It
# builds nothing and runs nothing of the app: what holds the key is this
# script and the system's tools. The keychain and every file made from
# the secrets are removed however it ends.
#
# Usage: sign.sh <garam.app> <garam.dmg to write>
set -eu
here=$(cd "$(dirname "$0")" && pwd)
fail() {
	echo "sign: $1" >&2
	exit 1
}
. "$here/bundle.sh"
. "$here/profile.sh"
app=$1
dmg=$2

for name in GARAM_MAC_SIGNING_P12_BASE64 GARAM_MAC_SIGNING_P12_PASSWORD \
	GARAM_MAC_SIGNING_FINGERPRINT GARAM_MAC_PROFILE_APP_BASE64 \
	GARAM_MAC_PROFILE_LINUX_BASE64; do
	eval "test -n \"\${$name:-}\"" || fail "missing $name"
done
only_garam "$app"
holder_app=$app/$holder_in_app
test -f "$holder_app/Contents/MacOS/garam-linux-holder" ||
	fail "the app holds no program that holds garam's Linux"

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
printf '%s' "$GARAM_MAC_PROFILE_APP_BASE64" | base64 --decode >"$work/app.provisionprofile"
printf '%s' "$GARAM_MAC_PROFILE_LINUX_BASE64" | base64 --decode >"$work/linux.provisionprofile"
kpass=$(uuidgen)
security create-keychain -p "$kpass" "$keychain"
security set-keychain-settings -lut 3600 "$keychain"
security unlock-keychain -p "$kpass" "$keychain"
security import "$work/developer-id.p12" -k "$keychain" \
	-P "$GARAM_MAC_SIGNING_P12_PASSWORD" -T /usr/bin/codesign >/dev/null
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$kpass" \
	"$keychain" >/dev/null
security list-keychains -d user -s "$keychain" login.keychain-db
unset GARAM_MAC_SIGNING_P12_BASE64 GARAM_MAC_SIGNING_P12_PASSWORD \
	GARAM_MAC_PROFILE_APP_BASE64 GARAM_MAC_PROFILE_LINUX_BASE64

# One line of it reads: 1) <SHA-1> "Developer ID Application: <name> (<team>)"
security find-identity -v -p codesigning "$keychain" >"$work/identities"
line=$(grep -m1 '"Developer ID Application: ' "$work/identities") ||
	fail "the certificate gives no Developer ID Application identity"
identity=$(printf '%s\n' "$line" | awk '{print $2}')
name=$(printf '%s\n' "$line" | sed 's/^[^"]*"\(.*\)".*/\1/')
holder=${name#*: }
team=${holder##*(}
team=${team%)}
mask "$identity"
mask "$name"
mask "${holder% (*}"
mask "$team"
case $team in
'' | *[!A-Z0-9]*) fail "the certificate names no team" ;;
esac

group=$team.sh.garam.desktop.logins
profile_fits "$work/app.provisionprofile" sh.garam.desktop "$group" "$GARAM_MAC_SIGNING_FINGERPRINT"
profile_fits "$work/linux.provisionprofile" sh.garam.desktop.linux "$group" "$GARAM_MAC_SIGNING_FINGERPRINT"
bundle_is "$app" sh.garam.desktop
bundle_is "$holder_app" sh.garam.desktop.linux
cp "$work/app.provisionprofile" "$app/Contents/embedded.provisionprofile"
cp "$work/linux.provisionprofile" "$holder_app/Contents/embedded.provisionprofile"
sed "s/@TEAM@/$team/g" "$here/entitlements.plist" >"$work/app.entitlements"
sed "s/@TEAM@/$team/g" "$here/linux-holder/entitlements.plist" >"$work/linux.entitlements"

# Inside out, each signed by itself: codesign's --deep would give what is
# inside the flags of what is around it.
sign() {
	codesign --force --timestamp --options runtime --sign "$identity" \
		--keychain "$keychain" "$@"
}
sign --entitlements "$work/linux.entitlements" "$holder_app/Contents/MacOS/garam-linux-holder"
sign --entitlements "$work/linux.entitlements" "$holder_app"
sign --entitlements "$work/app.entitlements" "$app/Contents/MacOS/garam-desktop"
sign --entitlements "$work/app.entitlements" "$app"

# --deep reads what is inside too, which it does not do of itself.
codesign --verify --strict --deep --verbose=2 "$app" || fail "the signature does not verify"

# signed_with holds the entitlements of the signed bundle $1 to the file
# $2, and its certificate to the fingerprint.
signed_with() {
	entitled "$1" "$2"
	hardened "$1"
	codesign -d --extract-certificates="$work/certificate" "$1"
	signed=$(openssl dgst -sha256 -r "$work/certificate0")
	test "$(fingerprint "${signed%% *}")" = "$(fingerprint "$GARAM_MAC_SIGNING_FINGERPRINT")" ||
		fail "the app is signed by another certificate than GARAM_MAC_SIGNING_FINGERPRINT names"
}
signed_with "$holder_app" "$work/linux.entitlements"
signed_with "$app" "$work/app.entitlements"
only_garam "$app"

# Whoever installs the app is to read it: what was made here, the profiles
# and what codesign wrote among them, has the modes of this umask.
chmod -R u=rwX,go=rX "$app"
mkdir -m 755 "$work/image"
cp -Rp "$app" "$work/image/"
ln -s /Applications "$work/image/Applications"
# The size is given: hdiutil's estimate leaves too little room.
size=$(($(du -sm "$work/image" | cut -f1) + 50))
hdiutil create -volname garam -srcfolder "$work/image" -fs HFS+ -size "${size}m" -ov -format UDZO "$dmg"
codesign --force --timestamp --sign "$identity" --keychain "$keychain" "$dmg"
codesign --verify --strict --verbose=2 "$dmg" || fail "the disk image's signature does not verify"
echo "sign: signed the app and the disk image"
