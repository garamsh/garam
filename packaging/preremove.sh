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
	# The profile stays on disk until a purge, as a configuration file
	# does, and is no longer loaded. Ubuntu's own profile of the same name,
	# where there is one, is loaded again (ADR-0361).
	if [ -e /etc/apparmor.d/bwrap ] && command -v apparmor_parser >/dev/null 2>&1; then
		apparmor_parser -R /etc/apparmor.d/bwrap 2>/dev/null || true
		if [ -e /etc/apparmor.d/bwrap-userns-restrict ]; then
			apparmor_parser -r /etc/apparmor.d/bwrap-userns-restrict 2>/dev/null || true
		fi
	fi
	if [ -d /run/systemd/system ]; then
		for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
			user_systemctl "$person" stop garam-bot-daemon.service || true
		done
	fi
	;;
esac
