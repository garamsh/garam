#!/bin/sh
# Signs the list of a folder programs.sh made with a key made here, holds the image to it as the app
# will, and leaves in <folder>/words what the holder adds to the kernel's command line.
set -eu

test $# = 3 || { echo "usage: sign.sh <folder> <version> <architecture>" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../.." && pwd)
folder=$(cd "$1" && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/garam-sign.XXXXXX")
trap 'GNUPGHOME=$work gpgconf --kill all 2>/dev/null; rm -rf "$work"' EXIT
GNUPGHOME=$work
export GNUPGHOME
gpg --batch --quiet --passphrase '' --quick-generate-key 'garam test' ed25519 sign never 2>/dev/null
gpg --batch --quiet --armor --export >"$work/keys.asc"
list=$folder/linux-programs.json
test "$3" = arm64 || list=$folder/linux-programs-$3.json
gpg --batch --quiet --yes --detach-sign --output "$list.sig" "$list"
(cd "$repo/garam-desktop" && go run ./cmd/linux-programs-check "$folder" "$2" "$3" "$work/keys.asc") >"$folder/words"
