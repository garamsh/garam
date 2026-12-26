#!/bin/sh
# pacman's post_upgrade: the files are replaced, so the daemon of each
# person signed in takes the new binaries (garam-bot ADR 0100). An
# upgrade from a release that carried the host connector stops its
# service and no longer enables it (ADR-0331); its account and state are
# left, as packaging/README.md says.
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

systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf /usr/lib/tmpfiles.d/garam.conf

# The versions before that nobody goes back to go (preinstall.sh). What
# is left over costs space alone, so the install goes on.
/usr/lib/garam/garam-launch prune-previous || true

if [ -d /run/systemd/system ]; then
	systemctl stop garam-connector.service 2>/dev/null || true
fi
rm -f /etc/systemd/system/multi-user.target.wants/garam-connector.service

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
	for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
		user_systemctl "$person" daemon-reload || true
		if user_systemctl "$person" is-active --quiet garam-bot-daemon.service; then
			echo "garam: restarting $person's garam-bot-daemon once its work in hand is done, which takes up to 2 minutes"
		fi
		user_systemctl "$person" try-restart garam-bot-daemon.service || true
	done
fi
