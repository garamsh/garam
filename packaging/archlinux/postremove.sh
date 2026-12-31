#!/bin/sh
# pacman's post_remove: a removal forgets who was admitted — a later
# account may be given the same uid — and removes the directories
# systemd-tmpfiles made, the declarations, the bindings and the root only where empty.
set -eu

rm -rf /etc/garam-bot/admit.d
# The file an earlier release kept its developer mode in (ADR-0451).
rm -f /etc/garam-bot/developer-mode
rmdir /etc/garam-bot/declarations /etc/garam-bot/bindings /etc/garam-bot 2>/dev/null || true

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
fi
