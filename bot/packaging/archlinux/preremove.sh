#!/bin/sh
# pacman's pre_remove, called on a removal alone; an upgrade runs pre_upgrade. Each person's daemon
# is their own systemd --user service (ADR 0100), stopped for each person signed in.
set -eu

if [ -d /run/systemd/system ]; then
	for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
		systemctl --user --machine="$person@" stop garam-bot-daemon.service 2>/dev/null || true
		# Its Bots' workspaces, which run on without it (garam ADR-0395).
		systemctl --user --machine="$person@" stop garam-bots.slice 2>/dev/null || true
	done
fi
