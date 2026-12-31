#!/bin/sh
# Checks plan.sh in a repository made here, with a stand-in gh. Every refusal is read beside the
# accepted control.
set -eu

here=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
fail() {
	echo "plan.sh: $*" >&2
	test ! -s "$work/log" || cat "$work/log" >&2
	exit 1
}

mkdir -p "$work/bin" "$work/repo/packaging/linux-system" "$work/repo/tooling"
cat >"$work/bin/gh" <<'STUB'
#!/bin/sh
# gh api <path> -q <filter>: the number of passed runs of the path's workflow.
case $2 in
*/bot-ci.yml/*) echo "${STUB_BOT_PASSED:-1}" ;;
*) echo "${STUB_PASSED:-1}" ;;
esac
STUB
chmod +x "$work/bin/gh"
cp "$here/plan.sh" "$work/repo/packaging/linux-system/"
cp "$here/../../tooling/release-version.sh" "$work/repo/tooling/"
cd "$work/repo"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.invalid GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.invalid
git init -q
git add -A
git commit -qm 'no system'
git tag v0.9.0
: >packaging/linux-system/build.sh
git add -A
git commit -qm system
sha=$(git rev-parse HEAD)

# plan <event> <ref type> <ref name> <publish>
plan() {
	: >"$work/out"
	PATH=$work/bin:$PATH EVENT=$1 REF_TYPE=$2 REF_NAME=$3 PUBLISH=$4 GITHUB_SHA=$sha GITHUB_REPOSITORY=test/test \
		packaging/linux-system/plan.sh >"$work/out" 2>"$work/log"
}
# refused <what> <plan's arguments>
refused() {
	what=$1
	shift
	! plan "$@" || fail "$what was accepted"
	test ! -s "$work/out" || fail "$what was refused and still answered"
}
said() {
	printf 'ref=%s\nsnapshot=%s\n' "$1" "$2" | cmp -s - "$work/out" || fail "$3: $(cat "$work/out")"
}

date=20250101T000000Z
plan workflow_dispatch tag v1.0.0 $date || fail 'a publication from a release tag was refused'
said "$sha" $date 'a publication does not build its own commit'
refused 'a date with a second line' workflow_dispatch tag v1.0.0 "$date
ref=refs/pull/1/head"
grep -q 'is not YYYYMMDDTHHMMSSZ' "$work/log" || fail 'a second line was not refused for the form'
refused 'a date with a line before it' workflow_dispatch tag v1.0.0 "x
$date"
refused 'no date' workflow_dispatch tag v1.0.0 latest
refused 'a date to come' workflow_dispatch tag v1.0.0 20991231T000000Z
refused 'a publication from a branch' workflow_dispatch branch dev $date
refused 'a tag that is no release' workflow_dispatch tag v1.0 $date
export STUB_PASSED=0
refused 'a commit ci did not pass' workflow_dispatch tag v1.0.0 $date
unset STUB_PASSED
export STUB_BOT_PASSED=0
refused 'a commit bot-ci did not pass' workflow_dispatch tag v1.0.0 $date
unset STUB_BOT_PASSED

plan pull_request branch topic '' || fail 'a pull request was refused'
said "$sha" '' 'a pull request does not build its own commit'

# The weekly run: the newest release that has the system.
weekly() {
	plan schedule branch dev '' || fail 'the weekly run was refused'
	said "$1" "$(date -u +%Y%m%dT000000Z)" "$2"
}
weekly "$sha" 'with no release that has the system, not this commit'
git tag v1.0.0-dev.9
git tag v1.0.0-dev.10
weekly refs/tags/v1.0.0-dev.10 'not the newer development build'
git tag v1.0.0-rc.3
weekly refs/tags/v1.0.0-rc.3 'not the candidate over the development builds'
git tag v1.0.0
weekly refs/tags/v1.0.0 'not the release over its candidate'
git tag v1.1.0-rc.1
weekly refs/tags/v1.0.0 'not the release over a later candidate'
git tag v1.2.0
weekly refs/tags/v1.2.0 'not the newest release'
echo 'plan.sh: ok'
