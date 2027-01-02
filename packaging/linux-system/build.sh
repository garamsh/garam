#!/bin/sh
# Builds garam's Linux for this machine's architecture (ADR-0477
# decisions 5 to 7), from Debian 13 at the time of snapshot.debian.org
# in `snapshot` (ADR-0511):
#
#   <out>/macos/system.img      the read-only system, its dm-verity hashes after it
#   <out>/macos/vmlinuz         the kernel, not compressed
#   <out>/macos/initrd.img      opens the system and garam's programs through dm-verity
#   <out>/macos/cmdline         the kernel's command line, with the root hash
#   <out>/windows/system.tar.zst  the file system WSL imports, once unpacked from zstd
#   <out>/source/licenses.tar.zst  the copyright files of those packages and the licences they name
#   <out>/source/sources        each package with its source's name and version, and where to get it;
#                               SOURCES is the address the sources are published at (ADR-0493)
#   <out>/lock                  the packages it was made of
#
# The same inputs make the same files. It fails, after building, where the packages are not those of lock-<arch>, with
# <out>/lock left to read. Given a date of a snapshot, it builds from that one instead and compares no
# packages: the weekly build and the release build do. Runs as root on Ubuntu, with mmdebstrap,
# squashfs-tools, cryptsetup-bin, cpio, gpg, xz and zstd.
set -eu

test $# = 1 || test $# = 2 || { echo "usage: build.sh <out> [<snapshot>]" >&2; exit 2; }
test "$(id -u)" = 0 || { echo "build.sh: must run as root" >&2; exit 1; }
umask 022

here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
mkdir -p "$1"
out=$(cd "$1" && pwd)
test ! -e "$out/macos" && test ! -e "$out/windows" && test ! -e "$out/source" || { echo "build.sh: $out already holds a build" >&2; exit 1; }
work=$(mktemp -d "$out/work.XXXXXX")
trap 'rm -rf "$work"' EXIT
# mmdebstrap's apt reads these folders as its own user.
chmod 755 "$work"

arch=$(dpkg --print-architecture)
snapshot=${2:-$(cat "$here/snapshot")}
# The whole value: grep would pass one whose first line alone is a date.
d='[0-9]'
# shellcheck disable=SC2254
case $snapshot in
$d$d$d$d$d$d$d$d'T'$d$d$d$d$d$d'Z') ;;
*) echo "build.sh: $snapshot is no date of a snapshot" >&2; exit 2 ;;
esac
export LC_ALL=C.UTF-8 TZ=UTC
SOURCE_DATE_EPOCH=$(date -u -d "$(echo "$snapshot" | sed -E 's/^(....)(..)(..)T(..)(..)(..)Z$/\1-\2-\3 \4:\5:\6/')" +%s)
export SOURCE_DATE_EPOCH
debian=https://snapshot.debian.org/archive/debian/$snapshot
security=https://snapshot.debian.org/archive/debian-security/$snapshot
keys=$("$here/keys.sh" "$work/keys")
chmod 755 "$work/keys"

root=$work/root
# A snapshot's indexes are past the date they were valid until, which is what a snapshot is.
mmdebstrap --mode=root --variant=apt --format=directory --architectures="$arch" \
	--aptopt='Acquire::Check-Valid-Until "false"' \
	--aptopt='APT::Install-Recommends "false"' \
	--aptopt='Acquire::Retries "5"' \
	--dpkgopt='path-exclude=/usr/share/man/*' \
	--dpkgopt='path-exclude=/usr/share/locale/*' \
	--dpkgopt='path-exclude=/usr/share/doc/*' \
	--dpkgopt='path-include=/usr/share/doc/*/copyright' \
	--include="$(grep -v '^#' "$here/packages" | grep . | paste -s -d ,)" \
	--skip=essential/unlink \
	--customize-hook="\"$here/record.sh\" \"\$1\" \"$work\"" \
	trixie "$root" \
	"deb [signed-by=$keys] $debian trixie main" \
	"deb [signed-by=$keys] $debian trixie-updates main" \
	"deb [signed-by=$keys] $security trixie-security main"

cp "$work/lock" "$out/lock"
# Every package installed is one written down.
dpkg-query --admindir="$root/var/lib/dpkg" -W -f '${Package} ${Version}\n' | sort >"$work/installed"
cut -d ' ' -f 1,2 "$work/lock" | sort | comm -13 - "$work/installed" >"$work/unrecorded"
if [ -s "$work/unrecorded" ]; then
	echo "build.sh: installed and not written down:" >&2
	cat "$work/unrecorded" >&2
	exit 1
