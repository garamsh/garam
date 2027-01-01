#!/bin/sh
# The `garam` bundle's post_remove: a purge, or rpm's final removal
# which passes 0, forgets who was admitted — a later account may be
# given the same uid — and removes the directories systemd-tmpfiles
# made, the declarations, the bindings and the root only where empty.
set -eu

case "${1:-}" in
purge | 0)
	rm -rf /etc/garam-bot/admit.d
	rm -f /etc/garam-bot/.removed
	# The file an earlier release kept its developer mode in (ADR-0451).
	rm -f /etc/garam-bot/developer-mode
	rmdir /etc/garam-bot/declarations /etc/garam-bot/bindings /etc/garam-bot 2>/dev/null || true
	;;
esac

# rpm knows the files of the folder and not the folder.
case "${1:-}" in
remove | purge | 0) rmdir /usr/lib/garam 2>/dev/null || true ;;
esac

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
fi
