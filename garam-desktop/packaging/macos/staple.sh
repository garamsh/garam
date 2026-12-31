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
spctl -a -vv -t open --context context:primary-signature "$dmg" ||
	fail "Gatekeeper refuses the disk image"

mount=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/mount.XXXXXX")
trap 'hdiutil detach "$mount" >/dev/null 2>&1 || true; rmdir "$mount" 2>/dev/null || true' EXIT
hdiutil attach -readonly -nobrowse -mountpoint "$mount" "$dmg" >/dev/null
only_garam "$mount/garam.app"
codesign --verify --strict --verbose=2 "$mount/garam.app" || fail "the app's signature does not verify"
spctl -a -vv -t exec "$mount/garam.app" || fail "Gatekeeper refuses the app"
echo "staple: stapled, and Gatekeeper accepts the disk image and the app"
