#!/bin/sh
# Says in the weekly run's summary whether a package of this week's builds differs from the published
# list's or that list is due to be replaced, and how the system is then published:
#
#   weekly.sh <builds>
#
# <builds> holds linux-<arch>/lock. SNAPSHOT and REF are what was built (plan.sh), RELEASES_PUBLIC the
# storage's public address, GITHUB_STEP_SUMMARY the file that takes what is said. It signs nothing.
set -eu

test $# = 1 || { echo "usage: weekly.sh <builds>" >&2; exit 2; }
builds=$1
here=$(cd "$(dirname "$0")" && pwd)
. "$here/../../tooling/release-read.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

now=$(date +%s)
read_public "$work/published.json" "$RELEASES_PUBLIC/garam/linux-system/list.json?t=$now"
due=false
case $status in
404) differs=true ;;
200)
	# Only to compare: publishing over a list of an old subkey is asked for by the one who publishes.
	PUBLISH_PAST_KEY=true "$here/signed.sh" --published "$work/published.json" "$work/published"
	differs=$(node "$here/list.mjs" changed "$work/published" "$builds/linux-amd64/lock" "$builds/linux-arm64/lock")
	due=$(node "$here/list.mjs" due "$work/published" "$now")
	;;
*)
	echo "::error::reading the published list answered $status"
	exit 1
	;;
esac
case $REF in
refs/tags/*) how="gh workflow run linux-system.yml --ref ${REF#refs/tags/} -f publish_snapshot=$SNAPSHOT" ;;
*) how='no release holds this system yet: make one, and publish from its tag' ;;
esac
if [ "$differs" = true ]; then
	said="The packages of $SNAPSHOT are not those published. Sign and publish within a week: $how"
	echo "::warning::$said"
elif [ "$due" = true ]; then
	said="The published list expires within two weeks, after which no PC takes a system from it. Publish again: $how"
	echo "::warning::$said"
else
	said="The packages of $SNAPSHOT are those published: nothing to sign."
fi
echo "$said" >>"$GITHUB_STEP_SUMMARY"
