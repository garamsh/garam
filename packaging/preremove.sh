#!/bin/sh
# The `garam` bundle's pre_remove: a removal turns the daemon off for
# every account (ADR-0359) and stops the daemon of each
# person signed in, their own systemd --user service (garam-bot ADR
# 0100). dpkg passes "remove" and rpm 0 on a removal; an upgrade keeps
# them running.
set -eu

case "${1:-}" in
remove | 0)
	# The daemon is no longer on for any account (ADR-0359).
	systemctl --global disable garam-bot-daemon.service 2>/dev/null || true
	if [ -d /run/systemd/system ]; then
		for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
			systemctl --user --machine="$person@" stop garam-bot-daemon.service 2>/dev/null || true
		done
	fi
	;;
esac
