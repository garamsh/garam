#!/bin/sh
# case-names fails where two tracked paths, extensions aside, differ in
# letter case alone. `./teams` and `./Teams` are one file on the
# case-insensitive disks of macOS and Windows, so an import of either
# reads whichever the disk answers first. Directory names count too.

set -eu

cd "$(git rev-parse --show-toplevel)"

files="$(git -c core.quotePath=false ls-files)"
[ -n "$files" ] || { echo 'case-names: git tracks no file, so nothing was checked' >&2; exit 1; }

clashes="$(printf '%s\n' "$files" |
	sed -E 's/\.[^./]*$//' |
	awk -F/ '{ path = $1; print path; for (i = 2; i <= NF; i++) { path = path "/" $i; print path } }' |
	LC_ALL=C sort -u |
	awk '{ key = tolower($0); if (key in seen) print "  " seen[key] " and " $0; else seen[key] = $0 }')"

if [ -n "$clashes" ]; then
	echo 'case-names: paths that differ in letter case alone, extensions aside:' >&2
	printf '%s\n' "$clashes" >&2
	exit 1
fi

echo "case-names: $(printf '%s\n' "$files" | grep -c '') tracked files, no two names differ in case alone"
