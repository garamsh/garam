#!/bin/sh
# Boots the macOS system of a build in QEMU on KVM, the kernel, initial RAM disk and command line as
# built. With a test disk it runs guest.sh there and passes where that did. Without one it says the
# system booted by its boot alone:
#
#   boot.sh pass <build>/macos <test disk>   the daemon answers and the tests pass
#   boot.sh refused <build>/macos <disk>     what was changed does not start, for the reason
#                                            GARAM_REASON matches
#   boot.sh locked <build>/macos <logins>    the logins are not opened by GARAM_KEY, and nothing starts:
#                                            the Linux answers GARAM_ANSWER, or else "unreadable"
#
# GARAM_VM_ACCEL=tcg emulates the processor, where there is no KVM, as on GitHub's arm64 runners.
# GARAM_KEY is the key of the logins, 64 bytes in hexadecimal, and GARAM_LOGINS the file `pass` has them
# in, which is made where it is not there. GARAM_BLKDEBUG is a file of QEMU's blkdebug, by which the disk
# of `locked` fails. GARAM_AGAIN has guest.sh look for what the first start left there.
# <disk> of `refused` is the system disk to start, and the root hash is that of <build>/macos/cmdline
# unless GARAM_CMDLINE gives another. The image of garam's programs and the words that open it are those
# of GARAM_PROGRAMS, a folder sign.sh has checked, and GARAM_IMAGE and GARAM_WORDS give others.
# GARAM_SERIAL names the disk of the programs otherwise. With GARAM_POWER_BUTTON set the guest of `pass`
# does not turn itself off: power.py presses the machine's power button, by which it has to.
set -eu