fi
# The sources the system says it was made from, held to the keys of its
# own keyring: the build's paths are not the system's.
signed=/usr/share/keyrings/debian-archive-keyring.pgp
test -f "$root$signed" || { echo "build.sh: the system holds no $signed" >&2; exit 1; }
rm -f "$root"/etc/apt/sources.list.d/*
{
	echo "deb [signed-by=$signed] $debian trixie main"
	echo "deb [signed-by=$signed] $debian trixie-updates main"
	echo "deb [signed-by=$signed] $security trixie-security main"
} >"$root/etc/apt/sources.list"
# The system does not carry Debian's name as its own, and says to tools
# what it is made of (ADR-0511 decision 8).
{
	echo "NAME=\"garam's Linux\""
	echo "PRETTY_NAME=\"garam's Linux\""
	grep -E '^(ID|VERSION_ID|VERSION_CODENAME)=' "$root/usr/lib/os-release"
} >"$work/os-release"
install -m 644 "$work/os-release" "$root/usr/lib/os-release"
sed -i "s/the Debian GNU\/Linux system/garam's Linux/; s/Debian GNU\/Linux [0-9]*/garam's Linux/; s/Debian GNU\/Linux/garam's Linux/" \
	"$root/etc/issue" "$root/etc/issue.net" "$root/etc/motd"

# What both systems are.
cp -a --no-preserve=ownership "$here/files/both/." "$root/"
install -d "$root/etc/garam-bot/declarations" "$root/etc/garam-bot/bindings" "$root/etc/garam-bot/admit.d"
install -m 644 "$repo/bot/packaging/daemon.env" "$root/etc/garam-bot/daemon.env"
install -m 644 "$repo/bot/packaging/workspaceclass.yaml" "$root/etc/garam-bot/declarations/workspaceclass-standard.yaml"
install -m 644 "$repo/bot/packaging/workspaceclass-container.yaml" "$root/etc/garam-bot/declarations/workspaceclass-container.yaml"
install -m 644 "$repo/bot/packaging/garam-bot-daemon.service" "$repo/bot/packaging/garam-bot-runner@.service" \
	"$repo/bot/packaging/garam-bots.slice" "$root/usr/lib/systemd/user/"
