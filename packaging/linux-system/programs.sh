#!/bin/sh
# Makes the image of garam's programs that garam's Linux runs them from (ADR-0501), of this commit:
#
#   <out>/garam-<version>-linux-<architecture>-programs.img  a read-only squashfs of the daemon, its
#                                            adapters, sluice and the bridge, its dm-verity hashes after it
#   <out>/linux-programs.json                the list that names it, which the release signs; of amd64 it
#                                            is linux-programs-amd64.json (ADR-0507)
#
# The same commit and version make the same files with the same versions of Go, squashfs-tools and
# cryptsetup. It needs those three, cryptsetup as cryptsetup-bin has it, and no root.
set -eu

test $# = 3 || { echo "usage: programs.sh <out> <version> <architecture>" >&2; exit 2; }
version=$2
arch=$3
case $version in
'' | *[!0-9A-Za-z.-]*) echo "programs.sh: $version is no version" >&2; exit 2 ;;
esac
case $arch in
arm64) list=linux-programs.json comp=zstd level=19 ;;
# WSL's kernel, which mounts this one, reads no zstd from a squashfs.
amd64) list=linux-programs-amd64.json comp=gzip level=9 ;;
*) echo "programs.sh: no architecture $arch" >&2; exit 2 ;;
esac
umask 022
unset SOURCE_DATE_EPOCH # mksquashfs is told the times and refuses both
export LC_ALL=C TZ=UTC
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
mkdir -p "$1"
out=$(cd "$1" && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/garam-programs.XXXXXX")
trap 'rm -rf "$work"' EXIT
files=$work/files
mkdir "$files"
chmod 755 "$files"

export CGO_ENABLED=0 GOOS=linux GOARCH="$arch"
(cd "$repo/bot" &&
	go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=$version" -o "$files/garam-bot" ./cmd/garam-bot &&
	go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$files/" ./cmd/claude-adapter ./cmd/acp-adapter)
(cd "$repo/garam-desktop" &&
	go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$files/garam-linux-bridge" ./cmd/garam-linux-bridge &&
	go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=$(go list -m -f '{{.Version}}' github.com/garamsh/sluice)" \
		-o "$files/sluice" github.com/garamsh/sluice/cmd/sluice)
chmod 755 "$files"/*

date=$(git -C "$repo" log -1 --format=%ct)
name=garam-$version-linux-$arch-programs.img
image=$work/$name
mksquashfs "$files" "$image" -noappend -no-progress -quiet -all-root -no-xattrs \
	-comp $comp -Xcompression-level $level -mkfs-time "$date" -all-time "$date"
offset=$(stat -c %s "$image")
test $((offset % 4096)) = 0
salt=$(sha256sum "$image" | cut -d ' ' -f 1)
uuid=$(echo "$salt" | sed -E 's/^(.{8})(.{4})(.{4})(.{4})(.{12}).*/\1-\2-\3-\4-\5/')
hash=$(veritysetup format --data-block-size=4096 --hash-block-size=4096 \
	--data-blocks=$((offset / 4096)) --hash-offset="$offset" --salt="$salt" --uuid="$uuid" \
	"$image" "$image" | awk '/^Root hash:/ { print $3 }')
test -n "$hash"
# The list's hash opens the image: a published one cannot be replaced.
veritysetup verify --hash-offset="$offset" "$image" "$image" "$hash"

printf '{"product":"garam-linux-programs","architecture":"%s","version":"%s","image":{"name":"%s","size":%s,"sha256":"%s"},"rootHash":"%s","hashOffset":%s}\n' \
	"$arch" "$version" "$name" "$(stat -c %s "$image")" "$(sha256sum "$image" | cut -d ' ' -f 1)" "$hash" "$offset" \
	>"$work/$list"
install -m 644 "$image" "$work/$list" "$out/"
echo "programs.sh: made $name, $(stat -c %s "$image") bytes"
