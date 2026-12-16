#!/bin/sh
# pacman's post_install: a first install alone; an upgrade calls
# post_upgrade instead. The connector is enabled and started
# (ADR-0217, garam#2235 decision 3); the daemon is each person's own
# systemd --user service, which the desktop app enables and starts
# (garam-bot ADR 0100).
set -eu

systemd-sysusers /usr/lib/sysusers.d/garam-connector.conf
systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
	systemctl enable --now garam-connector.service
fi
