#!/bin/sh
# pacman's post_upgrade: the files are replaced, so the running
# services take the new binaries, the daemon of each person signed in
# included (garam-bot ADR 0100). The services are left as the person
# set them.
set -eu

systemd-sysusers /usr/lib/sysusers.d/garam-connector.conf
systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
	systemctl try-restart garam-connector.service
	for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
		systemctl --user --machine="$person@" daemon-reload 2>/dev/null || true
		systemctl --user --machine="$person@" try-restart garam-bot-daemon.service 2>/dev/null || true
	done
fi
