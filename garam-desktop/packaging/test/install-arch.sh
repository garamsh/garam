#!/bin/sh
# Installs the Arch package given as $1 in a container that runs no
# systemd and checks what it installs, without starting the app. The
# libraries the app links are assumed installed, so the check is of
# the package and not of Arch's copies of them. garam-desktop's
# `test-package-arch` runs it; it changes the machine it runs on.
set -eu

package=$1
desktop=/usr/share/applications/garam-desktop.desktop
icon=/usr/share/icons/hicolor/scalable/apps/garam-desktop.svg

fail() {
	echo "install test: $*" >&2
	exit 1
}

pacman -U --noconfirm \
	--assume-installed gtk4 \
	--assume-installed webkitgtk-6.0 \
	--assume-installed libsoup3 \
	"$package"

for file in /usr/bin/garam-desktop "$desktop" "$icon"; do
	[ -e "$file" ] || fail "$file is not installed"
done
[ -x /usr/bin/garam-desktop ] || fail "/usr/bin/garam-desktop is not executable"

grep -qx 'Type=Application' "$desktop" || fail "the desktop entry names no type"
grep -qx 'Exec=garam-desktop %u' "$desktop" || fail "the desktop entry runs another command"
grep -qx 'MimeType=x-scheme-handler/garam;' "$desktop" || fail "the desktop entry takes no garam address"
grep -qx 'Name=garam' "$desktop" || fail "the desktop entry names another app"

info=$(pacman -Qip "$package")
for dep in gtk4 webkitgtk-6.0 libsoup3; do
	printf '%s\n' "$info" | grep -q "$dep" || fail "$dep is not a dependency"
done
printf '%s\n' "$info" | grep -q garam-bot-daemon || fail "garam-bot-daemon is not an optional dependency"
printf '%s\n' "$info" | grep -q gst-libav || fail "gst-libav is not an optional dependency"
! printf '%s\n' "$info" | grep -q garam-connector || fail "garam-connector is an optional dependency"

echo "install test: $package passed"
