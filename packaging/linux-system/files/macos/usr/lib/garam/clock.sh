#!/bin/sh
# Sets the clock to the PC's, which the machine's real-time clock is, wherever the two are apart. This
# Linux stands still while the PC sleeps, and its own clock with it. Until it is set the bridge takes
# no address of the PC's, and no bot reaches anything (ADR-0477 decision 31).
set -eu

rtc=/sys/class/rtc/rtc0/since_epoch

while :; do
	read -r pc <"$rtc"
	apart=$(($(date +%s) - pc))
	if [ "$apart" -gt 2 ] || [ "$apart" -lt -2 ]; then
		date -s "@$pc" >/dev/null
		echo "the clock was $apart seconds from the PC's and is set"
	fi
	sleep 1
done
