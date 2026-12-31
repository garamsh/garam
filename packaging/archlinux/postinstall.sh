#!/bin/sh
# pacman's post_install: a first install alone; an upgrade calls
# post_upgrade instead. The daemon is each person's own systemd --user
# service (garam-bot ADR 0100), which this install enables for every
# account from its next login (ADR-0359).
set -eu

# No setting of an earlier install holds (ADR-0451 decision 25).
rm -rf /var/lib/garam/isolation

systemctl --global enable garam-bot-daemon.service

systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf /usr/lib/tmpfiles.d/garam.conf

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
fi
