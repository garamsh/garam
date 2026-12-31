#!/bin/sh
# Boots the macOS system of a build in QEMU on KVM, the kernel, initial RAM disk and command line as
# built. With a test disk it runs guest.sh there and passes where that did. Without one it says the
# system booted by its boot alone:
#
#   boot.sh pass <build>/macos <test disk>   the daemon answers and the tests pass
#   boot.sh refused <build>/macos <disk>     a system that was changed does not start
#
# GARAM_VM_ACCEL=tcg emulates the processor, where there is no KVM, as on GitHub's arm64 runners.
# <disk> of `refused` is the system disk to start, and the root hash is that of <build>/macos/cmdline
# unless GARAM_CMDLINE gives another.
set -eu

test $# = 3 || { echo "usage: boot.sh pass|refused <macos folder> <test disk | system disk>" >&2; exit 2; }
mode=$1
system=$(cd "$2" && pwd)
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
	# pauth-impdef: the architecture's own pointer authentication is very slow to emulate.
	case $(uname -m) in
	aarch64) accel='-accel tcg -cpu max,pauth-impdef=on' ;;
	*) accel='-accel tcg -cpu max' ;;
	esac
	;;
*) echo "boot.sh: no accelerator $GARAM_VM_ACCEL" >&2; exit 2 ;;
esac

cmdline=${GARAM_CMDLINE:-$(cat "$system/cmdline")}
case $mode in
pass)
	image=$system/system.img
	# What the test adds after the command line that is signed: it mounts its disk and runs from it.
	cmdline="$cmdline systemd.run=\"/bin/sh -c 'mount -o ro /dev/disk/by-id/virtio-garam-test /mnt && exec /mnt/run.sh'\""
	cmdline="$cmdline systemd.run_success_action=poweroff systemd.run_failure_action=poweroff"
	truncate -s 4G "$work/work.img"
	truncate -s 1G "$work/logins.img"
	set -- \
		-drive "if=none,id=work,format=raw,file=$work/work.img" -device virtio-blk-pci,drive=work,serial=garam-work \
		-drive "if=none,id=logins,format=raw,file=$work/logins.img" -device virtio-blk-pci,drive=logins,serial=garam-logins \
		-drive "if=none,id=test,format=raw,readonly=on,file=$disk" -device virtio-blk-pci,drive=test,serial=garam-test
	limit=1500
	;;
refused)
	image=$disk
	set --
	limit=120
	;;
*) echo "boot.sh: no mode $mode" >&2; exit 2 ;;
esac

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

test "$code" != 124 || { echo "boot.sh: the machine did not turn off within ${limit}s" >&2; exit 1; }
case $mode in
pass) grep -q '^GARAM-TEST PASS' "$log" ;;
refused)
	# Refused by what checks it, and nothing of the system started.
	grep -qE 'garam: the system is not the one signed|device-mapper: verity: .*corrupt|dm-verity device corrupted' "$log"
	! grep -qE 'systemd\[1\]|Welcome to' "$log"
	;;
esac
