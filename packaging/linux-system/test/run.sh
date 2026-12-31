#!/bin/sh
# The whole test of a build on KVM, one machine at a time: the system as built passes, and it does not
# start with another root hash, nor with one byte of its disk changed.
set -eu

test $# = 2 || { echo "usage: run.sh <build>/macos <test disk>" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
system=$(cd "$1" && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/garam-run.XXXXXX")
trap 'rm -rf "$work"' EXIT

"$here/boot.sh" pass "$system" "$2"

cmdline=$(cat "$system/cmdline")
hash=$(echo "$cmdline" | sed -E 's/.*garam\.verity=([0-9a-f]+).*/\1/')
case $hash in 0*) other=1${hash#?} ;; *) other=0${hash#?} ;; esac
GARAM_CMDLINE=$(echo "$cmdline" | sed "s/$hash/$other/") "$here/boot.sh" refused "$system" "$system/system.img"
echo 'another root hash: refused'

# A byte of the superblock of the file system, which is read before anything of it.
cp "$system/system.img" "$work/changed.img"
byte=$(od -A n -t u1 -j 40 -N 1 "$work/changed.img" | tr -d ' ')
printf "\\$(printf '%03o' $(((byte + 1) % 256)))" | dd of="$work/changed.img" bs=1 seek=40 conv=notrunc status=none
test "$(cmp -l "$system/system.img" "$work/changed.img" | wc -l)" = 1
"$here/boot.sh" refused "$system" "$work/changed.img"
echo 'one changed byte: refused'
