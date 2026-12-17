#!/bin/sh
# pacman's pre_remove, called on a removal alone; an upgrade runs
# pre_upgrade instead. The daemon of each person signed in, their own
# systemd --user service, is stopped (garam-bot ADR 0100).
set -eu

if [ -d /run/systemd/system ]; then
	for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
		systemctl --user --machine="$person@" stop garam-bot-daemon.service 2>/dev/null || true
	done
fi
