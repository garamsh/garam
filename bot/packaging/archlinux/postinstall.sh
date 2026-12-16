#!/bin/sh
# pacman calls post_install on a first install alone; an upgrade calls post_upgrade instead.
set -eu

# The directories under /etc are systemd-tmpfiles'; the file serves every package format. The daemon
# is each person's own systemd --user service (ADR 0100), so no account is made.
systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf

cat <<'MESSAGE'
garam-bot-daemon is installed and not started. It runs as your own service:
  Start it:  systemctl --user enable --now garam-bot-daemon
MESSAGE
