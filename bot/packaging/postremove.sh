#!/bin/sh
set -eu

# A purge, or rpm's final removal, which passes 0, forgets who was admitted: a later account may be
# given the same uid. The directories systemd-tmpfiles made are the package manager's to remove no
# longer, so they go here too: the bindings and the root only where empty, as the directories the
# package used to own did.
#
# Developer mode (ADR 0078) goes with any removal, an upgrade excepted: a reinstall always starts
# with the sandbox on, and turning it off is the administrator's choice each time.
case "${1:-}" in
remove | purge | 0) rm -f /etc/garam-bot/developer-mode ;;
esac
case "${1:-}" in
purge | 0)
	rm -rf /etc/garam-bot/admit.d
	rmdir /etc/garam-bot/bindings /etc/garam-bot 2>/dev/null || true
	;;
esac

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
fi