install -m 644 "$repo"/bot/packaging/tmpfiles/*.conf "$root/usr/lib/tmpfiles.d/"
install -D -m 644 "$repo/packaging/packages-key.asc" "$root/usr/share/garam/packages-key.asc"
# garam's copy of bubblewrap and its AppArmor profile, which the daemon
# starts sandboxes with, as the .deb has them.
install -D -m 644 "$repo/packaging/apparmor/garam-bwrap" "$root/etc/apparmor.d/garam-bwrap"
install -D -m 644 "$repo/packaging/apparmor/garam-bot-daemon-bwrap.conf" \
	"$root/usr/lib/systemd/user/garam-bot-daemon.service.d/bwrap.conf"
install -D -m 755 "$root/usr/bin/bwrap" "$root/usr/lib/garam/bwrap"

# The one account, which runs the daemon and every bot's sandbox.
useradd --root "$root" --uid 1000 --user-group --no-create-home --shell /bin/bash garam
install -d -o 1000 -g 1000 -m 700 "$root/home/garam"
others=$(awk -F : '($3 >= 1000 && $3 != 65534 && $1 != "garam") { print $1 }' "$root/etc/passwd")
test -z "$others" || { echo "build.sh: accounts beside garam: $others" >&2; exit 1; }

systemctl --root="$root" --global enable garam-bot-daemon.service
# Nothing updates the system from within, and nobody signs in at a console.
systemctl --root="$root" mask apt-daily.timer apt-daily-upgrade.timer dpkg-db-backup.timer \
	systemd-firstboot.service getty@.service serial-getty@.service console-getty.service

echo garam >"$root/etc/hostname"
printf '127.0.0.1 localhost garam\n::1 localhost ip6-localhost ip6-loopback\n' >"$root/etc/hosts"
: >"$root/etc/machine-id"
echo 'APT::Install-Recommends "false";' >"$root/etc/apt/apt.conf.d/90garam"

# What differs from one build to the next, and nothing needs.
rm -f "$root/etc/apt/apt.conf.d/99mmdebstrap" "$root/etc/resolv.conf" "$root/var/lib/dbus/machine-id" \
	"$root/var/cache/ldconfig/aux-cache" "$root/var/lib/systemd/catalog/database"
rm -rf "$root"/var/log/* "$root"/var/cache/apt/* "$root"/var/lib/apt/lists/* "$root"/var/cache/apparmor/*
find "$root" -xdev -name __pycache__ -type d -prune -exec rm -rf {} +

kroot=$work/kroot
for deb in "$work"/kernel/*.deb; do
	dpkg-deb -x "$deb" "$kroot"
done
release=$(basename "$kroot"/boot/vmlinuz-* | sed 's/^vmlinuz-//')
if [ -d "$kroot/usr/lib/modules" ] && [ ! -e "$kroot/lib" ]; then
	ln -s usr/lib "$kroot/lib"
fi
depmod -b "$kroot" "$release"

# programs_of <system>: garam's programs are not the system's. Their release's image is mounted in this
# folder, and the units find them at the paths they name.
programs_of() {
	install -d "$1/usr/lib/garam/programs"
	ln -s ../lib/garam/programs/garam-bot "$1/usr/bin/garam-bot"
	ln -s programs/garam-linux-bridge "$1/usr/lib/garam/garam-linux-bridge"
	systemctl --root="$1" --global enable garam-egress.service
}

macos() {
	dir=$out/macos
	mkdir "$dir"
	system=$work/macos
	cp -a "$root" "$system"
	cp -a --no-preserve=ownership "$here/files/macos/." "$system/"
	mkdir -p "$system/usr/lib/modules"
	cp -a "$kroot/lib/modules/$release" "$system/usr/lib/modules/"
	install -m 644 /dev/null "$system/etc/fstab"
	# The initial RAM disk mounts their release's image of garam's programs (ADR-0501).
	programs_of "$system"
	systemctl --root="$system" enable systemd-networkd.service systemd-resolved.service \
		garam-linux-bridge.socket garam-resolv.path garam-resolv.service garam-clock.service
	ln -s ../run/garam-resolv.conf "$system/etc/resolv.conf"

	# The modules the system is opened with: the initial RAM disk has
	# them unpacked, in the order they have to be loaded.
	initrd=$work/initrd
	mkdir -p "$initrd"/proc "$initrd"/sys "$initrd"/dev "$initrd"/newroot "$initrd"/modules \
		"$initrd"/usr/bin "$initrd"/usr/sbin "$initrd"/usr/lib
	ln -s usr/bin "$initrd/bin"
	ln -s usr/sbin "$initrd/sbin"
	ln -s usr/lib "$initrd/lib"
	test "$arch" != amd64 || { mkdir "$initrd/usr/lib64" && ln -s usr/lib64 "$initrd/lib64"; }
	install -m 755 "$here/initrd/init" "$initrd/init"
	install -m 755 "$root/usr/bin/busybox" "$initrd/usr/bin/busybox"
	install -m 755 "$root/usr/sbin/veritysetup" "$initrd/usr/sbin/veritysetup"
	for lib in $(chroot "$root" ldd /usr/sbin/veritysetup | grep -o '/[^ ]*'); do
		install -D -m 755 "$(chroot "$root" readlink -f "$lib" | sed "s|^|$root|")" "$initrd$lib"
	done
	for module in virtio_pci virtio_blk dm_verity squashfs; do
		modprobe -d "$kroot" -S "$release" --show-depends "$module"
	done | awk '$1 == "insmod" && !seen[$2]++ { print $2 }' >"$work/modules"
	while read -r path; do
		name=$(basename "$path" .xz)
		case $path in
		*.xz) xz -d -c "$path" >"$initrd/modules/$name" ;;
		*) cp "$path" "$initrd/modules/$name" ;;
		esac
		echo "/modules/$name" >>"$initrd/modules/order"
	done <"$work/modules"
	find "$initrd" -exec touch -h -d "@$SOURCE_DATE_EPOCH" {} +
	(cd "$initrd" && find . -print0 | sort -z | cpio --quiet --null -o -H newc --reproducible -R 0:0) |
		zstd -q -19 -T1 >"$dir/initrd.img"

	# Virtualization.framework takes the kernel itself, not a compressed one.
	if gzip -t "$kroot/boot/vmlinuz-$release" 2>/dev/null; then
		zcat "$kroot/boot/vmlinuz-$release" >"$dir/vmlinuz"
	else
		cp "$kroot/boot/vmlinuz-$release" "$dir/vmlinuz"
	fi
	# Whatever the package's file allows, the app and the tests read it.
	chmod 644 "$dir/vmlinuz"

	image=$dir/system.img
	env -u SOURCE_DATE_EPOCH mksquashfs "$system" "$image" -noappend -no-progress -quiet \
		-comp zstd -Xcompression-level 19 -mkfs-time "$SOURCE_DATE_EPOCH" -all-time "$SOURCE_DATE_EPOCH"
	size=$(stat -c %s "$image")
	test $((size % 4096)) = 0
	salt=$(sha256sum "$image" | cut -d ' ' -f 1)
	uuid=$(echo "$salt" | sed -E 's/^(.{8})(.{4})(.{4})(.{4})(.{12}).*/\1-\2-\3-\4-\5/')
	hash=$(veritysetup format --data-block-size=4096 --hash-block-size=4096 \
		--data-blocks=$((size / 4096)) --hash-offset="$size" --salt="$salt" --uuid="$uuid" \
		"$image" "$image" | awk '/^Root hash:/ { print $3 }')
	test -n "$hash"
	echo "console=hvc0 quiet loglevel=3 panic=1 systemd.volatile=state garam.verity=$hash garam.hashoffset=$size" \
		>"$dir/cmdline"
}

