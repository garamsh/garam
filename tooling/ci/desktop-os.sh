#!/bin/sh
# desktop-os checks the desktop app on the system it runs on, macOS or
# Windows: what each system does of its own is tested there, the app is
# built, it is started and pictured, and it is packaged: a disk image on
# macOS, an MSIX package on Windows, neither signed for anyone to
# install. A Linux runner reaches none of this (ci.md §One entry point
# per task).
#
# Usage: tooling/ci/desktop-os.sh, from the repository root, with the
# page already built in garam-desktop/frontend/dist. The picture of the
# first screen is left at garam-desktop/packaging/out/first-screen.png,
# and the package beside it. VERSION is the release's, x.y.z,
# x.y.z-dev.N or x.y.z-rc.N, where one is built: the programs say it
# whole, and a bundle or package manifest takes its numbers alone.
#
# On macOS it keeps and forgets values in the Keychain of whoever runs
# it, and starts the app for them, so it is a runner's to run.

set -eu

# The packages whose tests are each system's own, apart by a space.
packages='./internal/secretservice/ ./internal/folders/ ./internal/instance/ ./internal/store/ ./internal/account/ ./internal/tokenbroker/ ./internal/document/disk/ ./internal/bridge/ ./internal/egress/ ./internal/thispc/ ./internal/holder/ ./internal/linuxsetup/ ./internal/wsl/ ./internal/remote/localauth/'

fail() { echo "desktop-os: $*" >&2; exit 1; }

# VERSION goes into the linker's flags: a space or a line break in it
# would add a flag.
if test -n "${VERSION:-}"; then
	sh "$(dirname "$0")/../release-version.sh" "v$VERSION" >/dev/null 2>&1 ||
		fail "VERSION is not x.y.z, x.y.z-dev.N or x.y.z-rc.N"
fi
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
version=${VERSION:-0.0.1}
# macOS and Windows take numbers and dots for the version of a bundle and
# of a package.
numbers=${version%%-*}
stamp=${VERSION:+-X github.com/garamsh/garam/garam-desktop/internal/app.Version=$VERSION}
# Go links a .syso file beside the command into the build its name
# names, which is how the Windows executable takes its icon.
go run ./packaging/icons -svg packaging/garam-desktop.svg -out "$out/icons" -syso cmd/garam-desktop/rsrc_windows_amd64.syso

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
	# What a Mac brings of that Linux, whose files it opens in a way of its own.
	go test -count=1 -timeout 1m -run '^Test(LinuxSystems|Look|Bring_(Takes|Leaves|Names|Keeps|Removes)|System|Before|Answered|LinuxPrograms|Linux)_' ./internal/update/
	# What remote use keeps in a Mac's Keychain.
	go test -count=1 -timeout 2m ./internal/remote/keyring/
	# What the signing reads of a profile and of a signature, by the tools of
	# a Mac. The rest of it is tested on Linux against tools that are not.
	go test -count=1 -timeout 2m -run '^TestOnAMac_' ./packaging/macos/
fi

if test "$os" = windows; then
	# How the folder of garam's Linux is locked, measured and read there.
	go test -count=1 -timeout 1m -run '^TestOnWindows_' ./internal/update/
	GOARCH=amd64 CGO_ENABLED=0 go build -tags production -trimpath -buildvcs=false -ldflags="-w -s -H windowsgui $stamp" \
		-o "$out/garam-desktop.exe" ./cmd/garam-desktop
	echo "desktop-os: built $out/garam-desktop.exe"
	powershell -NoProfile -ExecutionPolicy Bypass -File ../tooling/ci/desktop-smoke.ps1 \
		-Exe "$out/garam-desktop.exe" -Shot "$out/first-screen.png"
	package=$out/msix
	rm -rf "$package"
	mkdir -p "$package/Assets"
	cp "$out/garam-desktop.exe" "$package/"
	cp "$out/icons/"*.png "$package/Assets/"
	. packaging/windows/identity.env
	sed -e "s|@VERSION@|$numbers|" \
		-e "s|@IDENTITY_NAME@|$IDENTITY_NAME|" \
		-e "s|@IDENTITY_PUBLISHER@|$IDENTITY_PUBLISHER|" \
		-e "s|@PUBLISHER_DISPLAY_NAME@|$PUBLISHER_DISPLAY_NAME|" \
		packaging/windows/AppxManifest.xml >"$package/AppxManifest.xml"
	# The newest makeappx of the Windows SDKs installed here. Its flags
	# start with a slash, which this shell would read as a path.
	makeappx=$(ls -d "/c/Program Files (x86)/Windows Kits/10/bin/"*/x64/makeappx.exe | sort -V | tail -1)
	MSYS_NO_PATHCONV=1 "$makeappx" pack /o /d "$(cygpath -w "$package")" /p "$(cygpath -w "$out/garam.msix")"
	echo "desktop-os: packaged $out/garam.msix"
	exit
fi

# macOS shows the window of an app bundle alone, signed for this Mac and
# no other.
app=$out/garam.app
rm -rf "$app"
mkdir -p "$app/Contents/MacOS"
GOARCH=arm64 go build -tags production -trimpath -buildvcs=false -ldflags="-w -s $stamp" -o "$app/Contents/MacOS/garam-desktop" ./cmd/garam-desktop
mkdir -p "$app/Contents/Resources"
cp "$out/icons/garam.icns" "$app/Contents/Resources/"
cp -R packaging/licenses "$app/Contents/Resources/"
sed "s/@VERSION@/$numbers/g" packaging/macos/Info.plist >"$app/Contents/Info.plist"
# That program is an app of its own in this one, as a login item is, so that
# it carries a provisioning profile once it is signed for others.
holder=$app/Contents/Library/LoginItems/garam-linux-holder.app
mkdir -p "$holder/Contents/MacOS"
GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags="-w -s -X main.version=$version" \
	-o "$holder/Contents/MacOS/garam-linux-holder" ./cmd/garam-linux-holder
sed "s/@VERSION@/$numbers/g" packaging/macos/linux-holder/Info.plist >"$holder/Contents/Info.plist"
codesign -s - -f --entitlements packaging/garam-linux-holder.entitlements "$holder"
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
image=$out/image
rm -rf "$image"
mkdir -p "$image"
cp -R "$app" "$image/"
ln -s /Applications "$image/Applications"
# hdiutil's own estimate of the size leaves too little room on a runner
# ("No space left on device"), so the size is given, with room to spare.
# What is free is compressed away.
size=$(($(du -sm "$image" | cut -f1) + 50))
hdiutil create -volname garam -srcfolder "$image" -fs HFS+ -size "${size}m" -ov -format UDZO "$out/garam.dmg"
echo "desktop-os: packaged garam-desktop/$out/garam.dmg"
echo "desktop-os: the app ran for 20 seconds, pictured at garam-desktop/$out/first-screen.png"
