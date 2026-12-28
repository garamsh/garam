#!/bin/sh
# What garam-data refuses, tried on the test's own two disks inside garam's Linux, after everything
# else: each case leaves a disk as no system should write it, and starts garam-data again.
set -u

work=/home/garam
logins=$work/.local/state/garam-bot/logins
disk=/dev/disk/by-id/virtio-garam-work
look=/run/garam-test-look

fail() {
	echo "GARAM-TEST FAIL $*"
	journalctl -b --no-pager -u garam-data.service | tail -n 20
	exit 1
}
# closed: nothing of the two is mounted, and nothing runs on them.
closed() {
	systemctl stop user@1000.service garam-data.service
	mountpoint -q "$logins" && umount "$logins"
	mountpoint -q "$work" && umount "$work"
	systemctl reset-failed
}
# on_work <command>: runs it on the work's disk, and closes the disk again.
on_work() {
	mount -t ext4 "$disk" $look && (cd $look && sh -c "$1") && umount $look || fail "could not prepare: $1"
}
sum() { sha256sum "$(realpath "$disk")" | cut -d ' ' -f 1; }
# refused <what> <said>: garam-data fails and says so, the user manager does not start over it, and
# not one byte of the work's disk is written.
refused() {
	before=$(sum)
	began=$(date '+%Y-%m-%d %H:%M:%S')
	systemctl start garam-data.service 2>/dev/null && fail "$1 was opened"
	journalctl -b --no-pager -u garam-data.service --since "$began" | grep -q -- "$2" || fail "$1 was not refused for: $2"
	systemctl start user@1000.service 2>/dev/null && fail "the user manager started over $1"
	mountpoint -q "$work" && fail "$1 is left mounted"
	test "$(sum)" = "$before" || fail "$1 was written to"
	echo "GARAM-TEST refused: $1"
}

mkdir -p $look
closed
on_work 'echo 2 >.garam-data'
refused 'a newer form of the work' 'is in form 2'
on_work 'rm .garam-data && ln -s /etc/hostname .garam-data'
refused 'a form named by a link' 'is a link'
on_work 'rm .garam-data && touch something'
refused 'data that does not say its form' 'does not say its form'

closed
on_work 'rm something && echo 1 >.garam-data && rm -rf .local && ln -s /tmp .local'
systemctl start garam-data.service 2>/dev/null && fail 'logins reached through a link were opened'
journalctl -b --no-pager -u garam-data.service | grep -q 'reached through a link' || fail 'the link to the logins was not named'
echo 'GARAM-TEST refused: logins reached through a link'

closed
on_work 'rm .local'
dd if=/dev/urandom of="$(realpath "$disk")" bs=64k count=1 conv=fsync status=none
udevadm settle
refused 'a disk that cannot be read' 'cannot be read'

# The logins' disk is taken away, and the work's is blank again, as a new one is.
closed
dd if=/dev/zero of="$(realpath "$disk")" bs=1M count=16 conv=fsync status=none
gone=$(basename "$(realpath /dev/disk/by-id/virtio-garam-logins)")
echo 1 >"$(realpath "/sys/block/$gone/device")/../remove"
udevadm settle
systemctl start garam-data.service 2>/dev/null && fail 'the system went on without the disk of the logins'
journalctl -b --no-pager -u garam-data.service | grep -q 'there is no disk garam-logins' || fail 'the missing disk was not named'
echo 'GARAM-TEST refused: a system without the disk of the logins'
