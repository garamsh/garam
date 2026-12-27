#!/bin/sh
# Runs the check app on the Android device or emulator adb reaches and
# reads its answer from the log.
#
# Usage: device/android.sh <apk>
set -eu

adb install -r "$1"
adb logcat -c
adb shell am start -W -n sh.garam.mobile/.MainActivity
tries=60
while [ "$tries" -gt 0 ]; do
	said=$(adb logcat -d -s flutter:I | grep -o 'garam-remote-check: .*' || true)
	test -z "$said" || break
	tries=$((tries - 1))
	sleep 1
done
echo "${said:-android: the app said nothing}"
case $said in
'garam-remote-check: passed '*) ;;
*)
	adb logcat -d | grep -i 'flutter\|AndroidRuntime' | tail -n 40 >&2 || true
	exit 1
	;;
esac
