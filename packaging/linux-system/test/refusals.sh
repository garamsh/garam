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
size=$(blockdev --getsize64 "$disk")
marked() { dd if="$disk" iflag=skip_bytes skip=$((size - 4096)) bs=4096 count=1 status=none | grep -q 'garam-data: making'; }
mark() { printf 'garam-data: making' | dd of="$disk" oflag=seek_bytes seek=$((size - 4096)) conv=notrunc,fsync status=none; }
# emptied: nothing where a file system begins.
emptied() {
	dd if=/dev/zero of="$(realpath "$disk")" bs=1M count=16 conv=notrunc,fsync status=none
	udevadm settle
}
# blanked: as the holder makes one.
blanked() { emptied && mark; }
# ends: the file system reaches to the last MiB of its disk and not into it.
ends() {
	blocks=$(dumpe2fs -h "$(realpath "$disk")" 2>/dev/null)
	count=$(echo "$blocks" | sed -n 's/^Block count: *//p')
	each=$(echo "$blocks" | sed -n 's/^Block size: *//p')
	test $((count * each)) -le $((size - 1048576)) || fail 'the file system reaches into the last MiB of its disk'
	test $((count * each)) -gt $((size - 2097152)) || fail 'the file system leaves room on its disk'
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

# As a copy restored with a hole at its start: that it looks new is not enough.
closed
emptied
refused 'an empty disk that nobody says is new' 'cannot be read'

# A new disk whose file system was not all made when the machine stopped: the system's own making,
# cut off after mkfs has written, and without the superblock that it writes last.
closed
blanked
# stand_in <command> <script>: garam-data finds the script in place of the command.
stand_in() {
	mkdir -p /run/garam-test-bin /run/systemd/system/garam-data.service.d
	printf '#!/bin/sh\n%s\n' "$2" >"/run/garam-test-bin/$1"
	chmod 755 "/run/garam-test-bin/$1"
	printf '[Service]\nEnvironment=PATH=/run/garam-test-bin:/usr/sbin:/usr/bin:/sbin:/bin\n' \
		>/run/systemd/system/garam-data.service.d/zz-test.conf
	systemctl daemon-reload
}
stand_down() {
	rm -r /run/systemd/system/garam-data.service.d /run/garam-test-bin
	systemctl daemon-reload
}
stand_in mkfs.ext4 "$(command -v mkfs.ext4) \"\$@\"
dd if=/dev/zero of=$disk bs=1024 seek=1 count=1 conv=notrunc,fsync status=none
exit 1"
systemctl start garam-data.service 2>/dev/null && fail 'a disk whose making failed was opened'
marked || fail 'a disk whose making was cut off does not say so'
stand_down
closed
udevadm settle
systemctl start garam-data.service || fail 'a disk whose making was cut off was not made again'
test "$(cat $work/.garam-data)" = 1 || fail 'the disk made again does not say its form'
marked && fail 'a disk that was made still says that it is being made'
ends
echo 'GARAM-TEST made again: a disk whose making was cut off'

# A disk that the PC made larger, by a file system that is smaller than its disk.
closed
mkfs.ext4 -q -F -L garam-work -E root_owner=1000:1000,nodiscard "$(realpath "$disk")" 256M
on_work 'echo 1 >.garam-data && echo kept >kept'
systemctl start garam-data.service || fail 'a disk that was made larger was not opened'
test "$(cat $work/kept)" = kept || fail 'a disk that was made larger lost its data'
ends
echo 'GARAM-TEST grown: a disk that was made larger'

# One whose file system has an error on record, which the kernel does not grow.
closed
mkfs.ext4 -q -F -L garam-work -E root_owner=1000:1000,nodiscard "$(realpath "$disk")" 256M
on_work 'echo 1 >.garam-data && echo kept >kept'
tune2fs -E force_fsck "$(realpath "$disk")" >/dev/null || fail 'no error was put on record'
systemctl start garam-data.service || fail 'a disk that cannot be grown was not opened'
journalctl -b --no-pager -u garam-data.service | grep -q 'disk garam-work cannot be grown' || fail 'it is not said that the disk was not grown'
test "$(cat $work/kept)" = kept || fail 'a disk that cannot be grown lost its data'
echo 'GARAM-TEST kept: a disk that cannot be grown'
closed
e2fsck -fy "$(realpath "$disk")" >/dev/null
systemctl start garam-data.service || fail 'a disk that was repaired was not opened'
ends

# A disk that was made and used, and still says that it is being made, is never made again.
closed
on_work 'echo kept >kept'
mark
systemctl start garam-data.service || fail 'a used disk that still says it is being made was not opened'
test "$(cat $work/kept)" = kept || fail 'a used disk that says it is being made was made again'
marked && fail 'a used disk still says that it is being made'
echo 'GARAM-TEST kept: a used disk that said it was being made'

# The mark cannot be taken away once: the start fails, and so does the next over the mounted disk.
closed
blanked
stand_in dd "case \"\$*\" in *if=/dev/zero*) test -e /run/garam-test-once || { touch /run/garam-test-once; exit 1; } ;; esac
exec $(command -v dd) \"\$@\""
systemctl start garam-data.service 2>/dev/null && fail 'a mark that could not be taken away passed'
test -e /run/garam-test-once || fail 'the mark was not tried'
systemctl start garam-data.service 2>/dev/null && fail 'a mounted disk that says it is being made passed'
mountpoint -q "$work" || fail 'the disk is not mounted'
echo kept >$work/kept
stand_down
closed
rm /run/garam-test-once
systemctl start garam-data.service || fail 'the disk was not opened on the next start'
test "$(cat $work/kept)" = kept || fail 'the disk was made again over its data'
marked && fail 'the disk still says that it is being made'
echo 'GARAM-TEST kept: a disk whose mark stayed once'

# The logins' disk is not opened, and the work's is a new one.
closed
blanked
# The system has none of device mapper's udev rules, whose word a close would wait for without end.
DM_DISABLE_UDEV=1 cryptsetup close garam-logins || fail 'the disk of the logins is not closed'
udevadm settle
systemctl start garam-data.service 2>/dev/null && fail 'the system went on without the disk of the logins'
journalctl -b --no-pager -u garam-data.service | grep -q 'there is no disk garam-logins' || fail 'the missing disk was not named'
echo 'GARAM-TEST refused: a system without the disk of the logins'
