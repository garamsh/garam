#!/bin/sh
# pacman's pre_remove, called on a removal alone; an upgrade runs
# pre_upgrade instead. The connector stops first, since it waits on the
# daemon.
set -eu

if [ -d /run/systemd/system ]; then
	systemctl disable --now garam-connector.service garam-bot-daemon.service
fi
