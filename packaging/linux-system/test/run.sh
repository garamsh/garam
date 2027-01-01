#!/bin/sh
# The whole test of a build on KVM, one machine at a time: the system as built passes, on a new disk of
# logins and again on the same, and it does not start with another key of theirs, nor where their disk is
# no such disk, is in another form or is not read, nor with another root hash, nor with one byte of its own
# disk changed, nor with that of garam's programs changed, named by another hash, not named, named without
# the place of its hashes or on a disk of another name. sign.sh has
# GARAM_PROGRAMS ready, as boot.sh wants it.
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

# What says nothing of the key is not answered as a key that is not the disk's.
truncate -s 64M "$work/form.img"
echo "$GARAM_KEY" | sed 's/../\\x&/g' | xargs -0 printf '%b' | head -c 64 |
	cryptsetup luksFormat --batch-mode --type=luks2 --cipher=aes-cbc-essiv:sha256 --key-size=256 \
		--pbkdf=pbkdf2 --pbkdf-force-iterations=1000 --key-file=- "$work/form.img"
GARAM_ANSWER=failed "$here/boot.sh" locked "$system" "$work/form.img"
echo 'a disk of the logins in another form: refused'
printf '[inject-error]\nevent = "read_aio"\nerrno = "5"\nsector = "0"\n' >"$work/blkdebug"
GARAM_BLKDEBUG=$work/blkdebug GARAM_ANSWER=failed "$here/boot.sh" locked "$system" "$GARAM_LOGINS"
echo 'a disk of the logins that is not read: refused'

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

# garam's programs are held as the system is. dm-verity reads nothing as it opens, so a byte or a root
# hash that is not the signed one stops the machine at the first read of what it covers.
corrupt='dm-verity device corrupted|verity: .*corrupt'
image=$(echo "${GARAM_PROGRAMS:?}"/*-programs.img)
cp "$image" "$work/programs.img"
byte=$(od -A n -t u1 -j 40 -N 1 "$work/programs.img" | tr -d ' ')
printf "\\$(printf '%03o' $(((byte + 1) % 256)))" | dd of="$work/programs.img" bs=1 seek=40 conv=notrunc status=none
test "$(cmp -l "$image" "$work/programs.img" | wc -l)" = 1
GARAM_IMAGE=$work/programs.img GARAM_REASON=$corrupt \
	"$here/boot.sh" refused "$system" "$system/system.img"
echo 'one changed byte of the programs: refused'
words=$(cat "$GARAM_PROGRAMS/words")
hash=$(echo "$words" | sed -E 's/.*garam\.programs=([0-9a-f]+).*/\1/')
case $hash in 0*) other=1${hash#?} ;; *) other=0${hash#?} ;; esac
GARAM_WORDS=$(echo "$words" | sed "s/$hash/$other/") GARAM_REASON=$corrupt \
	"$here/boot.sh" refused "$system" "$system/system.img"
echo 'another root hash of the programs: refused'
GARAM_WORDS='' GARAM_REASON="names no root hash of garam's programs" "$here/boot.sh" refused "$system" "$system/system.img"
echo 'no root hash of the programs: refused'
GARAM_WORDS="garam.programs=$hash" GARAM_REASON="names no place of their hashes" \
	"$here/boot.sh" refused "$system" "$system/system.img"
echo 'no place of the hashes of the programs: refused'
GARAM_SERIAL=garam-other GARAM_REASON="there is no disk of garam's programs" \
	"$here/boot.sh" refused "$system" "$system/system.img"
echo 'the programs on a disk of another name: refused'
