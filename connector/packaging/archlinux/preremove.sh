#!/bin/sh
# pacman's pre_remove, called on a removal alone; an upgrade runs
# pre_upgrade instead, so the service is stopped here and not there.
set -eu

if [ -d /run/systemd/system ]; then
	systemctl disable --now garam-connector.service
fi
