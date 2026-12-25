#!/bin/sh
# The `garam` bundle's pre_install, before its files replace those of the
# version installed: keeps that version in /usr/lib/garam-previous, which
# the launcher goes back to where the new one does not start (ADR-0395).
# The links cost no space until the files differ.
#
# dpkg passes "upgrade <old> <new>", pacman's pre_upgrade "<new> <old>"
# and rpm the count, 2 for an upgrade. The same version installed again
# leaves the version before as it is.
set -eu

case "${1:-}" in
upgrade | install)
	[ "${2:-}" != "${3:-}" ] || exit 0
	;;
*)
	[ "${1:-}" != "${2:-}" ] || exit 0
	;;
esac

installed=/usr/lib/garam
previous=/usr/lib/garam-previous

# A release from before the launcher kept its programs elsewhere, and is
# none that it can start.
if [ ! -e "$installed/garam-launch" ] || [ ! -e "$installed/update.json" ]; then
	exit 0
fi

# Made whole beside it, so that a cut leaves the one before or none.
rm -rf "$previous.new"
mkdir -m 0755 "$previous.new"
for name in garam-desktop garam-bot claude-adapter acp-adapter sluice update.json; do
	ln "$installed/$name" "$previous.new/$name" 2>/dev/null ||
		cp -p "$installed/$name" "$previous.new/$name"
done
rm -rf "$previous"
mv "$previous.new" "$previous"
