#!/bin/sh
# Says what a run of the linux-system workflow builds, as `ref=` and `snapshot=` lines, and refuses a
# publication that may not be made:
#
#   plan.sh
#
# EVENT, REF_TYPE, REF_NAME, GITHUB_SHA and GITHUB_REPOSITORY are the run's. PUBLISH is the snapshot's
# date of a publication, or empty. A publication builds its own commit: a release's tag on which the
# whole set passed, asked with gh. The weekly run (EVENT=schedule) builds the newest release that has
# this system, from the day's snapshot. It runs in a checkout with its tags.
set -eu

die() {
	echo "::error::$1" >&2
	exit 1
}
here=$(cd "$(dirname "$0")" && pwd)
release_version=$here/../../tooling/release-version.sh

ref=$GITHUB_SHA
snapshot=
if [ -n "${PUBLISH:-}" ]; then
	test "$REF_TYPE" = tag || die "a system is published from a release tag, and this run is on $REF_NAME"
	"$release_version" "$REF_NAME" >/dev/null || die "$REF_NAME is no release tag"
	# The whole value is compared: a second line would be read as another line of the answer.
	d='[0-9]'
	case $PUBLISH in
	# shellcheck disable=SC2254
	$d$d$d$d$d$d$d$d'T'$d$d$d$d$d$d'Z') ;;
	*) die "the snapshot's date is not YYYYMMDDTHHMMSSZ" ;;
	esac
	# Dates of this form order as their digits do.
	test "$(printf '%s' "$PUBLISH" | tr -d TZ)" -le "$(date -u +%Y%m%d%H%M%S)" || die "the snapshot's date is to come"
	# As release.yml: a run of each check workflow on the commit, by a push to dev or by hand.
	for workflow in ci.yml bot-ci.yml; do
		passed=$(gh api "repos/$GITHUB_REPOSITORY/actions/workflows/$workflow/runs?head_sha=$GITHUB_SHA&per_page=100" \
			-q '[.workflow_runs[] | select(.status == "completed" and .conclusion == "success") | select(.event == "workflow_dispatch" or (.event == "push" and .head_branch == "dev"))] | length')
		test "$passed" -gt 0 ||
			die "$workflow has no successful run of the whole set on $GITHUB_SHA: wait for dev's run, or run it by hand on this tag"
	done
	snapshot=$PUBLISH
elif [ "$EVENT" = schedule ]; then
	snapshot=$(date -u +%Y%m%dT000000Z)
	# Releases before what comes before one, each the newest first. A candidate of a release that is out
	# sorts above it, and no list may go to it once a release has gone out.
	tags=$(git tag --list 'v*' --sort=-version:refname)
	# The newest release that has this system. Until one does, this commit.
	for tag in $(printf '%s\n' "$tags" | grep -v -e -) $(printf '%s\n' "$tags" | grep -e -); do
		if git cat-file -e "$tag:packaging/linux-system/build.sh" 2>/dev/null &&
			"$release_version" "$tag" >/dev/null 2>&1; then
			ref=refs/tags/$tag
			break
		fi
	done
fi
printf 'ref=%s\nsnapshot=%s\n' "$ref" "$snapshot"
