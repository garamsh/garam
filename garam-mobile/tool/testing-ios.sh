#!/bin/sh
# The test build for iPhone, on a Mac: the archive with remote use and
# its export for the store, signed for distribution. It is read and
# thrown away, never handed out. What is secret comes from the
# environment, and the keychain, the profile and every file made from
# them are removed however this ends. Where GARAM_LOCK_DIR names a
# directory, the .ipa is left there locked to GARAM_LOCK_CERTS
# (tool/lock.sh) and in no other form.
set -eu
cd "$(dirname "$0")/.."
tool/require-env.sh NUMBER APPLE_TEAM_ID APPLE_DIST_CERT_P12_BASE64 \
	APPLE_DIST_CERT_PASSWORD APPLE_PROFILE_BASE64
test -z "${GARAM_LOCK_DIR:-}" || tool/require-env.sh GARAM_LOCK_CERTS
version=$(tool/version.sh)

umask 077
work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/signing.XXXXXX")
keychain=$work/signing.keychain-db
profiles="$HOME/Library/Developer/Xcode/UserData/Provisioning Profiles"
installed=
cleanup() {
	security delete-keychain "$keychain" >/dev/null 2>&1 || true
	test -z "$installed" || rm -f "$installed"
	rm -rf "$work" ios/Flutter/Signing.xcconfig build/ios .dart_tool/flutter_build
}
trap cleanup EXIT
trap 'exit 1' INT TERM

printf '%s' "$APPLE_DIST_CERT_P12_BASE64" | base64 --decode >"$work/dist.p12"
printf '%s' "$APPLE_PROFILE_BASE64" | base64 --decode >"$work/profile.mobileprovision"

kpass=$(uuidgen)
security create-keychain -p "$kpass" "$keychain"
security set-keychain-settings -lut 3600 "$keychain"
security unlock-keychain -p "$kpass" "$keychain"
security import "$work/dist.p12" -k "$keychain" -P "$APPLE_DIST_CERT_PASSWORD" \
	-T /usr/bin/codesign -T /usr/bin/security >/dev/null
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$kpass" \
	"$keychain" >/dev/null
security list-keychains -d user -s "$keychain" login.keychain-db
# Flutter and Xcode, and all they run, are given none of these.
unset APPLE_DIST_CERT_P12_BASE64 APPLE_DIST_CERT_PASSWORD APPLE_PROFILE_BASE64

# The log of a public repository takes none of the names these carry.
mask() { echo "::add-mask::$1"; }
security find-identity -v -p codesigning "$keychain" \
	| sed -n 's/.*"\(.*\)".*/\1/p' >"$work/identities"
test -s "$work/identities" \
	|| { echo 'testing-ios: the certificate gives no signing identity' >&2; exit 1; }
while read -r identity; do
	mask "$identity"
	holder=${identity#*: }
	mask "${holder% (*}"
done <"$work/identities"
security cms -D -i "$work/profile.mobileprovision" >"$work/profile.plist" 2>/dev/null
plistbuddy=${PLISTBUDDY:-/usr/libexec/PlistBuddy}
profile=$("$plistbuddy" -c 'Print :Name' "$work/profile.plist")
uuid=$("$plistbuddy" -c 'Print :UUID' "$work/profile.plist")
mask "$profile"
mask "$uuid"
mkdir -p "$profiles"
installed="$profiles/$uuid.mobileprovision"
cp "$work/profile.mobileprovision" "$installed"

# Release.xcconfig is the app's target alone: a profile given to
# xcodebuild would be asked of every Swift package too.
cat >ios/Flutter/Signing.xcconfig <<EOF
CODE_SIGN_STYLE = Manual
CODE_SIGN_IDENTITY = Apple Distribution
CODE_SIGN_IDENTITY[sdk=iphoneos*] = Apple Distribution
PROVISIONING_PROFILE_SPECIFIER = $uuid
EOF
cat >"$work/export.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>method</key><string>app-store-connect</string>
	<key>signingStyle</key><string>manual</string>
	<key>teamID</key><string>$APPLE_TEAM_ID</string>
	<key>provisioningProfiles</key>
	<dict><key>sh.garam.mobile</key><string>$uuid</string></dict>
</dict>
</plist>
EOF

rm -rf .dart_tool/flutter_build
flutter build ios --config-only --release --no-codesign \
	--dart-define=GARAM_REMOTE=true \
	--build-name="$version" --build-number="$NUMBER"

# What Xcode says goes to a file, and only its errors to the log.
quietly() {
	step=$1
	shift
	if ! "$@" >"$work/xcode.log" 2>&1; then
		grep -E 'error|FAILED' "$work/xcode.log" | tail -n 40 >&2 || true
		echo "testing-ios: $step failed" >&2
		exit 1
	fi
}
quietly archive xcodebuild -workspace ios/Runner.xcworkspace -scheme Runner \
	-configuration Release -destination generic/platform=iOS \
	-archivePath "$work/Runner.xcarchive" -derivedDataPath "$work/derived" \
	-onlyUsePackageVersionsFromResolvedFile \
	DEVELOPMENT_TEAM="$APPLE_TEAM_ID" archive
test -z "$(git status --porcelain -- '*Package.resolved')" \
	|| { echo 'testing-ios: the Swift packages are not the ones committed' >&2; exit 1; }
quietly export xcodebuild -exportArchive -archivePath "$work/Runner.xcarchive" \
	-exportOptionsPlist "$work/export.plist" -exportPath "$work/export"

unzip -q "$work"/export/*.ipa -d "$work/ipa"
app=$work/ipa/Payload/Runner.app
# What codesign says names the holder, so it goes to a file.
codesign --verify --deep --strict "$app" >"$work/codesign" 2>&1 \
	|| { echo 'testing-ios: the app does not verify' >&2; exit 1; }
codesign --display --verbose=2 "$app" >"$work/signer" 2>&1 \
	|| { echo 'testing-ios: the signer could not be read' >&2; exit 1; }
grep -qxF "TeamIdentifier=$APPLE_TEAM_ID" "$work/signer" \
	|| { echo 'testing-ios: the app is not signed by the team' >&2; exit 1; }
grep -aqF sh.garam.mobile/device-keys "$app/Frameworks/App.framework/App" \
	|| { echo 'testing-ios: the app holds no remote use' >&2; exit 1; }
! grep -aqF garam-demo-data "$app/Frameworks/App.framework/App" \
	|| { echo 'testing-ios: the app holds the demo data' >&2; exit 1; }
echo "testing-ios: signed $version ($NUMBER)"
if test -n "${GARAM_LOCK_DIR:-}"; then
	mkdir -p "$GARAM_LOCK_DIR"
	tool/lock.sh "$work"/export/*.ipa "$GARAM_LOCK_DIR/garam-$version-$NUMBER.ipa.cms"
fi
