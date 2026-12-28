#!/bin/sh
# mmdebstrap's customize hook of build.sh: writes down every package the system was made of, by name,
# version and SHA-256, and fetches the kernel of the macOS system from the same snapshot.
set -eu
root=$1
work=$2

mkdir -p "$work/kernel"
cd "$work/kernel"
image=$(APT_CONFIG=$MMDEBSTRAP_APT_CONFIG apt-cache depends linux-image-virtual |
	awk '$1 == "Depends:" && $2 ~ /^linux-image-[0-9]/ { print $2; exit }')
test -n "$image"
APT_CONFIG=$MMDEBSTRAP_APT_CONFIG apt-get download "$image" "linux-modules-${image#linux-image-}"

for deb in "$root"/var/cache/apt/archives/*.deb "$work"/kernel/*.deb; do
	name=$(dpkg-deb -f "$deb" Package)
	version=$(dpkg-deb -f "$deb" Version)
	sum=$(sha256sum "$deb" | cut -d ' ' -f 1)
	echo "$name $version $sum"
done | LC_ALL=C sort >"$work/lock"
