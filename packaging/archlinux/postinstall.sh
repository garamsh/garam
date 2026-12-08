#!/bin/sh
# pacman's post_install: a first install alone; an upgrade calls
# post_upgrade instead, so the connector is admitted here without a
# version test, and both services are enabled and started (ADR-0217,
# garam#2235 decision 3).
set -eu

systemd-sysusers /usr/lib/sysusers.d/garam-connector.conf
systemd-sysusers /usr/lib/sysusers.d/garam-bot.conf
systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf
usermod --append --groups docker garam-bot

if getent passwd garam-connector >/dev/null; then
	/usr/bin/garam-bot admit garam-connector
fi

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
	systemctl enable --now garam-bot-daemon.service garam-connector.service
fi
