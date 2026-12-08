#!/bin/sh
# The `garam` bundle's post_install (ADR-0217): the union of the
# connector's and the daemon's, and the first install enables and
# starts both services so no `systemctl` command is left to the person
# (garam#2235 decision 3).
set -eu

# The accounts and groups are systemd-sysusers', the directories under
# /etc are systemd-tmpfiles'; the connector's and the daemon's files
# serve the bundle as they serve their own packages.
systemd-sysusers /usr/lib/sysusers.d/garam-connector.conf
systemd-sysusers /usr/lib/sysusers.d/garam-bot.conf
systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf
usermod --append --groups docker garam-bot

# The connector reaches the daemon's socket as an admitted person
# (garam-bot#1451). On a first install alone, so that an upgrade does
# not undo a revocation: Debian passes "configure" with no earlier
# version, rpm passes 1.
first=
case "${1:-}" in
configure) [ -n "${2:-}" ] || first=yes ;;
1) first=yes ;;
esac
if [ -n "$first" ] && getent passwd garam-connector >/dev/null; then
	/usr/bin/garam-bot admit garam-connector
fi

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
	if [ -n "$first" ]; then
		systemctl enable --now garam-bot-daemon.service garam-connector.service
	else
		# An upgrade: the running services take the new binaries.
		systemctl try-restart garam-bot-daemon.service garam-connector.service
	fi
fi
