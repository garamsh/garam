#!/bin/sh
# mmdebstrap's customize hook of build.sh: writes down every package the system was made of, by name,
# version and SHA-256, and fetches the kernel of the macOS system from the same snapshot.
set -eu
root=$1
work=$2

mkdir -p "$work/kernel"
cd "$work/kernel"
# Debian's cloud kernel has no driver for the power button of an arm64
# Mac, by which its holder turns the system off (ADR-0511 decision 1).
case $(dpkg --print-architecture) in
arm64) kernel=linux-image-arm64 ;;
*) kernel=linux-image-cloud-$(dpkg --print-architecture) ;;
esac
image=$(APT_CONFIG=$MMDEBSTRAP_APT_CONFIG apt-cache depends "$kernel" |
	awk '$1 == "Depends:" && $2 ~ /^linux-image-[0-9]/ { print $2; exit }')
test -n "$image"
APT_CONFIG=$MMDEBSTRAP_APT_CONFIG apt-get download "$image"

for deb in "$root"/var/cache/apt/archives/*.deb "$work"/kernel/*.deb; do
	name=$(dpkg-deb -f "$deb" Package)
	version=$(dpkg-deb -f "$deb" Version)
	sum=$(sha256sum "$deb" | cut -d ' ' -f 1)
	echo "$name $version $sum"
	# "Source: name (version)" where either differs from the package's own, and what was linked into it.
	source=$(dpkg-deb -f "$deb" Source)
	of=$(echo "${source:-$name}" | cut -d ' ' -f 1)
	at=$(echo "$source" | sed -n 's/.*(\(.*\)).*/\1/p')
	built=$(dpkg-deb -f "$deb" Built-Using)
	# Debian names the libraries linked into a program apart from these.
	static=$(dpkg-deb -f "$deb" Static-Built-Using)
	built=$built${built:+${static:+, }}$static
	echo "$name $version $of ${at:-$version}${built:+ built-using: $built}" >>"$work/sources.unsorted"
done | LC_ALL=C sort >"$work/lock"
LC_ALL=C sort "$work/sources.unsorted" >"$work/sources"
