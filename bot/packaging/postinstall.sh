#!/bin/sh
set -eu

# The directories under /etc are systemd-tmpfiles'; the file serves every package format. The daemon
# is each person's own systemd --user service (ADR 0100), so no account is made.
systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf

if [ -d /run/systemd/system ]; then
	# An upgrade: the daemon of each person signed in takes the new binary.
	for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
		systemctl --user --machine="$person@" daemon-reload 2>/dev/null || true
		if systemctl --user --machine="$person@" is-active --quiet garam-bot-daemon.service 2>/dev/null; then
			echo "garam-bot: restarting $person's daemon once its work in hand is done, which takes up to 2 minutes"
		fi
		systemctl --user --machine="$person@" try-restart garam-bot-daemon.service 2>/dev/null || true
	done
fi

cat <<'MESSAGE'
garam-bot-daemon is installed and not started. It runs as your own service:
  Start it:  systemctl --user enable --now garam-bot-daemon
MESSAGE
