#!/bin/sh
# Prints how many files Gradle downloaded since <marker> was written:
# dependencies, the metadata beside them, and distributions. It is the
# record of what a restored cache saved a job from asking for.
#
# Usage: tooling/ci/gradle-fetched.sh <marker>
set -eu
test -f "${1:-}" || {
	echo 'gradle-fetched: usage: tooling/ci/gradle-fetched.sh <marker>' >&2
	exit 2
}
home=${GRADLE_USER_HOME:-$HOME/.gradle}

marker=$1
files=0
if test -d "$home/caches/modules-2/files-2.1"; then
	files=$(find "$home/caches/modules-2/files-2.1" -type f -cnewer "$marker" | wc -l)
fi
distributions=0
if test -d "$home/wrapper/dists"; then
	distributions=$(find "$home/wrapper/dists" -type f -name '*.ok' -cnewer "$marker" | wc -l)
fi
echo "gradle-fetched: $((files)) dependency files and $((distributions)) distributions downloaded"
