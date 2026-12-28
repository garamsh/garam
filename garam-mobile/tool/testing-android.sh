#!/bin/sh
# The test build for Android: the release bundle with remote use, signed
# with the upload key, read and then thrown away unless locked (below). What
# is secret comes from the environment, and every file made from it is
# removed however this ends. Where GARAM_LAUNCH_APK names a path, the same
# build is left there as an APK for device/launch.sh, which removes it.
# Where GARAM_LOCK_DIR names a directory, the bundle is left there locked
# to GARAM_LOCK_CERTS (tool/lock.sh) and in no other form.
set -eu
cd "$(dirname "$0")/.."
tool/require-env.sh NUMBER GARAM_UPLOAD_KEYSTORE_BASE64 \
	GARAM_UPLOAD_KEYSTORE_PASSWORD GARAM_UPLOAD_KEY_ALIAS \
	GARAM_UPLOAD_KEY_PASSWORD GARAM_UPLOAD_CERT_SHA256 \
	GARAM_FIREBASE_CONFIG_JSON
test -z "${GARAM_LOCK_DIR:-}" || tool/require-env.sh GARAM_LOCK_CERTS
version=$(tool/version.sh)

umask 077
work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/signing.XXXXXX")
trap 'rm -rf "$work" build/app .dart_tool/flutter_build' EXIT
trap 'exit 1' INT TERM
printf '%s' "$GARAM_UPLOAD_KEYSTORE_BASE64" | base64 --decode >"$work/upload.keystore"
printf '%s' "$GARAM_FIREBASE_CONFIG_JSON" >"$work/google-services.json"

rm -rf .dart_tool/flutter_build
env -u GARAM_UPLOAD_KEYSTORE_BASE64 -u GARAM_FIREBASE_CONFIG_JSON \
	-u GARAM_UPLOAD_CERT_SHA256 \
	GARAM_UPLOAD_KEYSTORE="$work/upload.keystore" \
	GARAM_FIREBASE_CONFIG="$work/google-services.json" \
	flutter build appbundle --release --dart-define=GARAM_REMOTE=true \
	--build-name="$version" --build-number="$NUMBER"

aab=build/app/outputs/bundle/release/app-release.aab
unzip -p "$aab" 'base/lib/*/libapp.so' >"$work/libapp.so"
grep -aqF sh.garam.mobile/device-keys "$work/libapp.so" \
	|| { echo 'testing-android: the bundle holds no remote use' >&2; exit 1; }
! grep -aqF garam-demo-data "$work/libapp.so" \
	|| { echo 'testing-android: the bundle holds the demo data' >&2; exit 1; }
# The bundle's signer is the upload key: its certificate's SHA-256, with
# or without the colons keytool prints, against the one expected. What
# keytool says names the holder, so it goes to a file.
jarsigner -verify "$aab" >"$work/jarsigner" 2>&1 \
	|| { echo 'testing-android: the bundle does not verify' >&2; exit 1; }
keytool -J-Duser.language=en -printcert -jarfile "$aab" >"$work/signer" 2>&1 \
	|| { echo 'testing-android: the signer could not be read' >&2; exit 1; }
plain() { tr -d ': \n' | tr 'a-f' 'A-F'; }
signer=$(sed -n 's/^[[:space:]]*SHA256:[[:space:]]*//p' "$work/signer" | head -n 1 | plain)
expected=$(printf '%s' "$GARAM_UPLOAD_CERT_SHA256" | plain)
test "$signer" = "$expected" \
	|| { echo 'testing-android: the bundle is not signed with the expected certificate' >&2; exit 1; }
echo "testing-android: signed $version ($NUMBER)"
if test -n "${GARAM_LOCK_DIR:-}"; then
	mkdir -p "$GARAM_LOCK_DIR"
	tool/lock.sh "$aab" "$GARAM_LOCK_DIR/garam-$version-$NUMBER.aab.cms"
fi

test -n "${GARAM_LAUNCH_APK:-}" || exit 0
rm -rf .dart_tool/flutter_build
env -u GARAM_UPLOAD_KEYSTORE_BASE64 -u GARAM_FIREBASE_CONFIG_JSON \
	-u GARAM_UPLOAD_CERT_SHA256 \
	GARAM_UPLOAD_KEYSTORE="$work/upload.keystore" \
	GARAM_FIREBASE_CONFIG="$work/google-services.json" \
	flutter build apk --release --target-platform android-x64 \
	--dart-define=GARAM_REMOTE=true \
	--build-name="$version" --build-number="$NUMBER"
cp build/app/outputs/flutter-apk/app-release.apk "$GARAM_LAUNCH_APK"
