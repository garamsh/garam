#!/bin/sh
# The app's version is garam's: that of the release tag nearest behind
# HEAD, without its -dev.N or -rc.N, which neither store takes. The
# nearest and not the highest: a rehearsal tag of a number never released
# stays in the history. Both stores' builds take it, with one build
# number that only grows.
set -eu
tag=$(git describe --tags --abbrev=0 --match 'v[0-9]*' HEAD 2>/dev/null) || tag=
version=${tag#v}
version=${version%%-*}
if ! printf '%s\n' "$version" | grep -Eqx '[0-9]+\.[0-9]+\.[0-9]+'; then
	echo 'version: no release tag behind HEAD' >&2
	exit 1
fi
printf '%s\n' "$version"
