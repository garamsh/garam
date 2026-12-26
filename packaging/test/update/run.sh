#!/bin/sh
# Runs scenes of an update in a fresh VM of a distribution
# (docs/architecture/desktop-update.md §How it is verified).
#
#   run.sh <distro> [<scene>...]
#     <distro> is ubuntu-26.04, ubuntu-24.04, debian-13, fedora or arch.
#     <scene> is a file of scenes/ without its .sh. With none, the VM is
#     set up and no more.
#
# The VM is qemu's, of the distribution's own cloud image, with a test
# account and stand-ins of the engine and the model: nothing of the PC
# that runs this is read or changed, and no real account is used. The
# first run of a distribution sets it up and keeps that disk, and every
# scene starts on it as it was then. What build.sh made is what is
# installed.
#
# UPDATE_TEST_DIR holds the images, the disks and the packages
# (packaging/test/update/out). UPDATE_TEST_WRAP goes before qemu, for a
# PC that starts heavy work by a command of its own. UPDATE_TEST_KEEP=1
# leaves the VM running and says how to reach it.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
work=${UPDATE_TEST_DIR:-$here/out}
mkdir -p "$work"
work=$(cd "$work" && pwd)

die() {
	echo "update-test: $1" >&2
	exit 1
}
test $# -ge 1 || die 'takes <distro> [<scene>...]'
distro=$1
shift

# image <url> <checksums url>: the image, checked by what its publisher
# lists.
image() {
	file=$work/images/${1##*/}
	test ! -s "$file" || return 0
	mkdir -p "$work/images"
	curl -fsSL -o "$file.new" "$1"
	curl -fsSL "$2" >"$file.sums"
	case ${2##*/} in
	SHA512SUMS) sum=$(sha512sum "$file.new") ;;
	*) sum=$(sha256sum "$file.new") ;;
	esac
	grep -q "${sum%% *}" "$file.sums" || die "$1 is not what its publisher lists"
	mv "$file.new" "$file"
}
case $distro in
ubuntu-26.04 | ubuntu-24.04)
	release=${distro#ubuntu-}
	at=https://cloud-images.ubuntu.com/releases/$release/release
	image "$at/ubuntu-$release-server-cloudimg-amd64.img" "$at/SHA256SUMS"
	;;
debian-13)
	at=https://cloud.debian.org/images/cloud/trixie/latest
	image "$at/debian-13-generic-amd64.qcow2" "$at/SHA512SUMS"
	;;
fedora)
	at=https://dl.fedoraproject.org/pub/fedora/linux/releases/45/Cloud/x86_64/images
	image "$at/Fedora-Cloud-Base-Generic-45-1.4.x86_64.qcow2" "$at/Fedora-Cloud-45-1.4-x86_64-CHECKSUM"
	;;
arch)
	at=https://geo.mirror.pkgbuild.com/images/latest
	image "$at/Arch-Linux-x86_64-cloudimg.qcow2" "$at/Arch-Linux-x86_64-cloudimg.qcow2.SHA256"
	;;
*) die "there is no image of $distro" ;;
esac
case $distro in
fedora) packages='*.rpm' ;;
arch) packages='*.pkg.tar.zst' ;;
*) packages='*.deb' ;;
esac
for scene in "$@"; do
	test -f "$here/scenes/$scene.sh" || die "there is no scene $scene"
done
test $# -eq 0 || test -s "$work/dist/versions" || die 'there is no package to install: run build.sh first'

vm=$work/$distro
qemu=
mkdir -p "$vm"
# A key of this test alone.
test -s "$work/ssh" || ssh-keygen -q -t ed25519 -N '' -f "$work/ssh"

# in_vm <command>: runs it in the VM as the person.
in_vm() {
	ssh -q -i "$work/ssh" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
		-o ConnectTimeout=4 -o ServerAliveInterval=15 -p "$port" tester@127.0.0.1 "$@"
}

# on <command>: runs it in the person's session, and stops at the first
# that fails.
on() { in_vm "set -e; cd ~/kit; . ./session.sh; $*" </dev/null; }

# monitor <word>...: says it to qemu.
monitor() { python3 "$here/monitor.py" "$vm/monitor" "$*"; }

# answers waits until the VM answers.
answers() {
	for _ in $(seq 90); do
		in_vm true 2>/dev/null && return 0
		sleep 1
	done
	die "$distro does not answer: $vm/serial.log"
}

