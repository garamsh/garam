#!/bin/sh
# Makes the disk the test brings into garam's Linux: this commit's daemon and adapter, the host
# sandbox's tests with what they run, and guest.sh. Where GARAM_TEST_BOOT_ONLY is set the disk brings no
# tests, and guest.sh stops once the daemon answers and the system is as it says.
set -eu

test $# = 1 || { echo "usage: make-disk.sh <image>" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../.." && pwd)
image=$(realpath -m "$1")
files=$(mktemp -d "${TMPDIR:-/tmp}/garam-test-disk.XXXXXX")
trap 'rm -rf "$files"' EXIT
chmod 755 "$files"
# The tests run from pkg/hostworkspace and read the units as they lie beside it in bot/.
mkdir -p "$files/bin" "$files/pkg/hostworkspace" "$files/image"
cp -r "$repo/bot/packaging" "$files/packaging"
(
	cd "$repo/bot"
	CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$files/bin/" ./cmd/garam-bot ./cmd/claude-adapter
	test -z "${GARAM_TEST_BOOT_ONLY:-}" || exit 0
	go test -trimpath -c -o "$files/hostworkspace.test" ./pkg/hostworkspace
	CGO_ENABLED=0 go build -trimpath -o "$files/image/conformanceimage" ./internal/podworkspace/conformanceimage
)
if [ -n "${GARAM_TEST_BOOT_ONLY:-}" ]; then
	: >"$files/boot-only"
else
	for link in true false cat connect; do
		ln -s conformanceimage "$files/image/$link"
	done
fi
cp "$here/guest.sh" "$files/run.sh"
cp "$here/names.py" "$here/refusals.sh" "$files/"
rm -f "$image"
mke2fs -q -t ext4 -d "$files" "$image" 1G
