#!/bin/sh
# Registers the pacman repository as the download page says, with file
# addresses, installs from it, takes the next releases by a system
# upgrade and installs an earlier one again from its own address, with
# packages and database required to be signed. /first and /last are the
# storage after publish.sh's first and last releases, and $1 is the
# fingerprint of the key. Changes the machine it runs on.
set -eu

ln -s /first /repo
pacman-key --init >/dev/null 2>&1
pacman-key --add /first/signing-key.asc >/dev/null 2>&1
pacman-key --lsign-key "$1" >/dev/null 2>&1
# The repository alone, so that the upgrade reaches no network.
printf '[options]\nArchitecture = x86_64\nSigLevel = Required\n' >/etc/pacman.conf
printf '\n[garam]\nSigLevel = Required\nServer = file:///repo/garam/arch/$arch\n' >>/etc/pacman.conf
installed() {
	test "$(pacman -Q garam)" = "garam 0:$1-1" || test "$(pacman -Q garam)" = "garam $1-1" || {
		echo "install test: pacman has $(pacman -Q garam), want $1" >&2
		exit 1
	}
}
pacman -Sy --noconfirm garam
installed 0.1.0dev.1
# The file lists, signature required.
pacman -Fy --noconfirm
pacman -Fl garam | grep -q . || {
	echo 'install test: pacman -Fl lists no file of garam' >&2
	exit 1
}

ln -sfn /last /repo
pacman -Syyu --noconfirm
installed 0.1.0rc.1

pacman -U --noconfirm file:///repo/garam/arch/x86_64/garam-0.1.0-dev.1-x86_64.pkg.tar.zst
installed 0.1.0dev.1
echo 'repositories test: pacman passed'
