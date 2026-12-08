#!/bin/sh
set -eu

# The account and its groups are systemd-sysusers'; garam-bot-users is
# the daemon's package's group too, and whichever is installed first
# makes it.
systemd-sysusers /usr/lib/sysusers.d/garam-connector.conf

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
	# An upgrade: a running service takes the new binary.
	systemctl try-restart garam-connector.service
fi

cat <<'MESSAGE'
garam-connector is installed. A first installation is not started.
  Set it up:  /etc/garam/connector.env (garam's server root: see
              GARAM_CONNECTOR_SERVER_CA_FILE there)
  The daemon admits this account only from its next start:
              sudo systemctl restart garam-bot-daemon
  Start it:   sudo systemctl enable --now garam-connector
MESSAGE
