#!/bin/sh
# Stands where `wails3 generate appimage` looks for linuxdeploy
# (`package-appimage`, ../Makefile), and runs the pinned one beside it.
# Before the call that packs the AppImage it puts sluice, the file
# SLUICE names, in the AppDir: wails3 empties the AppDir when it starts,
# so nothing put there earlier survives.
set -eu

appdir=
output=
previous=
for argument in "$@"; do
	case $previous in
	--appdir) appdir=$argument ;;
	--output) output=$argument ;;
	esac
	previous=$argument
done
if [ "$output" = appimage ]; then
	install -D -m 0755 "${SLUICE:?}" "${appdir:?}/usr/lib/garam/sluice"
fi
exec "$(dirname "$0")/linuxdeploy-pinned-x86_64.AppImage" "$@"
