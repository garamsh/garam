#!/bin/sh
# Checks record.sh with stand-ins for apt and dpkg: which kernel each
# architecture gets, and that what Debian says was built into a package is
# written down from both of its fields.
set -eu

here=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/root/var/cache/apt/archives"

cat >"$work/bin/dpkg" <<'STUB'
#!/bin/sh
echo "$STUB_ARCH"
STUB
cat >"$work/bin/apt-cache" <<'STUB'
#!/bin/sh
echo "  Depends: linux-image-9-${2#linux-image-}"
STUB
cat >"$work/bin/apt-get" <<'STUB'
#!/bin/sh
: >"$2.deb"
STUB
# dpkg-deb -f <deb> <field>: the package is named by its file.
cat >"$work/bin/dpkg-deb" <<'STUB'
#!/bin/sh
name=$(basename "$2" .deb)
case $3:$name in
Package:*) echo "$name" ;;
Version:*) echo 1.0 ;;
Built-Using:both) echo 'one (= 1)' ;;
Static-Built-Using:both) echo 'two (= 2), three (= 3)' ;;
Static-Built-Using:static) echo 'two (= 2)' ;;
esac
STUB
chmod +x "$work/bin/"*

fail() {
	echo "record.sh test: $1" >&2
	cat "$work/lock" "$work/sources" >&2
	exit 1
}
run() {
	rm -rf "$work/kernel" "$work/lock" "$work/sources" "$work/sources.unsorted"
	PATH=$work/bin:$PATH STUB_ARCH=$1 MMDEBSTRAP_APT_CONFIG=/dev/null "$here/record.sh" "$work/root" "$work"
}
: >"$work/root/var/cache/apt/archives/both.deb"
: >"$work/root/var/cache/apt/archives/static.deb"

run arm64 || fail 'nothing was recorded'
grep -q '^linux-image-9-arm64 ' "$work/lock" || fail "arm64 has not Debian's ordinary kernel"
grep -qxF 'both 1.0 both 1.0 built-using: one (= 1), two (= 2), three (= 3)' "$work/sources" ||
	fail 'what was built into a package is not all written down'
grep -qxF 'static 1.0 static 1.0 built-using: two (= 2)' "$work/sources" ||
	fail 'what was linked into a program is not written down'

run amd64 || fail 'nothing was recorded'
grep -q '^linux-image-9-cloud-amd64 ' "$work/lock" || fail "amd64 has not Debian's cloud kernel"

echo 'record.sh: ok'
