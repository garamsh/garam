#!/bin/sh
# pacman's post_upgrade: the files are replaced, so a running service
# takes the new binary. The first install's message is not repeated.
set -eu

systemd-sysusers /usr/lib/sysusers.d/garam-connector.conf

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
	systemctl try-restart garam-connector.service
fi
