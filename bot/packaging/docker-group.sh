#!/bin/sh
# Keeps garam-bot out of the docker group in /etc/group, where releases before #2429 put it on every
# install: the group now reaches the daemon only from the drop-in containers.conf, which an owner
# who gives Bots containers installs. Where daemon.env already gives the daemon containers and no
# such drop-in is installed, it installs it, so that those Bots keep their engine. The package's
# post-install and post-upgrade run it before they restart the service.
set -eu

dropin=/etc/systemd/system/garam-bot-daemon.service.d/containers.conf

id -nG garam-bot 2>/dev/null | tr ' ' '\n' | grep -qx docker || exit 0
if grep -Eq '^[^#]*--container-host' /etc/garam-bot/daemon.env 2>/dev/null && [ ! -e "$dropin" ]; then
	install -D -m 0644 /usr/lib/garam-bot/containers.conf "$dropin"
	echo "garam-bot-daemon: daemon.env gives Bots containers, so $dropin now gives the daemon the docker group"
fi
gpasswd --delete garam-bot docker >/dev/null
echo "garam-bot-daemon: garam-bot left the docker group in /etc/group"
