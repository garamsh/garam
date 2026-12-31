#!/bin/sh
# Waits for Apple's ticket of a signed disk image that is being
# notarized from outside the runner (packaging/notarize), staples it and
# checks what a person will install, on a Mac. It needs no secret: the
# ticket is Apple's to give to whoever holds the file.
#
# Usage: staple.sh <signed garam.dmg>
set -eu
here=$(cd "$(dirname "$0")" && pwd)
fail() {
	echo "staple: $1" >&2
	exit 1
}
. "$here/bundle.sh"
dmg=$1

# 45 tries a minute apart: the time a person has to send the file.
tries=${GARAM_STAPLE_TRIES:-45}
until xcrun stapler staple "$dmg"; do
	tries=$((tries - 1))
	test "$tries" -gt 0 || fail "Apple has no ticket for this disk image: it was not notarized in time"
	sleep "${GARAM_STAPLE_PAUSE:-60}"
done
xcrun stapler validate "$dmg" || fail "the stapled ticket does not validate"
codesign --verify --strict --verbose=2 "$dmg" || fail "the disk image's signature does not verify"
# A Gatekeeper that is off accepts anything.
spctl --status 2>&1 | grep -q -x 'assessments enabled' ||
	fail "Gatekeeper is off on this Mac: it would accept anything"

work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/staple.XXXXXX")
mount=$work/mount
mkdir "$mount"
trap 'hdiutil detach "$mount" >/dev/null 2>&1 || true; rmdir "$mount" 2>/dev/null || true; rm -f "$work/assessment"; rmdir "$work" 2>/dev/null || true' EXIT

# assess asks Gatekeeper and requires that it accepts a notarized file.
# spctl names the certificate's holder, so what it says goes to a file and
# the source's line alone to the log.
assess() {
	what=$1
	shift
	status=0
	spctl -a -vv "$@" >"$work/assessment" 2>&1 || status=$?
	grep '^source=' "$work/assessment" || true
	test "$status" -eq 0 || fail "Gatekeeper refuses $what"
	grep -q -x 'source=Notarized Developer ID' "$work/assessment" ||
		fail "Gatekeeper does not read $what as notarized"
}
assess "the disk image" -t open --context context:primary-signature "$dmg"
hdiutil attach -readonly -nobrowse -mountpoint "$mount" "$dmg" >/dev/null
only_garam "$mount/garam.app"
codesign --verify --strict --verbose=2 "$mount/garam.app" || fail "the app's signature does not verify"
assess "the app" -t exec "$mount/garam.app"
echo "staple: stapled, and Gatekeeper accepts the disk image and the app"
