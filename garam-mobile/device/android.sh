#!/bin/sh
# Runs the check app of the device keys on the emulator adb reaches and
# reads its answer from the log. It gives the emulator a screen lock,
# without which the phone keeps no approval key, and takes it away again,
# so it refuses to run on a phone.
#
# Usage: device/android.sh <apk>
set -eu

test "$(adb shell getprop ro.kernel.qemu | tr -d '\r')" = 1 ||
	test "$(adb shell getprop ro.boot.qemu | tr -d '\r')" = 1 ||
	{ echo 'android: not an emulator' >&2; exit 1; }
adb shell locksettings set-pin 1111
trap 'adb shell locksettings clear --old 1111' EXIT
adb shell input keyevent KEYCODE_WAKEUP
adb shell wm dismiss-keyguard
# A build signed by another key, as the run before may have left, is not
# replaced by this one.
adb uninstall sh.garam.mobile || true
adb install "$1"
adb logcat -c
adb shell am start -W -n sh.garam.mobile/.MainActivity
tries=90
while [ "$tries" -gt 0 ]; do
	log=$(adb logcat -d -s flutter:I)
	said=$(printf '%s\n' "$log" | grep -o 'garam-keys-check: .*' || true)
	test -z "$said" || break
	# A prompt is open. The one to be closed may take two presses, the
	# first closing only its keyboard. The other is given the PIN.
	if printf '%s\n' "$log" | grep -q 'garam-keys-asking-pin'; then
		if [ $((tries % 5)) = 0 ]; then
			adb shell input text 1111
			adb shell input keyevent KEYCODE_ENTER
		fi
	elif printf '%s\n' "$log" | grep -q 'garam-keys-asking-close'; then
		sleep 2
		adb logcat -d -s flutter:I | grep -qE 'garam-keys-(asking-pin|check: )' ||
			adb shell input keyevent KEYCODE_BACK
	fi
	tries=$((tries - 1))
	sleep 1
done
echo "${said:-android: the app said nothing}"
case $said in
'garam-keys-check: passed') ;;
*)
	adb logcat -d | grep -i 'flutter\|AndroidRuntime' | tail -n 40 >&2 || true
	exit 1
	;;
esac
