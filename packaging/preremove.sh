#!/bin/sh
# The `garam` bundle's pre_remove: a removal stops and disables both
# services, the connector first, since it waits on the daemon. dpkg
# passes "remove" and rpm 0 on a removal; an upgrade keeps them running.
set -eu

case "${1:-}" in
remove | 0)
	if [ -d /run/systemd/system ]; then
		systemctl disable --now garam-connector.service garam-bot-daemon.service
	fi
	;;
esac
