#!/bin/sh
# desktop-os checks the desktop app on the system it runs on, macOS or
# Windows: what each system does of its own is tested there, the app is
# built, and it is started and pictured. A Linux runner reaches none of
# this (ci.md §One entry point per task).
#
# Usage: tooling/ci/desktop-os.sh, from the repository root, with the
# page already built in garam-desktop/frontend/dist. The picture of the
# first screen is left at garam-desktop/packaging/out/first-screen.png.
#
# On macOS it keeps and forgets values in the Keychain of whoever runs
# it, and starts the app for them, so it is a runner's to run.

set -eu

# The packages whose tests are each system's own, apart by a space.
packages='./internal/secretservice/ ./internal/folders/ ./internal/instance/ ./internal/store/ ./internal/account/ ./internal/tokenbroker/ ./internal/document/disk/ ./internal/bridge/ ./internal/egress/ ./internal/thispc/ ./internal/holder/'

fail() { echo "desktop-os: $*" >&2; exit 1; }

test -f garam-desktop/frontend/dist/index.html ||
	fail "no page in garam-desktop/frontend/dist — build it first: make -C garam-desktop/frontend install build"
os=$(go env GOOS)
case $os in
darwin | windows) ;;
*) fail "this checks macOS and Windows, not $os" ;;
esac

cd garam-desktop
out=packaging/out
mkdir -p "$out"

# The Keychain waits on a person for as long as they take, so a prompt
# ends as a failure and not as a job that hangs. A Windows runner writes
# to its disk slowly: the database's tests take over two minutes there.
echo "desktop-os: testing $(echo "$packages" | wc -w | tr -d ' ') packages on $os: $packages"
# shellcheck disable=SC2086
go test -count=1 -timeout 6m $packages
# Cowork's files are written over one another by a rename.
go test -count=1 -timeout 3m -run '^TestCoworkFiles' ./internal/app/

# macOS makes the machine of garam's Linux for a program that is signed for
# it alone, so that test is signed as the program is.
if test "$os" = darwin; then
	go test -c -o "$out/holder.test" ./internal/holder/
	codesign -s - -f --entitlements packaging/garam-linux-holder.entitlements "$out/holder.test"
	GARAM_TEST_ENTITLED=1 "$out/holder.test" -test.count=1 -test.timeout 1m -test.v -test.run '^TestNewVM_IsOneThatMacOSTakes$'
fi

if test "$os" = windows; then
	CGO_ENABLED=0 go build -tags production -trimpath -buildvcs=false -ldflags='-w -s -H windowsgui' \
		-o "$out/garam-desktop.exe" ./cmd/garam-desktop
	echo "desktop-os: built $out/garam-desktop.exe"
	powershell -NoProfile -ExecutionPolicy Bypass -File ../tooling/ci/desktop-smoke.ps1 \
		-Exe "$out/garam-desktop.exe" -Shot "$out/first-screen.png"
	exit
fi

# macOS shows the window of an app bundle alone, signed for this Mac and
# no other.
app=$out/garam.app
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp -R packaging/licenses "$app/Contents/Resources/"
go build -tags production -trimpath -buildvcs=false -ldflags='-w -s' -o "$app/Contents/MacOS/garam-desktop" ./cmd/garam-desktop
printf '%s' '<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>sh.garam.desktop</string><key>CFBundleName</key><string>garam</string><key>CFBundleExecutable</key><string>garam-desktop</string><key>CFBundlePackageType</key><string>APPL</string><key>NSHighResolutionCapable</key><true/></dict></plist>' >"$app/Contents/Info.plist"
codesign -s - -f "$app"
echo "desktop-os: built $app"
log=$PWD/$out/app.log
open --stdout "$log" --stderr "$log" "$app"
sleep 20
if ! pgrep -x garam-desktop >/dev/null; then
	cat "$log" >&2 || true
	fail "the app is not running 20 seconds after it was opened"
fi
screencapture -x "$out/first-screen.png"
pkill -x garam-desktop
echo "desktop-os: the app ran for 20 seconds, pictured at garam-desktop/$out/first-screen.png"
