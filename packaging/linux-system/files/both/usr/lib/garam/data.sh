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

# blank <disk>: it holds no file system and nothing where one would begin. The PC cannot make an
# ext4 file system, so the holder hands a new disk over empty.
blank() {
	code=0
	blkid -p "$1" >/dev/null 2>&1 || code=$?
	test "$code" = 2 && cmp -s -n 16777216 "$1" /dev/zero
}

# open <name> <folder>: makes a file system on a blank disk, and checks any other before it is mounted
# for writing, or checks the folder where there is no disk. GARAM_DATA_DISKS says that there have to
# be disks.
open() {
	disk=/dev/disk/by-id/virtio-$1
	if [ -b "$disk" ]; then
		if blank "$disk"; then
			mkfs.ext4 -q -L "$1" -E root_owner=1000:1000 "$disk"
		fi
		seen=/run/garam-data/$1
		mkdir -p "$seen"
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
}

mountpoint -q "$work" || open garam-work "$work"
as_garam mkdir -p -m 0700 "$logins"
test "$(realpath "$logins")" = "$logins" || fail "$logins is reached through a link"
mountpoint -q "$logins" || open garam-logins "$logins"