# boot <disk>: starts the VM on it.
boot() {
	port=$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')
	rm -f "$vm/pid" "$vm/monitor"
	# shellcheck disable=SC2086 # the command that wraps qemu is words
	${UPDATE_TEST_WRAP:-} qemu-system-x86_64 -enable-kvm -cpu host -smp 2 -m "${UPDATE_TEST_MEMORY:-2048}" -display none \
		-drive "file=$1,if=virtio" -drive "file=$vm/seed.iso,format=raw,if=virtio,readonly=on" \
		-nic "user,model=virtio-net-pci,hostfwd=tcp:127.0.0.1:$port-:22" \
		-serial "file:$vm/serial.log" -monitor "unix:$vm/monitor,server,nowait" -pidfile "$vm/pid" >"$vm/qemu.log" 2>&1 &
	qemu=$!
	while [ ! -S "$vm/monitor" ]; do
		kill -0 "$qemu" 2>/dev/null || die "qemu does not run: $(tail -n 3 "$vm/qemu.log")"
		sleep 1
	done
	answers
}
halt() {
	if test -S "$vm/monitor"; then
		monitor quit >/dev/null 2>&1 || true
	else
		kill "$qemu" 2>/dev/null || true
	fi
	wait 2>/dev/null || true
}

# power_cut takes the VM's power away and gives it back.
power_cut() {
	monitor system_reset
	sleep 3
	answers
	echo "update-test: the power was cut"
}
trap 'halt' EXIT
trap 'exit 1' INT TERM

# copy gives the VM the files of guest/ as they are now, with the
# engine's stand-in where a bot finds it.
copy() {
	(cd "$here/guest" && tar -cf - .) | in_vm 'mkdir -p kit && tar -xf - -C kit && cd kit &&
		sudo install -m 0755 claude /usr/bin/claude && sudo install -D -m 0644 -t /usr/lib/garam-test model.py reach.py calls.py visit.py'
}

# The disk that every scene starts on.
if test ! -s "$vm/ready.qcow2"; then
	mkdir -p "$vm/seed"
	printf 'instance-id: %s\nlocal-hostname: %s\n' "$distro" garam-test >"$vm/seed/meta-data"
	cat >"$vm/seed/user-data" <<EOF
#cloud-config
users:
  - name: tester
    shell: /bin/bash
    sudo: ALL=(ALL) NOPASSWD:ALL
    ssh_authorized_keys: ["$(cat "$work/ssh.pub")"]
EOF
	(cd "$vm/seed" && bsdtar -cf ../seed.iso --format=iso9660 --options volume-id=cidata user-data meta-data)
	rm -f "$vm/making.qcow2"
	qemu-img create -q -f qcow2 -b "$file" -F qcow2 "$vm/making.qcow2" 30G
	boot "$vm/making.qcow2"
	copy
	in_vm 'cloud-init status --wait >/dev/null; sudo sh kit/setup.sh' >"$vm/setup.log" 2>&1 || die "$distro was not set up: $vm/setup.log"
	in_vm 'sudo sync; sudo systemctl poweroff' || true
	wait
	mv "$vm/making.qcow2" "$vm/ready.qcow2"
fi

test $# -eq 0 || . "$work/dist/versions"
failed=
for scene in "$@"; do
	rm -f "$vm/scene.qcow2"
	qemu-img create -q -f qcow2 -b "$vm/ready.qcow2" -F qcow2 "$vm/scene.qcow2"
	boot "$vm/scene.qcow2"
	copy
	# Every archive, and the packages of this distribution.
	(cd "$work" && find dist -type f ! -name '*.deb' ! -name '*.rpm' ! -name '*.zst' -o -name "$packages" | tar -cf - -T -) | in_vm 'tar -xf - -C kit'
	echo "update-test: $distro $scene"
	# In the background, since a shell that is asked whether it failed
	# does not stop at what fails in it.
	(
		set -eu
		# shellcheck disable=SC1090 # the scene that was named
		. "$here/scenes/$scene.sh"
	) &
	if wait $!; then
		echo "update-test: $distro $scene passed"
	else
		echo "update-test: $distro $scene FAILED" >&2
		failed="$failed $scene"
		on 'sh ./said.sh' >"$vm/$scene.log" 2>&1 || true
		echo "update-test: what the VM said is in $vm/$scene.log" >&2
	fi
	if test -n "${UPDATE_TEST_KEEP:-}"; then
		echo "update-test: ssh -i $work/ssh -p $port tester@127.0.0.1; it ends with this command"
		wait
	fi
	halt
done
test -z "$failed" || die "$distro failed:$failed"
