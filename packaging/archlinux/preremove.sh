#!/bin/sh
# pacman's pre_remove, called on a removal alone; an upgrade runs
# pre_upgrade instead. The connector is stopped and disabled, and the
# daemon of each person signed in, their own systemd --user service,
# stopped (garam-bot ADR 0100).
set -eu

if [ -d /run/systemd/system ]; then
	systemctl disable --now garam-connector.service
	for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
		systemctl --user --machine="$person@" stop garam-bot-daemon.service 2>/dev/null || true
	done
fi
