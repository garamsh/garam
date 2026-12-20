#!/bin/sh
# The `garam` bundle's post_install (ADR-0217): the daemon's. The
# daemon is each person's own systemd --user service (garam-bot ADR
# 0100), which a first install enables for every account (ADR-0359), so
# the package makes no account for it and starts none.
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

# The directories under /etc are systemd-tmpfiles'; the daemon's files
# serve the bundle as they serve its own package.
systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf

# A first install: Debian passes "configure" with no earlier version,
# rpm passes 1.
first=
case "${1:-}" in
configure) [ -n "${2:-}" ] || first=yes ;;
1) first=yes ;;
esac

if [ -z "$first" ]; then
	# An upgrade from a release that carried the host connector
	# (ADR-0331): its service is stopped and no longer enabled. Its
	# account and state are left, as packaging/README.md says.
	if [ -d /run/systemd/system ]; then
		systemctl disable --now garam-connector.service 2>/dev/null ||
			systemctl stop garam-connector.service 2>/dev/null || true
	fi
	rm -f /etc/systemd/system/multi-user.target.wants/garam-connector.service
fi

# A first install turns the daemon on for every account, from its next
# login (ADR-0359). --global writes a link under /etc/systemd/user and
# needs no running systemd. An upgrade leaves it as an administrator
# set it.
if [ -n "$first" ]; then
	systemctl --global enable garam-bot-daemon.service
fi

# The profile that lets bubblewrap make a user namespace where AppArmor
# refuses it (the .deb carries it). A load that fails leaves the profile
# in place for the next boot and the install done.
if [ -e /etc/apparmor.d/garam-bwrap ] && [ -d /sys/kernel/security/apparmor ] &&
	command -v apparmor_parser >/dev/null 2>&1; then
	apparmor_parser -r -W /etc/apparmor.d/garam-bwrap || true
fi

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
	if [ -z "$first" ]; then
		# An upgrade: the daemon of each person signed in takes the new
		# binaries.
		for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
			user_systemctl "$person" daemon-reload || true
			user_systemctl "$person" try-restart garam-bot-daemon.service || true
		done
	fi
fi
