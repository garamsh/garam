#!/bin/sh
# Checks sources.sh with a stand-in apt that lists one source, and a stand-in curl that answers for
# Launchpad, which has the other. Every refusal is read beside the accepted control.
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
	for spec; do :; done
	test "$spec" = bash=5.2-1 && cp "$STUB_FIXTURES"/bash/* .
	;;
esac
STUB
cat >"$work/bin/apt-cache" <<'STUB'
#!/bin/sh
# showsrc --only-source <source>: another version than the one built in is listed for glibc.
case $3 in
bash) echo 'Version: 5.2-1' ;;
glibc) echo 'Version: 2.39-9' ;;
esac
STUB
cat >"$work/bin/curl" <<'STUB'
#!/bin/sh
out=; url=
while [ $# -gt 0 ]; do
	case $1 in
	--output) out=$2; shift ;;
	--proto | --retry | --connect-timeout) shift ;;
	-*) ;;
	*) url=$1 ;;
	esac
	shift
done
case $url in
*getPublishedSources*)
	default='{"entries":[{"self_link":"https://lp.invalid/one"}]}'
	echo "${STUB_PUBLISHED:-$default}" >"$out"
	;;
*sourceFileUrls*) printf '["https://lp.invalid/files/glibc.dsc","https://lp.invalid/files/%s"]' "${STUB_NAME:-glibc.tar.xz}" >"$out" ;;
*) cp "$STUB_FIXTURES/glibc/$(echo "${url##*/}" | sed 's/^\.\.%2F//')" "$out" ;;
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
grep -q 'no glibc 2.39-8: from Launchpad' "$work/log" || fail 'what the snapshot lacks was not asked of Launchpad'

! STUB_NO_INDEX=1 run || fail 'a snapshot with no index passed'
! STUB_PUBLISHED='{"entries":[]}' run || fail 'a source nobody has passed'
! STUB_NAME=..%2Fglibc.tar.xz run || fail 'a file named outside its folder passed'
test ! -e "$work/builds/sources/glibc/glibc.tar.xz" || fail 'a file was written outside its folder'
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
