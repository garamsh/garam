#!/bin/sh
# The `garam` bundle's pre_remove: a removal turns the daemon off for
# every account (ADR-0359) and stops the daemon of each
# person signed in, their own systemd --user service (garam-bot ADR
# 0100). dpkg passes "remove" and rpm 0 on a removal; an upgrade keeps
# them running.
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

case "${1:-}" in
remove | 0)
	# The daemon is no longer on for any account (ADR-0359).
	systemctl --global disable garam-bot-daemon.service 2>/dev/null || true
	# dpkg keeps the configuration files of a removed package and then
	# passes the version to the next install's postinst as an upgrade,
	# so the removal leaves the mark that makes that install a first one.
	mkdir -p /etc/garam-bot
	: >/etc/garam-bot/.removed
	# The profiles stay on disk until a purge, as configuration files
	# do, and are no longer loaded; the copy of bubblewrap goes
	# (ADR-0361, ADR-0384). No other profile was touched.
	if command -v apparmor_parser >/dev/null 2>&1; then
		for profile in /etc/apparmor.d/garam-bwrap /etc/apparmor.d/garam-desktop; do
			[ ! -e "$profile" ] || apparmor_parser -R "$profile" 2>/dev/null || true
		done
	fi
	rm -f /usr/lib/garam/bwrap /usr/lib/garam/bwrap.new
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
	;;
esac
