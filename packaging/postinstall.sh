#!/bin/sh
# The `garam` bundle's post_install (ADR-0217): the union of the
# connector's and the daemon's. The first install enables and starts
# the connector so no `systemctl` command is left to the person
# (garam#2235 decision 3). The daemon is each person's own systemd
# --user service, which the desktop app enables and starts (garam-bot
# ADR 0100), so the package makes no account for it and starts none.
set -eu

# The connector's account is systemd-sysusers', the directories under
# /etc are systemd-tmpfiles'; the connector's and the daemon's files
# serve the bundle as they serve their own packages.
systemd-sysusers /usr/lib/sysusers.d/garam-connector.conf
systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf

# A first install: Debian passes "configure" with no earlier version,
# rpm passes 1.
first=
case "${1:-}" in
configure) [ -n "${2:-}" ] || first=yes ;;
1) first=yes ;;
esac

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
	if [ -n "$first" ]; then
		systemctl enable --now garam-connector.service
	else
		# An upgrade: the running services take the new binaries, the
		# daemon of each person signed in included.
		systemctl try-restart garam-connector.service
		for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
			systemctl --user --machine="$person@" daemon-reload 2>/dev/null || true
			systemctl --user --machine="$person@" try-restart garam-bot-daemon.service 2>/dev/null || true
		done
	fi
fi
