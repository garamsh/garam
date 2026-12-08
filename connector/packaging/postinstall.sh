#!/bin/sh
set -eu

# garam-bot-users is the daemon's package's group too; whichever is
# installed first makes it.
for group in garam-connector garam-bot-users; do
	getent group "$group" >/dev/null || groupadd --system "$group"
done
getent passwd garam-connector >/dev/null ||
	useradd --system --gid garam-connector --home-dir /var/lib/garam-connector --no-create-home \
		--shell /usr/sbin/nologin garam-connector
usermod --append --groups garam-bot-users garam-connector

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
