#!/bin/sh
# pacman's post_upgrade: the files are replaced, so the running
# services take the new binaries. A first install's admission is not
# repeated, and the services are left as the person set them.
set -eu

systemd-sysusers /usr/lib/sysusers.d/garam-connector.conf
systemd-sysusers /usr/lib/sysusers.d/garam-bot.conf
systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf
usermod --append --groups docker garam-bot

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
	systemctl try-restart garam-bot-daemon.service garam-connector.service
fi
