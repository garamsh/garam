#!/bin/sh
# Sends a signed .ipa to App Store Connect, for TestFlight, with altool,
# Apple's own uploader, and a key that only uploads (ADR-0524). The key
# is written where altool looks for it and removed however this ends.
# It names no group and no submission.
#
# Usage: tool/store-upload-ios.sh <.ipa>
set -eu
"$(dirname "$0")/require-env.sh" APPSTORE_UPLOAD_KEY_P8 \
	APPSTORE_UPLOAD_KEY_ID APPSTORE_UPLOAD_ISSUER_ID
ipa=$1
test -f "$ipa" || { echo 'store-upload-ios: there is no app to upload' >&2; exit 1; }

umask 077
work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/upload.XXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 1' INT TERM
printf '%s\n' "$APPSTORE_UPLOAD_KEY_P8" >"$work/AuthKey_$APPSTORE_UPLOAD_KEY_ID.p8"
unset APPSTORE_UPLOAD_KEY_P8

# What altool says names the account, so it goes to a file, and only its
# errors to the log.
if ! API_PRIVATE_KEYS_DIR="$work" xcrun altool --upload-app -f "$ipa" -t ios \
	--apiKey "$APPSTORE_UPLOAD_KEY_ID" \
	--apiIssuer "$APPSTORE_UPLOAD_ISSUER_ID" >"$work/altool.log" 2>&1; then
	grep -E 'ERROR|error:' "$work/altool.log" | tail -n 20 >&2 || true
	echo 'store-upload-ios: the upload failed' >&2
	exit 1
fi
echo 'store-upload-ios: uploaded to App Store Connect'
