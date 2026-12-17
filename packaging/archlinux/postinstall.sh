#!/bin/sh
# pacman's post_install: a first install alone; an upgrade calls
# post_upgrade instead. The daemon is each person's own systemd --user
# service, which the desktop app enables and starts (garam-bot ADR
# 0100).
set -eu

systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
fi
