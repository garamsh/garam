#!/bin/sh
# Pictures of the demo app on an iPhone simulator, in Korean: light and
# dark, at the usual and the largest text. Needs a Mac with Xcode.
#
# Usage: tool/simulator-shots.sh <Runner.app> <output folder>
set -eu

app=$1
out=$2
bundle=sh.garam.mobile
largest=accessibility-extra-extra-extra-large

device=$(xcrun simctl list devices available |
	sed -n 's/^ *iPhone[^(]*(\([0-9A-F-]\{36\}\)).*/\1/p' | head -n 1)
test -n "$device" || { echo 'simulator-shots: no iPhone simulator' >&2; exit 1; }
xcrun simctl bootstatus "$device" -b
xcrun simctl install "$device" "$app"
mkdir -p "$out"

taken=0
for appearance in light dark; do
	for size in large "$largest"; do
		xcrun simctl ui "$device" appearance "$appearance"
		xcrun simctl ui "$device" content_size "$size"
		xcrun simctl launch --terminate-running-process "$device" "$bundle" \
			-AppleLanguages '(ko)' -AppleLocale ko_KR
		# A debug build draws its first screen some seconds after
		# the launch returns.
		sleep 20
		name=$appearance
		test "$size" = large || name=$appearance-largest
		xcrun simctl io "$device" screenshot "$out/chat-$name.png"
		taken=$((taken + 1))
	done
done
xcrun simctl shutdown "$device"
echo "simulator-shots: $taken pictures in $out"
