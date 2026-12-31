#!/bin/sh
# pacman's pre_remove, called on a removal alone; an upgrade runs
# pre_upgrade instead. The daemon of each person signed in, their own
# systemd --user service, is turned off for every account (ADR-0359) and
# stopped (garam-bot ADR 0100).
set -eu

# A person's manager is reached with --machine, which needs their session
# bus (Debian's dbus-user-session); without it, systemctl runs as the person
# against the manager's own socket under /run/user.
user_systemctl() {
	person=$1
	shift
	systemctl --user --machine="$person@" "$@" 2>/dev/null ||
		runuser -u "$person" -- env "XDG_RUNTIME_DIR=/run/user/$(id -u "$person")" systemctl --user "$@" 2>/dev/null
}

systemctl --global disable garam-bot-daemon.service 2>/dev/null || true
# No setting outlasts the package (ADR-0451 decision 25).
rm -rf /var/lib/garam/isolation
# The versions before, which preinstall.sh kept, and whose they are.
rm -rf /usr/lib/garam-previous /var/lib/garam/passed /var/lib/garam/install.lock /var/lib/garam/install-*
rmdir /var/lib/garam 2>/dev/null || true

if [ -d /run/systemd/system ]; then
	for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
		user_systemctl "$person" stop garam-bot-daemon.service || true
		# Its bots' workspaces, which run on without it (ADR-0395).
		user_systemctl "$person" stop 'garam-bot-runner@*.service' garam-bots.slice || true
		# What an app that was open leaves for the next.
		user_systemctl "$person" stop 'garam-egress@*.service' || true
	done
fi
