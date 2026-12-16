#!/bin/sh
# pacman's post_upgrade: the files are replaced, so the daemon of each person signed in takes the new
# binary (ADR 0100).
set -eu

systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf

if [ -d /run/systemd/system ]; then
	for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
		systemctl --user --machine="$person@" daemon-reload 2>/dev/null || true
		systemctl --user --machine="$person@" try-restart garam-bot-daemon.service 2>/dev/null || true
	done
fi