test $# = 3 || { echo "usage: boot.sh pass|refused|locked <macos folder> <test disk | system disk | logins>" >&2; exit 2; }
mode=$1
here=$(cd "$(dirname "$0")" && pwd)
system=$(cd "$2" && pwd)
image_of_programs=${GARAM_IMAGE:-$(echo "${GARAM_PROGRAMS:?}"/*-programs.img)}
words=${GARAM_WORDS-$(cat "$GARAM_PROGRAMS/words")}
disk=$(realpath "$3")
work=$(mktemp -d "${TMPDIR:-/tmp}/garam-boot.XXXXXX")
trap 'rm -rf "$work"' EXIT
log=$work/console

case $(uname -m) in
x86_64) qemu='qemu-system-x86_64 -machine q35' ;;
aarch64) qemu='qemu-system-aarch64 -machine virt' ;;
*) echo "boot.sh: no QEMU for $(uname -m)" >&2; exit 1 ;;
esac

case ${GARAM_VM_ACCEL:-kvm} in
kvm) accel='-enable-kvm -cpu host' ;;
tcg)
	# An emulated system takes many times as long to listen for its key.
	export GARAM_KEY_TRIES=6000
	# pauth-impdef: the architecture's own pointer authentication is very slow to emulate.
	case $(uname -m) in
	aarch64) accel='-accel tcg -cpu max,pauth-impdef=on' ;;
	*) accel='-accel tcg -cpu max' ;;
	esac
	;;
*) echo "boot.sh: no accelerator $GARAM_VM_ACCEL" >&2; exit 2 ;;
esac

# new_disk <file> <MiB>: as the holder makes one, which says in its last block that it never held data.
new_disk() {
	truncate -s "$2M" "$1"
	printf 'garam-data: making' | dd of="$1" bs=4096 seek=$(($2 * 256 - 1)) conv=notrunc status=none
}

# The signed command line is quiet. With this a system that starts says so, which one that passes shows.
cmdline="${GARAM_CMDLINE:-$(cat "$system/cmdline")} $words systemd.show_status=true"
case $mode in
pass)
	image=$system/system.img
	# What the test adds after the command line that is signed: it mounts its disk and runs from it.
	cmdline="$cmdline systemd.run=\"/bin/sh -c 'mount -o ro /dev/disk/by-id/virtio-garam-test /mnt && exec /mnt/run.sh'\""
	test -z "${GARAM_AGAIN:-}" || cmdline="$cmdline garam.test=again"
	success=poweroff
	test -z "${GARAM_POWER_BUTTON:-}" || success=none
	cmdline="$cmdline systemd.run_success_action=$success systemd.run_failure_action=poweroff"
	new_disk "$work/work.img" 4096
	logins=${GARAM_LOGINS:-$work/logins.img}
	test -e "$logins" || new_disk "$logins" 1024
	set -- \
		-drive "if=none,id=work,format=raw,file=$work/work.img" -device virtio-blk-pci,drive=work,serial=garam-work \
		-drive "if=none,id=logins,format=raw,file=$logins" -device virtio-blk-pci,drive=logins,serial=garam-logins \
		-drive "if=none,id=test,format=raw,readonly=on,file=$disk" -device virtio-blk-pci,drive=test,serial=garam-test
	limit=1500
	;;
refused)
	image=$disk
	set --
	limit=120
	;;
locked)
	image=$system/system.img
	new_disk "$work/work.img" 1024
	before=$(sha256sum <"$disk")
	set -- \
		-drive "if=none,id=work,format=raw,file=$work/work.img" -device virtio-blk-pci,drive=work,serial=garam-work \
		-drive "if=none,id=logins,format=raw,file=${GARAM_BLKDEBUG:+blkdebug:$GARAM_BLKDEBUG:}$disk" -device virtio-blk-pci,drive=logins,serial=garam-logins
	limit=120
	;;
*) echo "boot.sh: no mode $mode" >&2; exit 2 ;;
esac

set -- "$@" -drive "if=none,id=programs,format=raw,readonly=on,file=$image_of_programs" \
	-device "virtio-blk-pci,drive=programs,serial=${GARAM_SERIAL:-garam-programs}"

# The PC gives the key over vsock once in a start. A system that is refused never asks for it.
cid=$((3 + $$ % 1000000))
if [ "$mode" != refused ]; then
	set -- "$@" -device "vhost-vsock-pci,guest-cid=$cid"
	python3 -I "$here/key.py" "$cid" "$GARAM_KEY" >"$work/key" 2>&1 &
	key=$!
fi

if [ "$mode" = pass ] && [ -n "${GARAM_POWER_BUTTON:-}" ]; then
	set -- "$@" -qmp "unix:$work/qmp,server=on,wait=off"
	python3 -I "$here/power.py" "$work/qmp" "$log" &
	button=$!
fi

code=0
# shellcheck disable=SC2086
timeout "$limit" $qemu $accel -smp "$(nproc)" -m "${GARAM_VM_MEMORY:-3G}" \
	-nodefaults -no-reboot -display none -serial none \
	-device virtio-serial-pci -chardev "file,id=console,path=$log" -device virtconsole,chardev=console \
	-kernel "$system/vmlinuz" -initrd "$system/initrd.img" -append "$cmdline" \
	-drive "if=none,id=system,format=raw,readonly=on,file=$image" -device virtio-blk-pci,drive=system \
	-netdev user,id=net -device virtio-net-pci,netdev=net \
	"$@" || code=$?
cat "$log"

# lacks <pattern> <what>: the console has none of it. A `!` before grep would end nothing here.
lacks() {
	if grep -qiE "$1" "$log"; then
		echo "boot.sh: $2" >&2
		exit 1
	fi
}
test "$code" != 124 || { echo "boot.sh: the machine did not turn off within ${limit}s" >&2; exit 1; }
if [ "$mode" != refused ]; then
	wait "$key" || { cat "$work/key" >&2; exit 1; }
	cat "$work/key"
	grep -q 'the port is closed' "$work/key"
	lacks "$GARAM_KEY" 'the key is on the console'
fi
test -z "${button:-}" || wait "$button"
case $mode in
pass)
	grep -q 'the Linux says opened' "$work/key"
	grep -q '^GARAM-TEST PASS' "$log"
	grep -q 'Welcome to' "$log"
	;;
locked)
	grep -q "the Linux says ${GARAM_ANSWER:-unreadable}\$" "$work/key"
	grep -q 'garam: the logins were not opened' "$log"
	lacks 'Welcome to' 'the system started'
	test "$(sha256sum <"$disk")" = "$before" || { echo 'boot.sh: the disk of the logins was written' >&2; exit 1; }
	;;
refused)
	# Refused by what checks it, and nothing of the system started.
	grep -qE "${GARAM_REASON:-garam: the system is not the one signed|device-mapper: verity: .*corrupt|dm-verity device corrupted}" "$log"
	lacks 'Welcome to' 'the system started'
	;;
esac
