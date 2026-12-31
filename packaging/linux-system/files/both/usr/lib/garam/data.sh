#!/bin/sh
# Opens the work and the logins, after reading the form each is in (ADR-0477): a form newer than this
# system knows is not opened and nothing is written to it. On macOS each is a disk of its own, named
# by the identifier the machine's holder gives its virtio disk; on Windows both are folders of the one
# disk. The user manager starts only after this.
#
# The account that runs the bots owns what is in the two, so nothing here follows a path of theirs as
# root: folders and the version file are made as that account.
set -eu

version=1
work=/home/garam
logins=$work/.local/state/garam-bot/logins
file=.garam-data
# What the last block of a disk says while its file system is made.
mark='garam-data: making'

fail() {
	echo "garam-data: $*" >&2
	exit 1
}

as_garam() { setpriv --reuid=1000 --regid=1000 --clear-groups -- "$@"; }

# check <folder>: it is a form this system knows, or has nothing in it.
check() {
	if [ -L "$1/$file" ]; then
		fail "$1/$file is a link"
	fi
	if [ ! -e "$1/$file" ]; then
		test -z "$(find "$1" -mindepth 1 -maxdepth 1 ! -name lost+found -print -quit)" ||
			fail "$1 holds data and does not say its form"
		return
	fi
	test -f "$1/$file" || fail "$1/$file is no file"
	said=$(head -c 16 "$1/$file")
	case $said in
	'' | *[!0-9]* | 0*) fail "$1/$file does not name a form" ;;
	esac
	test "$said" -le "$version" || fail "$1 is in form $said, and this system knows $version"
}

# blank <disk>: it holds no file system, nothing where one would begin, and none of the copies ext4
# keeps of its superblock further on, at blocks 32768, 98304, 163840, 229376 and 294912 of 4 KiB. The
# PC cannot make an ext4 file system, so the holder hands a new disk over empty.
blank() {
	code=0
	blkid -p "$1" >/dev/null 2>&1 || code=$?
	test "$code" = 2 && cmp -s -n 16777216 "$1" /dev/zero || return 1
	size=$(blockdev --getsize64 "$1") || return 1
	for block in 32768 98304 163840 229376 294912; do
		# A block device refuses a read from past its end, and no copy is there.
		test $((block * 4096 + 4096)) -le "$size" || continue
		# The superblock's magic, 0xEF53, 56 bytes in; `fail` where unread.
		found=$({ dd if="$1" iflag=skip_bytes,count_bytes skip=$((block * 4096 + 56)) count=2 status=none 2>/dev/null ||
			echo fail; } | od -An -tx1 | tr -d ' \n')
		case $found in
		53ef) return 1 ;;
		'' | ????) ;;
		*) return 1 ;;
		esac
	done
}

# The file system of a disk ends before its last MiB, so that nothing but this script, as root, writes
# the last block. The mark is written there once the disk is found blank, and taken away before the
# user manager starts. The form is written last of what is made, so a disk that has the mark and no
# form was never used, however far its making got; one that has both was made, and only keeps a mark
# that could not be taken away.
last() { echo $(($(blockdev --getsize64 "$1") - 4096)); }
marked() {
	test "$(dd if="$1" iflag=skip_bytes skip="$(last "$1")" bs=4096 count=1 status=none | tr -d '\0')" = "$mark"
}
unmark() {
	dd if=/dev/zero of="$1" oflag=seek_bytes seek="$(last "$1")" bs=4096 count=1 conv=notrunc,fsync status=none
	# Read back, where an unread block fails too.
	cmp -s -n 4096 -i "$(last "$1"):0" "$1" /dev/zero || fail "$1 still says that it is being made"
}
# formed <disk> <folder>: it opens read-only and says its form. A journal still to be replayed may hold
# the form, so it is replayed where that can be.
formed() {
	mount -t ext4 -o ro,nosuid,nodev "$1" "$2" 2>/dev/null ||
		mount -t ext4 -o ro,noload,nosuid,nodev "$1" "$2" 2>/dev/null || return 1
	had=1
	if [ -e "$2/$file" ] || [ -L "$2/$file" ]; then
		had=0
	fi
	umount "$2" || fail "$1 is left mounted"
	return "$had"
}
# make <name> <disk>: nodiscard, as a discard of the whole disk would take the mark with it.
make() {
	printf '%s' "$mark" |
		dd of="$2" iflag=fullblock oflag=seek_bytes seek="$(last "$2")" bs=4096 conv=sync,notrunc,fsync status=none
	mkfs.ext4 -q -F -L "$1" -E root_owner=1000:1000,nodiscard "$2" $(($(blockdev --getsize64 "$2") / 1024 - 1024))k
}

# open <name> <folder>: makes a file system on a blank disk, or again on one whose making did not end,
# and checks any other before it is mounted for writing, or checks the folder where there is no disk.
# A folder that is mounted already is left, and not passed while its disk says it is being made: the
# next start of the machine reads it again. GARAM_DATA_DISKS says that there have to be disks.
open() {
	disk=/dev/disk/by-id/virtio-$1
	if mountpoint -q "$2"; then
		if [ -b "$disk" ] && marked "$disk"; then
			fail "disk $1 still says that it is being made: start the machine again"
		fi
		return
	fi
	made=
	if [ -b "$disk" ]; then
		seen=/run/garam-data/$1
		mkdir -p "$seen"
		if marked "$disk"; then
			if formed "$disk" "$seen"; then
				unmark "$disk"
			else
				made=1
			fi
		elif blank "$disk"; then
			made=1
		fi
		test -z "$made" || make "$1" "$disk"
		# noload: a read-only mount would otherwise still replay the journal onto the disk.
		mount -t ext4 -o ro,noload,nosuid,nodev "$disk" "$seen" || fail "disk $1 cannot be read"
		if ! (check "$seen"); then
			umount "$seen"
			exit 1
		fi
		umount "$seen"
		mount -t ext4 -o nosuid,nodev,discard "$disk" "$2"
		chown 1000:1000 "$2"
		chmod 0700 "$2"
	else
		test -z "${GARAM_DATA_DISKS:-}" || fail "there is no disk $1"
		check "$2"
	fi
	test -e "$2/$file" || echo "$version" | as_garam tee "$2/$file" >/dev/null
	if [ -n "$made" ]; then
		# The file system and its form are on the disk before the mark goes.
		sync -f "$2"
		unmark "$disk"
	fi
}

open garam-work "$work"
as_garam mkdir -p -m 0700 "$logins"
test "$(realpath "$logins")" = "$logins" || fail "$logins is reached through a link"
open garam-logins "$logins"
