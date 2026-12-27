#!/bin/sh
# Runs the check app of the device keys on an iPhone simulator and reads
# what it writes to its output. Needs a Mac with Xcode.
#
# Usage: device/ios.sh <Runner.app>
set -eu

device=$(xcrun simctl list devices available |
	sed -n 's/^ *iPhone[^(]*(\([0-9A-F-]\{36\}\)).*/\1/p' | head -n 1)
test -n "$device" || { echo 'ios: no iPhone simulator' >&2; exit 1; }
xcrun simctl bootstatus "$device" -b
xcrun simctl install "$device" "$1"
# It returns once the app ends.
said=$(xcrun simctl launch --console-pty "$device" sh.garam.mobile | tr -d '\r')
echo "$said"
printf '%s\n' "$said" | grep -q 'garam-keys-check: passed'
