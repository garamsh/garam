#!/bin/sh
# The whole test of a build on KVM, one machine at a time: the system as built passes, on a new disk of
# logins and again on the same, and it does not start with another key of theirs, nor where their disk is
# no such disk, nor with another root hash, nor with one byte of its own disk changed.
set -eu

test $# = 2 || { echo "usage: run.sh <build>/macos <test disk>" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
system=$(cd "$1" && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/garam-run.XXXXXX")
trap 'rm -rf "$work"' EXIT

random() { od -A n -t x1 -v -N 64 /dev/urandom | tr -d ' \n'; }
GARAM_KEY=$(random)
export GARAM_KEY
export GARAM_LOGINS="$work/logins.img"
"$here/boot.sh" pass "$system" "$2"
GARAM_AGAIN=1 "$here/boot.sh" pass "$system" "$2"
GARAM_KEY=$(random) "$here/boot.sh" locked "$system" "$GARAM_LOGINS"
echo 'another key of the logins: refused'
truncate -s 64M "$work/other.img"
printf 'not the logins' | dd of="$work/other.img" bs=1 seek=9000000 conv=notrunc status=none
"$here/boot.sh" locked "$system" "$work/other.img"
echo 'a disk that is not of the logins: refused'
truncate -s 64M "$work/empty.img"
"$here/boot.sh" locked "$system" "$work/empty.img"
echo 'an empty disk that nobody says is new: refused'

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
