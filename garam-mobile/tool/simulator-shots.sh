#!/bin/sh
# Pictures of the demo app on an iPhone simulator, in Korean. First what a
# new install shows, screen by screen, in light at the usual text; then the
# chats in light and dark, at the usual and the largest text. Needs a Mac
# with Xcode.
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
# The home screen follows the system's language, which takes a restart.
xcrun simctl spawn "$device" defaults write -g AppleLanguages -array ko-KR
xcrun simctl spawn "$device" defaults write -g AppleLocale ko_KR
xcrun simctl shutdown "$device"
xcrun simctl bootstatus "$device" -b
xcrun simctl install "$device" "$app"
temp=$(xcrun simctl get_app_container "$device" "$bundle" data)/tmp
mkdir -p "$out" "$temp"

taken=0
# launch <scene>: the app on that screen of demo/scenes.dart, or on its
# chats where the scene is empty.
launch() {
	rm -f "$temp/garam-scene" "$temp/garam-scene-reached"
	test -z "$1" || printf '%s' "$1" >"$temp/garam-scene"
	xcrun simctl launch \
		--terminate-running-process "$device" "$bundle" \
		-AppleLanguages '(ko)' -AppleLocale ko_KR
}
# shot <name>
shot() {
	xcrun simctl io "$device" screenshot "$out/$1.png"
	taken=$((taken + 1))
}

xcrun simctl ui "$device" appearance light
xcrun simctl ui "$device" content_size large
sleep 10
shot 01-home-screen
# The launch screen stays while a debug build is still starting.
launch signin
sleep 1
shot 02-launch

number=3
for scene in signin password signed-in home-empty chat-empty cowork-empty \
	home chats chat devices scan confirm linked; do
	launch "$scene"
	# A debug build draws its first screen some seconds after the launch
	# returns, and a scene then presses its way on.
	sleep 20
	test "$(cat "$temp/garam-scene-reached" 2>/dev/null)" = "$scene" || {
		echo "simulator-shots: $scene was not reached" >&2
		exit 1
	}
	shot "$(printf '%02d' "$number")-$scene"
	number=$((number + 1))
done

for appearance in light dark; do
	for size in large "$largest"; do
		xcrun simctl ui "$device" appearance "$appearance"
		xcrun simctl ui "$device" content_size "$size"
		launch ''
		sleep 20
		name=$appearance
		test "$size" = large || name=$appearance-largest
		shot "chat-$name"
	done
done
xcrun simctl shutdown "$device"
echo "simulator-shots: $taken pictures in $out"
