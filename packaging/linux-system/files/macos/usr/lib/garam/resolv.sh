#!/bin/sh
# Writes /etc/resolv.conf's file from the name servers resolved was told, asked again after one second
# and five times in all. resolved itself asks a lost question again only after five seconds, which is
# the whole time the daemon gives a name, so nothing asks through it.
#
#   resolv.sh [<resolved's list>]
set -eu

from=${1:-/run/systemd/resolve/resolv.conf}
to=/run/garam-resolv.conf

while :; do
	told=$(cat "$from")
	# With no server told yet, the file of before stays.
	echo "$told" | grep -q '^nameserver ' || exit 0
	{
		echo "$told" | grep -E '^(nameserver|search) '
		echo 'options timeout:1 attempts:5'
	} >"$to.new"
	chmod 644 "$to.new"
	mv "$to.new" "$to"
	# A change while this ran starts no second run.
	test "$(cat "$from")" != "$told" || exit 0
done
