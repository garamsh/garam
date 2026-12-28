#!/bin/sh
# Installs a signed release APK on the emulator adb reaches, starts it and
# waits for the first screen. The APK and the app are removed however this
# ends.
#
# Usage: device/launch.sh <apk>
set -eu
apk=$1
trap 'rm -f "$apk"; adb uninstall sh.garam.mobile >/dev/null 2>&1 || true' EXIT
trap 'exit 1' INT TERM

test "$(adb shell getprop ro.kernel.qemu | tr -d '\r')" = 1 ||
	test "$(adb shell getprop ro.boot.qemu | tr -d '\r')" = 1 ||
	{ echo 'launch: not an emulator' >&2; exit 1; }
adb install "$apk" >/dev/null
adb logcat -c
adb shell am start -W -n sh.garam.mobile/.MainActivity >/dev/null
# The first screen asks garam which ways are on: its buttons, or that
# garam is not reached. Either is the app drawing.
tries=60
while [ "$tries" -gt 0 ]; do
	adb shell uiautomator dump /sdcard/screen.xml >/dev/null 2>&1 || true
	if adb shell cat /sdcard/screen.xml 2>/dev/null |
		grep -qE 'Sign in with a password|right now'; then
		echo 'launch: the first screen is up'
		exit 0
	fi
	tries=$((tries - 1))
	sleep 2
done
echo 'launch: the first screen did not come' >&2
adb logcat -d | grep -i 'flutter\|AndroidRuntime' | tail -n 40 >&2 || true
exit 1