windows() {
	dir=$out/windows
	mkdir "$dir"
	system=$work/windows
	cp -a "$root" "$system"
	cp -a --no-preserve=ownership "$here/files/windows/." "$system/"
	# Root in the distribution mounts it, as the app has it do (ADR-0507).
	programs_of "$system"
	# /tmp stays on the disk, whose memory the PC's other distributions
	# share.
	systemctl --root="$system" mask tmp.mount
	# WSL gives the network and the names.
	systemctl --root="$system" disable systemd-networkd.service systemd-resolved.service \
		systemd-networkd-wait-online.service
	systemctl --root="$system" mask systemd-networkd.service systemd-resolved.service \
		systemd-networkd-wait-online.service
	install -d "$system/var/lib/systemd/linger"
	install -m 644 /dev/null "$system/var/lib/systemd/linger/garam"
	# No disks to look for: the work and the logins are folders, which say their form from the start.
	logins=$system/home/garam/.local/state/garam-bot/logins
	for folder in .local .local/state .local/state/garam-bot .local/state/garam-bot/logins; do
		install -d -o 1000 -g 1000 -m 700 "$system/home/garam/$folder"
	done
	for folder in "$system/home/garam" "$logins"; do
		echo 1 >"$folder/.garam-data"
		chown 1000:1000 "$folder/.garam-data"
	done
	tar -C "$system" --sort=name --numeric-owner --mtime="@$SOURCE_DATE_EPOCH" \
		--format=posix --pax-option=exthdr.name=%d/PaxHeaders/%f,delete=atime,delete=ctime \
		--xattrs --xattrs-include=security.capability -cf - . |
		zstd -q -19 -T1 >"$dir/system.tar.zst"
}

# The licences go out with the packages, and say where each one's source is had (ADR-0487).
sources_of() {
	dir=$out/source
	mkdir "$dir"
	licenses=$work/licenses
	mkdir -p "$licenses/usr/share"
	cp -a "$root/usr/share/common-licenses" "$licenses/usr/share/"
	(cd "$root" && find usr/share/doc -name copyright -print0 | sort -z | xargs -0 cp -a --parents -t "$licenses")
	# The kernel and its modules are unpacked, not installed, and are not in the root.
	(cd "$kroot" && find usr/share/doc -name copyright -print0 | sort -z | xargs -0 cp -a --parents -t "$licenses")
	tar -C "$licenses" --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$SOURCE_DATE_EPOCH" \
		--mode='u+rwX,go+rX,go-w' --format=posix --pax-option=exthdr.name=%d/PaxHeaders/%f,delete=atime,delete=ctime \
		-cf - . | zstd -q -19 -T1 >"$dir/licenses.tar.zst"
	{
		echo "# The sources of the Debian packages this system is made of. Each line is: package version"
		echo "# source source-version [what else was built in]. The files of a source are at"
		echo "#   ${SOURCES:?build.sh: SOURCES is unset}/<source>/<source-version, its : written _>/"
		echo "# and <source>_<source-version without its epoch>.dsc there names the others."
		echo "# The system is made from Debian 13, with files of garam's added. garam is not affiliated with"
		echo "# Debian. Debian is a registered trademark owned by Software in the Public Interest, Inc."
		cat "$work/sources"
	} >"$dir/sources"
}

macos
windows
sources_of
(cd "$out" && sha256sum macos/* windows/* source/*)
du -b "$out"/macos/* "$out"/windows/*
# Last, so that a build whose packages moved still shows what else is wrong with it.
test $# = 2 || diff -u "$here/lock-$arch" "$out/lock" || {
	echo "build.sh: the packages are not those of lock-$arch" >&2
	exit 1
}
