#!/bin/sh
# Starts "garam-bot daemon" with its socket shared with garam-bot-users and each member of that group
# admitted by uid, since the daemon checks a peer's uid and not its groups (interface 12 T-4). The
# group is for scripts: its members are read once, so a change takes effect at the service's next
# start. A person is admitted live by "garam-bot admit" instead (ADR 0057). The file
# /etc/garam-bot/developer-mode, which "garam-bot developer-mode on" writes as root, starts it in
# developer mode (ADR 0078). The engine login folder is in the unit's state directory, where
# "garam-bot engine-login import" run by pkexec writes; an --engine-login-dir in daemon.env comes after
# it and replaces it (ADR 0089).
set -eu

entry=$(getent group garam-bot-users)
gid=$(printf '%s' "$entry" | cut -d: -f3)
admit=
for member in $(printf '%s' "$entry" | cut -d: -f4 | tr ',' ' '); do
	# A name the group still lists after its account is gone admits nobody.
	if uid=$(id -u "$member" 2>/dev/null); then
		admit="$admit --admit-uid=$uid"
	fi
done

developer=
if [ -e /etc/garam-bot/developer-mode ]; then
	developer=--sandbox-developer-mode
fi

# shellcheck disable=SC2086 # each admitted uid is a word of its own, and no flag is a word of none
exec /usr/bin/garam-bot daemon --socket-group="$gid" --engine-login-dir=/var/lib/garam-bot-daemon/engines $admit $developer "$@"
