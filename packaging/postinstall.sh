#!/bin/sh
# The `garam` bundle's post_install (ADR-0217): the daemon's. The
# daemon is each person's own systemd --user service (garam-bot ADR
# 0100), which a first install enables for every account (ADR-0359), so
# the package makes no account for it and starts none.
set -eu

# The copy of bubblewrap the AppArmor profile is attached to (the .deb
# carries the profile, ADR-0361). AppArmor attaches a profile to a path and
# follows no link, so Ubuntu's profile of /usr/bin/bwrap stays as it is and
# the daemon runs this one. A hard link where the folders share a file
# system, a copy where they do not; it is made again whenever it differs,
# which dpkg's trigger on /usr/bin/bwrap brings after an upgrade of
# bubblewrap, and taken away when bubblewrap is.
refresh_bwrap_copy() {
	[ -e /etc/apparmor.d/garam-bwrap ] || return 0
	copy=/usr/lib/garam/bwrap
	if [ ! -x /usr/bin/bwrap ]; then
		rm -f "$copy"
		return 0
	fi
	if [ ! -e "$copy" ] || ! cmp -s /usr/bin/bwrap "$copy"; then
		mkdir -p /usr/lib/garam
		rm -f "$copy.new"
		ln -f /usr/bin/bwrap "$copy.new" 2>/dev/null ||
			cp -p --preserve=all /usr/bin/bwrap "$copy.new"
		mv -f "$copy.new" "$copy"
	fi
}

# dpkg's trigger on /usr/bin/bwrap: nothing else of the install repeats.
if [ "${1:-}" = triggered ]; then
	refresh_bwrap_copy
	exit 0
fi

# A person's manager is reached with --machine, which needs their session
# bus (Debian's dbus-user-session); without it, systemctl runs as the person
# against the manager's own socket under /run/user.
user_systemctl() {
	person=$1
	shift
	systemctl --user --machine="$person@" "$@" 2>/dev/null ||
		runuser -u "$person" -- env "XDG_RUNTIME_DIR=/run/user/$(id -u "$person")" systemctl --user "$@" 2>/dev/null
}

# The directories under /etc and /var are systemd-tmpfiles'; the daemon's
# files serve the bundle as they serve its own package.
systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-bot.conf /usr/lib/tmpfiles.d/garam.conf

# The versions before that nobody goes back to go (preinstall.sh). What
# is left over costs space alone, so the install goes on.
/usr/lib/garam/garam-launch prune-previous || true

# A first install: Debian passes "configure" with no earlier version,
# rpm passes 1.
first=
case "${1:-}" in
configure) [ -n "${2:-}" ] || first=yes ;;
1) first=yes ;;
esac
# An install after a removal is a first one, which dpkg does not say
# (preremove.sh leaves the mark).
if [ -e /etc/garam-bot/.removed ]; then
	first=yes
	rm -f /etc/garam-bot/.removed
fi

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
	# No setting of an earlier install holds (ADR-0451 decision 25): a
	# package put back over this one may have been removed by scripts
	# that did not know of them.
	rm -rf /var/lib/garam/isolation
	systemctl --global enable garam-bot-daemon.service
fi

# The profiles that let the copy of bubblewrap and the app make a user
# namespace where AppArmor refuses it (the .deb carries them). A load that
# fails leaves the profile in place for the next boot and the install done.
refresh_bwrap_copy
if [ -d /sys/kernel/security/apparmor ] && command -v apparmor_parser >/dev/null 2>&1; then
	for profile in /etc/apparmor.d/garam-bwrap /etc/apparmor.d/garam-desktop; do
		[ ! -e "$profile" ] || apparmor_parser -r -W "$profile" || true
	done
fi

if [ -d /run/systemd/system ]; then
	systemctl daemon-reload
	if [ -z "$first" ]; then
		# An upgrade: the daemon of each person signed in takes the new
		# binaries.
		for person in $(loginctl list-users --no-legend 2>/dev/null | awk '{print $2}'); do
			user_systemctl "$person" daemon-reload || true
			if user_systemctl "$person" is-active --quiet garam-bot-daemon.service; then
				echo "garam: restarting $person's garam-bot-daemon once its work in hand is done, which takes up to 2 minutes"
			fi
			user_systemctl "$person" try-restart garam-bot-daemon.service || true
		done
	fi
fi
