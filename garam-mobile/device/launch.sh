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
# The app lock is on from the start and this emulator has no screen lock,
# so the app asks for one. A phone that has one shows the first screen:
# its buttons, or that garam is not reached. Each is the app drawing.
tries=60
while [ "$tries" -gt 0 ]; do
	adb shell uiautomator dump /sdcard/screen.xml >/dev/null 2>&1 || true
	if adb shell cat /sdcard/screen.xml 2>/dev/null |
		grep -qE 'Set a screen lock|Sign in with a password|right now'; then
		echo 'launch: the first screen is up'
		exit 0
	fi
	tries=$((tries - 1))
	sleep 2
done
echo 'launch: the first screen did not come' >&2
# What is on the screen, and what the app itself logged. The dumps above
# fill the log, so it is read by the app's process. The job holds no
# secret and nobody is signed in.
echo 'launch: on the screen:' >&2
adb shell cat /sdcard/screen.xml 2>/dev/null |
	grep -oE '(package|text|content-desc)="[^"]+"' | sort -u >&2 || true
pid=$(adb shell pidof sh.garam.mobile | tr -d '\r' || true)
if [ -n "$pid" ]; then
	echo 'launch: the app logged:' >&2
	adb logcat -d --pid="$pid" | tail -n 80 >&2 || true
else
	echo 'launch: the app is not running' >&2
	adb logcat -d -s AndroidRuntime:E >&2 || true
fi
exit 1
