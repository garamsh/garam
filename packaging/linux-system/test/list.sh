#!/bin/sh
# Checks sign.sh and publish.sh with a key made here, stand-in builds, and a stand-in curl and S3 client
# that keep what is published in a folder. Every refusal is read beside the accepted control.
set -eu

here=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
fail() {
	echo "list.sh: $*" >&2
	test ! -s "$work/log" || cat "$work/log" >&2
	exit 1
}

mkdir "$work/bin" "$work/public"
cat >"$work/bin/curl" <<'STUB'
#!/bin/sh
out=; url=
while [ $# -gt 0 ]; do
	case $1 in
	--output) out=$2; shift ;;
	--silent | --show-error | --head) ;;
	--write-out | --connect-timeout | --speed-limit | --speed-time) shift ;;
	*) url=$1 ;;
	esac
	shift
done
file=$STUB_PUBLIC/${url#https://public.invalid/}
test -f "$file" || { printf 404; exit 0; }
test "$out" = /dev/null || cp "$file" "$out"
printf 200
STUB
cat >"$work/bin/aws" <<'STUB'
#!/bin/sh
test "$1" != configure || exit 0
# --endpoint-url <url> s3 cp <file> s3://<bucket>/<key> ...
file=$STUB_PUBLIC/${6#s3://bucket/}
mkdir -p "${file%/*}"
cp "$5" "$file"
echo "${6#s3://bucket/}" >>"$STUB_PUBLIC/../sent"
STUB
chmod +x "$work/bin/curl" "$work/bin/aws"

# key <name>: a packages key of its own, with a subkey that signs.
key() {
	mkdir -m 700 "$work/$1"
	gpg --homedir "$work/$1" --batch --quiet --passphrase '' --quick-generate-key 'test <test@example.invalid>' ed25519 cert never 2>/dev/null
	gpg --homedir "$work/$1" --batch --quiet --passphrase '' --quick-add-key \
		"$(gpg --homedir "$work/$1" --batch --quiet --with-colons --list-keys 2>/dev/null | awk -F: '$1 == "fpr" { print $10; exit }')" ed25519 sign 1d
	gpg --homedir "$work/$1" --batch --quiet --armor --export >"$work/$1.public.asc"
	gpg --homedir "$work/$1" --batch --quiet --armor --export-secret-subkeys >"$work/$1.secret.asc"
}
key ours
key theirs

# builds <dir> <text>: two builds as build.sh leaves them, their contents saying <text>.
builds() {
	for arch in amd64 arm64; do
		mkdir -p "$1/linux-$arch/macos" "$1/linux-$arch/windows" "$1/linux-$arch/source"
		for file in macos/cmdline macos/initrd.img macos/system.img macos/vmlinuz windows/system.tar.zst \
			source/licenses.tar.zst source/sources; do
			echo "$arch $file $2" >"$1/linux-$arch/$file"
		done
		printf 'bash %s %064d\n' "$2" 1 >"$1/linux-$arch/lock"
	done
}
builds "$work/first" 1
builds "$work/second" 2

# sign <key> <snapshot> <oldest> <builds> <out>, each a second after the one before.
now=1800000000
sign() {
	echo "$3" >"$work/oldest"
	now=$((now + 1))
	LINUX_NOW=$now PACKAGES_SIGNING_KEY_FILE=$work/$1.secret.asc PACKAGES_PUBLIC_KEY_FILE=$work/ours.public.asc \
		LINUX_OLDEST_FILE=$work/oldest "$here/sign.sh" "$2" 1.2.3 "$4" "$5" >"$work/log" 2>&1
}
# publish <signed> <builds>
publish() {
	rm -f "$work/sent"
	PATH=$work/bin:$PATH STUB_PUBLIC=$work/public PACKAGES_PUBLIC_KEY_FILE=$work/ours.public.asc \
		RELEASES_ENDPOINT=https://storage.invalid RELEASES_BUCKET=bucket RELEASES_PUBLIC=https://public.invalid \
		AWS_ACCESS_KEY_ID=id AWS_SECRET_ACCESS_KEY=secret "$here/publish.sh" "$1" "$2" >"$work/log" 2>&1
}
# refused <what> <command...>: the command fails and nothing is sent.
refused() {
	what=$1
	shift
	rm -f "$work/sent"
	! "$@" || fail "$what was accepted"
	test ! -e "$work/sent" || fail "$what was refused after something was sent"
}
a=20270101T000000Z
b=20270108T000000Z
c=20270115T000000Z

refused 'a system older than the oldest it allows' sign ours $a $b "$work/first" "$work/none"
refused 'another key' sign theirs $a $a "$work/first" "$work/none"
test ! -e "$work/none" || fail 'a refused signing wrote something'

sign ours $b $a "$work/first" "$work/b" || fail 'the first list was not signed'
# The signed bytes of a published file, altered and sealed again under the signature of the old ones.
node "$here/list.mjs" open "$work/b/list.json" "$work/b.list" "$work/signature"
sed 's/"release": "1.2.3"/"release": "9.9.9"/' "$work/b.list" >"$work/altered"
! cmp -s "$work/b.list" "$work/altered" || fail 'the list was not altered'
mkdir "$work/forged"
node "$here/list.mjs" seal "$work/altered" "$work/signature" >"$work/forged/list.json"
refused 'a list changed after it was signed' publish "$work/forged" "$work/first"
refused 'files that are not the listed ones' publish "$work/b" "$work/second"
publish "$work/b" "$work/first" || fail 'the first list was not published'
test "$(wc -l <"$work/sent")" = 15 || fail 'not fourteen files and the list'
test "$(tail -n 1 "$work/sent")" = garam/linux-system/list.json || fail 'the list did not go last'
cmp -s "$work/first/linux-arm64/macos/system.img" "$work/public/garam/linux-system/$b-1.2.3/arm64/macos/system.img" ||
	fail 'a file is not at the path the list names'

refused 'a list already published' publish "$work/b" "$work/first"
# A newer list of the same system, whose files are where the published ones are.
sign ours $b $a "$work/first" "$work/again" || fail 'a list was not signed'
refused 'files that are published already' publish "$work/again" "$work/first"
# A number is not taken again, nor one before it: the same system signed at an earlier time.
later=$now
now=$((now - 2))
sign ours 20270110T000000Z $a "$work/second" "$work/before" || fail 'a list was not signed'
refused 'a list no newer in number' publish "$work/before" "$work/second"
now=$later
sign ours $a $a "$work/second" "$work/a" || fail 'an older list was not signed'
refused 'an older system than the published' publish "$work/a" "$work/second"
sign ours $c $b "$work/second" "$work/c" || fail 'a newer list was not signed'
publish "$work/c" "$work/second" || fail 'a newer list was not published'
sign ours 20270122T000000Z $a "$work/first" "$work/d" || fail 'a list was not signed'
refused 'a list that allows older than the published one' publish "$work/d" "$work/first"

# The published list is read as signed too.
sed 's/"signed":"./"signed":"A/' "$work/public/garam/linux-system/list.json" >"$work/altered"
! cmp -s "$work/public/garam/linux-system/list.json" "$work/altered" || fail 'the published list was not altered'
cp "$work/altered" "$work/public/garam/linux-system/list.json"
sign ours 20270129T000000Z $c "$work/first" "$work/e" || fail 'a list was not signed'
refused 'a published list that is not signed' publish "$work/e" "$work/first"

printf 'bash 1 %064d\n' 1 >"$work/same"
made=$(sed -n 's/^  "number": \([0-9]*\),$/\1/p' "$work/b.list")
test "$(node "$here/list.mjs" due "$work/b.list" $((made + 30 * 86400)))" = false || fail 'a list of 30 days is due'
test "$(node "$here/list.mjs" due "$work/b.list" $((made + 32 * 86400)))" = true || fail 'a list of 32 days is not due'
test "$(node "$here/list.mjs" changed "$work/b.list" "$work/same" "$work/same")" = false ||
	fail 'the same packages read as changed'
test "$(node "$here/list.mjs" changed "$work/b.list" "$work/same" "$work/second/linux-arm64/lock")" = true ||
	fail 'another package of one architecture read as unchanged'
echo 'list.sh: ok'
