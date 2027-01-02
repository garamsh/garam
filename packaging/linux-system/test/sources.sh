#!/bin/sh
# Checks sources.sh with a stand-in apt that lists two sources, as the
# snapshot's index does. Every refusal is read beside the accepted
# control.
set -eu

here=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
fail() {
	echo "sources.sh test: $*" >&2
	test ! -s "$work/log" || cat "$work/log" >&2
	exit 1
}

mkdir -p "$work/bin" "$work/fixtures"
# fixture <source> <version>: the files of a source, as they are served.
fixture() {
	folder=$work/fixtures/$1
	mkdir -p "$folder"
	echo "$1 $2" >"$folder/$1.tar.xz"
	printf 'Source: %s\nVersion: %s\nChecksums-Sha256:\n %s %s %s\n' "$1" "$2" \
		"$(sha256sum "$folder/$1.tar.xz" | cut -d ' ' -f 1)" "$(wc -c <"$folder/$1.tar.xz")" "$1.tar.xz" >"$folder/$1.dsc"
}
cat >"$work/bin/apt-get" <<'STUB'
#!/bin/sh
case $1 in
update) test -z "${STUB_NO_INDEX:-}" ;;
source)
	test -n "${STUB_NO_SOURCE:-}" && exit 1
	for spec; do :; done
	cp "$STUB_FIXTURES/${spec%%=*}"/* .
	;;
esac
STUB
cat >"$work/bin/apt-cache" <<'STUB'
#!/bin/sh
# showsrc --only-source <source>
case $3 in
bash) echo 'Version: 5.2-1' ;;
glibc) echo "Version: ${STUB_GLIBC:-2.39-8}" ;;
esac
STUB
chmod +x "$work/bin/"*

# run: sources.sh over two builds that name bash, with glibc 2.39-8 built into it.
run() {
	rm -rf "$work/builds"
	for arch in amd64 arm64; do
		mkdir -p "$work/builds/linux-$arch/source"
		printf '# the sources\nbash 5.2-1 bash 5.2-1 built-using: glibc (= 2.39-8)\n' >"$work/builds/linux-$arch/source/sources"
	done
	PATH=$work/bin:$PATH STUB_FIXTURES=$work/fixtures "$here/sources.sh" 20270101T000000Z "$work/builds" >"$work/log" 2>&1
}
fixture bash 5.2-1
fixture glibc 2.39-8
run || fail 'the sources were not fetched'
for file in bash/5.2-1/bash.dsc bash/5.2-1/bash.tar.xz glibc/2.39-8/glibc.dsc glibc/2.39-8/glibc.tar.xz; do
	test -s "$work/builds/sources/$file" || fail "$file was not fetched"
done

! STUB_NO_INDEX=1 run || fail 'a snapshot with no index passed'
! STUB_GLIBC=2.39-9 run || fail 'a version the snapshot does not list passed'
grep -q 'the snapshot lists no glibc 2.39-8' "$work/log" || fail 'what the snapshot lacks is not named'
! STUB_NO_SOURCE=1 run || fail 'a source that cannot be had passed'
echo other >"$work/fixtures/glibc/glibc.tar.xz"
! run || fail 'a file that is not the one of its .dsc passed'
fixture glibc 2.39-7
! run || fail 'a .dsc of another version passed'
fixture glibc 2.39-8
echo other >"$work/fixtures/bash/bash.tar.xz"
! run || fail 'a file of the snapshot that is not the one of its .dsc passed'
fixture bash 5.2-1
run || fail 'the restored sources were refused'
echo 'sources.sh: ok'
