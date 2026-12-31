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

# A new disk whose file system was not all made when the machine stopped: the system's own making,
# cut off after mkfs has written, and without the superblock that it writes last.
closed
dd if=/dev/zero of="$(realpath "$disk")" bs=1M count=16 conv=fsync status=none
size=$(blockdev --getsize64 "$disk")
marked() { dd if="$disk" iflag=skip_bytes skip=$((size - 4096)) bs=4096 count=1 status=none | grep -q 'garam-data: making'; }
mkdir -p /run/garam-test-bin /run/systemd/system/garam-data.service.d
cat >/run/garam-test-bin/mkfs.ext4 <<EOF
#!/bin/sh
$(command -v mkfs.ext4) "\$@"
dd if=/dev/zero of=$disk bs=1024 seek=1 count=1 conv=notrunc,fsync status=none
exit 1
EOF
chmod 755 /run/garam-test-bin/mkfs.ext4
printf '[Service]\nEnvironment=PATH=/run/garam-test-bin:/usr/sbin:/usr/bin:/sbin:/bin\n' \
	>/run/systemd/system/garam-data.service.d/zz-test.conf
systemctl daemon-reload
systemctl start garam-data.service 2>/dev/null && fail 'a disk whose making failed was opened'
marked || fail 'a disk whose making was cut off does not say so'
rm -r /run/systemd/system/garam-data.service.d /run/garam-test-bin
closed
systemctl daemon-reload
udevadm settle
systemctl start garam-data.service || fail 'a disk whose making was cut off was not made again'
test "$(cat $work/.garam-data)" = 1 || fail 'the disk made again does not say its form'
marked && fail 'a disk that was made still says that it is being made'
blocks=$(dumpe2fs -h "$(realpath "$disk")" 2>/dev/null)
count=$(echo "$blocks" | sed -n 's/^Block count: *//p')
each=$(echo "$blocks" | sed -n 's/^Block size: *//p')
test $((count * each)) -le $((size - 1048576)) || fail 'the file system reaches into the last MiB of its disk'
echo 'GARAM-TEST made again: a disk whose making was cut off'

# The logins' disk is taken away, and the work's is blank again, as a new one is.
closed
dd if=/dev/zero of="$(realpath "$disk")" bs=1M count=16 conv=fsync status=none
gone=$(basename "$(realpath /dev/disk/by-id/virtio-garam-logins)")
echo 1 >"$(realpath "/sys/block/$gone/device")/../remove"
udevadm settle
systemctl start garam-data.service 2>/dev/null && fail 'the system went on without the disk of the logins'
journalctl -b --no-pager -u garam-data.service | grep -q 'there is no disk garam-logins' || fail 'the missing disk was not named'
echo 'GARAM-TEST refused: a system without the disk of the logins'
