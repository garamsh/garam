#!/bin/sh
# pacman's post_upgrade: the files are replaced, so the daemon of each
# person signed in takes the new binaries (garam-bot ADR 0100). An
# upgrade from a release that carried the host connector stops its
# service and no longer enables it (ADR-0331); its account and state are
# left, as packaging/README.md says.
set -eu

systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf

if [ -d /run/systemd/system ]; then
	systemctl stop garam-connector.service 2>/dev/null || true
fi
rm -f /etc/systemd/system/multi-user.target.wants/garam-connector.service

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
	for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
		systemctl --user --machine="$person@" daemon-reload 2>/dev/null || true
		systemctl --user --machine="$person@" try-restart garam-bot-daemon.service 2>/dev/null || true
	done
fi
