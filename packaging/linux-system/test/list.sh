#!/bin/sh
# Checks sign.sh and publish.sh with a key made here, stand-in builds, and a stand-in curl and S3 client
# that keep what is published in a folder, and then weekly.sh and what a list holds. Every refusal is read beside the accepted control.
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
echo "$url" >>"$STUB_PUBLIC/../asked"
url=${url%%\?*}
url=$(printf '%s' "$url" | sed 's/%2B/+/g')
file=$STUB_PUBLIC/${url#https://public.invalid/}
test -f "$file" || { printf 404; exit 0; }
test "$out" = /dev/null || cp "$file" "$out"
printf 200
STUB
cat >"$work/bin/aws" <<'STUB'
#!/bin/sh
test "$1" != configure || exit 0
# --endpoint-url <url> s3 cp <file> s3://<bucket>/<key> ...
# STUB_TAKES, where set, is how many files the storage takes before it fails.
test -z "${STUB_TAKES:-}" || test ! -e "$STUB_PUBLIC/../sent" || test "$(wc -l <"$STUB_PUBLIC/../sent")" -lt "$STUB_TAKES" || exit 1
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

# source_of <builds> <source> <version> <text>: its files as sources.sh leaves them.
source_of() {
	folder=$1/sources/$2/$(echo "$3" | sed 's/:/_/')
	mkdir -p "$folder"
	echo "$4" >"$folder/$2.tar.xz"
	printf 'Source: %s\nVersion: %s\nChecksums-Sha256:\n %s %s %s\n' "$2" "$3" \
		"$(sha256sum "$folder/$2.tar.xz" | cut -d ' ' -f 1)" "$(wc -c <"$folder/$2.tar.xz")" "$2.tar.xz" >"$folder/$2.dsc"
}
# builds <dir> <text> [<sources' version>]: two builds as build.sh leaves them, their contents saying
# <text>, and the sources of their packages: one, and one of another name built into it.
builds() {
	of=${3:-$2}
	source_of "$1" bash "$of" "bash $of"
	source_of "$1" glibc "2:$of+b" "glibc $of"
	for arch in amd64 arm64; do
		mkdir -p "$1/linux-$arch/macos" "$1/linux-$arch/windows" "$1/linux-$arch/source"
		for file in macos/cmdline macos/initrd.img macos/system.img macos/vmlinuz windows/system.tar.zst \
			source/licenses.tar.zst; do
			echo "$arch $file $2" >"$1/linux-$arch/$file"
		done
		printf 'bash %s %064d\n' "$2" 1 >"$1/linux-$arch/lock"
		printf '# the sources\nbash %s bash %s built-using: glibc (= 2:%s+b)\n' "$2" "$of" "$of" >"$1/linux-$arch/source/sources"
	done
}
builds "$work/first" 1
builds "$work/second" 2

# sign <key> <snapshot> <oldest> <builds> <out>, each a second after the one before.
now=1900000000
release=1.2.3
echo 1.0.0 >"$work/oldest-app"
sign() {
	echo "$3" >"$work/oldest"
	now=$((now + 1))
	LINUX_NOW=$now PACKAGES_SIGNING_KEY_FILE=$work/$1.secret.asc PACKAGES_PUBLIC_KEY_FILE=$work/ours.public.asc \
		LINUX_OLDEST_FILE=$work/oldest LINUX_OLDEST_APP_FILE=$work/oldest-app \
		"$here/sign.sh" "$2" "$release" "$4" "$5" >"$work/log" 2>&1
}
# publish <signed> <builds>, with the public key of `ours` or of $trusted.
trusted=ours
publish() {
	rm -f "$work/sent"
	PATH=$work/bin:$PATH STUB_PUBLIC=$work/public PACKAGES_PUBLIC_KEY_FILE=$work/$trusted.public.asc \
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
test "$(wc -l <"$work/sent")" = 19 || fail 'not fourteen files of the systems, four of the sources and the list'
cmp -s "$work/first/sources/glibc/2_1+b/glibc.tar.xz" "$work/public/garam/linux-system/sources/glibc/2_1+b/glibc.tar.xz" ||
	fail 'a source is not at the path the list names'
grep -q '/sources/glibc/2_1%2Bb/' "$work/asked" || fail 'a + was asked for as it is'
test "$(tail -n 1 "$work/sent")" = garam/linux-system/list.json || fail 'the list did not go last'
cmp -s "$work/first/linux-arm64/macos/system.img" "$work/public/garam/linux-system/$b-1.2.3/arm64/macos/system.img" ||
	fail 'a file is not at the path the list names'

refused 'a list already published' publish "$work/b" "$work/first"
# A newer list of the same snapshot and release with other bytes, whose files would be where the
# published ones are.
sign ours $b $a "$work/second" "$work/other" || fail 'a list was not signed'
refused 'other bytes at a published path' publish "$work/other" "$work/second"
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

# Every read is asked of the storage and not of the edge.
! grep -v '?t=[0-9]*$' "$work/asked" || fail 'a read could be answered by the edge'

# A run that the storage cut off is finished by the next, which sends what is lacking.
rm -r "$work/public"
mkdir "$work/public"
export STUB_TAKES=4
! publish "$work/b" "$work/first" || fail 'a publication the storage cut off passed'
unset STUB_TAKES
test ! -e "$work/public/garam/linux-system/list.json" || fail 'the list went before its files'
publish "$work/b" "$work/first" || fail 'a publication cut off was not finished'
test "$(wc -l <"$work/sent")" = 15 || fail 'not the fourteen lacking files and the list'

# A source is published once: the next system of the same packages sends none, and other bytes at its
# path stop the publication.
builds "$work/third" 3 1
sign ours $c $a "$work/third" "$work/next" || fail 'a list was not signed'
publish "$work/next" "$work/third" || fail 'a system of published sources was not published'
test "$(wc -l <"$work/sent")" = 15 || fail 'the published sources were sent again'
builds "$work/fourth" 4 1
source_of "$work/fourth" bash 1 'other bytes'
sign ours 20270122T000000Z $a "$work/fourth" "$work/fourth.signed" || fail 'a list was not signed'
refused 'other bytes at a published source' publish "$work/fourth.signed" "$work/fourth"
rm -r "$work/public"
mkdir "$work/public"
publish "$work/b" "$work/first" || fail 'the first list was not published again'

# A published list outlives the subkeys it was signed with. `rotated` has one that expired in 2020.
mkdir -m 700 "$work/rotated"
rotated() { gpg --homedir "$work/rotated" --batch --quiet --passphrase '' "$@" 2>/dev/null; }
past='--faked-system-time 20200101T000000!'
# shellcheck disable=SC2086
rotated $past --quick-generate-key 'test <test@example.invalid>' ed25519 cert never
primary=$(rotated --with-colons --list-keys | awk -F: '$1 == "fpr" { print $10; exit }')
subkeys() { rotated --with-colons --list-keys | awk -F: '$1 == "sub" { sub_ = 1 } $1 == "fpr" && sub_ { print $10; sub_ = 0 }'; }
# shellcheck disable=SC2086
rotated $past --quick-add-key "$primary" ed25519 sign 1d
old=$(subkeys)
rotated --quick-add-key "$primary" ed25519 sign 1d
new=$(subkeys | grep -v "$old")
public() {
	rotated --armor --export >"$work/rotated.public.asc"
}
public
rotated --armor --export-secret-subkeys >"$work/rotated.secret.asc"
node "$here/list.mjs" open "$work/b/list.json" "$work/list.b" "$work/signature"
# shellcheck disable=SC2086
rotated $past --local-user "$old!" --detach-sign --output "$work/old.sig" "$work/list.b"
rotated --local-user "$new!" --detach-sign --output "$work/new.sig" "$work/list.b"
# sealed <out> <list> <signature>...
sealed() {
	out=$1
	list=$2
	shift 2
	cat "$@" | gpg --homedir "$work/rotated" --batch --quiet --enarmor 2>/dev/null |
		sed 's/ARMORED FILE/SIGNATURE/' >"$work/armored"
	node "$here/list.mjs" seal "$list" "$work/armored" >"$out"
}
sealed "$work/old.json" "$work/list.b" "$work/old.sig"
sealed "$work/both.json" "$work/list.b" "$work/old.sig" "$work/new.sig"
sed 's/"release": "1.2.3"/"release": "9.9.9"/' "$work/list.b" >"$work/altered"
sealed "$work/old-altered.json" "$work/altered" "$work/old.sig"
# signed [--published] <file>
signed() {
	PACKAGES_PUBLIC_KEY_FILE=$work/rotated.public.asc "$here/signed.sh" "$@" "$work/read" >"$work/log" 2>&1
}
! signed "$work/old.json" || fail 'a new list of an expired subkey passed'
! signed "$work/both.json" || fail 'a new list with an expired signature beside a good one passed'
signed --published "$work/both.json" || fail 'a published list with one good signature was not read'
! signed --published "$work/old.json" || fail 'a published list of an expired subkey was read unasked'
PUBLISH_PAST_KEY=true signed --published "$work/old.json" || fail 'a published list of an expired subkey was not read when asked'
! PUBLISH_PAST_KEY=true signed --published "$work/old-altered.json" || fail 'an altered list of an expired subkey was read'
! PUBLISH_PAST_KEY=true signed "$work/old.json" || fail 'the way over a published list passed a new one'
# The publication over such a list.
trusted=rotated
cp "$work/old.json" "$work/public/garam/linux-system/list.json"
sign rotated $c $a "$work/second" "$work/over" || cp "$work/log" "$work/why"
test -f "$work/over/list.json" && fail 'a key the list does not trust signed'
PACKAGES_SIGNING_KEY_FILE=$work/rotated.secret.asc PACKAGES_PUBLIC_KEY_FILE=$work/rotated.public.asc \
	LINUX_NOW=$((now + 1)) LINUX_OLDEST_FILE=$work/oldest LINUX_OLDEST_APP_FILE=$work/oldest-app \
	"$here/sign.sh" $c "$release" "$work/second" "$work/over" >"$work/log" 2>&1 || fail 'the new subkey did not sign'
refused 'a list over one of an expired subkey, unasked' publish "$work/over" "$work/second"
PUBLISH_PAST_KEY=true publish "$work/over" "$work/second" || fail 'the way over a list of an expired subkey is shut'
# And a revoked one.
node "$here/list.mjs" open "$work/over/list.json" "$work/list.over" "$work/signature"
printf 'key %s\nrevkey\ny\n0\n\ny\nsave\n' "$(subkeys | grep -n "$new" | cut -d : -f 1)" |
	gpg --homedir "$work/rotated" --no-tty --quiet --passphrase '' --pinentry-mode loopback --command-fd 0 --edit-key "$primary" >/dev/null 2>&1
public
! signed --published "$work/over/list.json" || fail 'a published list of a revoked subkey was read unasked'
grep -q 'publish_past_key' "$work/log" || fail 'the way over a revoked subkey was not named'
PUBLISH_PAST_KEY=true signed --published "$work/over/list.json" || fail 'a published list of a revoked subkey was not read when asked'
trusted=ours

# What a list holds of itself, and against the one before. mk <release> [number] [snapshot] [oldest app]
mk() {
	node "$here/list.mjs" make "${3:-$a}" $a "$1" "${4:-1.0.0}" "${2:-1900000000}" "$work/first"
}
# after <published> <new>: the release of a list may follow that of the published one.
after() {
	mk "$1" 1900000000 >"$work/before.list"
	mk "$2" 1900000001 >"$work/next.list"
	node "$here/list.mjs" follows "$work/next.list" "$work/before.list" >"$work/log" 2>&1
}
for pair in '1.2.3 1.2.3' '1.2.3 1.10.0' '1.3.0-dev.9 1.3.0-dev.10' '1.3.0-dev.2 1.3.0-rc.1' '1.3.0-rc.1 1.3.0'; do
	# shellcheck disable=SC2086
	after $pair || fail "release $pair was refused"
done
for pair in '1.2.3 1.2.2' '1.10.0 1.9.0' '1.3.0-rc.2 1.3.0-dev.5' '1.3.0-rc.10 1.3.0-rc.9' '1.2.3 1.3.0-rc.1' '1.2.3 1.3.0-dev.1'; do
	# shellcheck disable=SC2086
	! after $pair || fail "release $pair was accepted"
done
mk 1.2.3 >"$work/good.list"
node "$here/list.mjs" follows "$work/good.list" || fail 'a list was not held'
sed 's/garam-linux-system/garam/' "$work/good.list" >"$work/altered"
! node "$here/list.mjs" follows "$work/altered" 2>/dev/null || fail 'a list of another product was accepted'
! mk 1.2.3 1900000000 20991231T000000Z >/dev/null 2>&1 || fail 'a snapshot of a date to come was accepted'
! mk 0.9.0 >/dev/null 2>&1 || fail 'a release older than the oldest app it allows was accepted'
# Every source of the builds is in the list, with the files its .dsc names.
grep -q '"path": "sources/glibc/2_1+b/glibc.dsc"' "$work/good.list" || fail 'the list does not name a source that was built in'
cp -r "$work/first/sources" "$work/sources.kept"
# broken <what>: a list is not made of the builds as they are now, and is again once they are restored.
broken() {
	! mk 1.2.3 >/dev/null 2>&1 || fail "$1 was accepted"
	rm -r "$work/first/sources"
	cp -r "$work/sources.kept" "$work/first/sources"
	mk 1.2.3 >/dev/null 2>&1 || fail 'the restored sources were refused'
}
rm -r "$work/first/sources/glibc"
broken 'a source that is not there'
echo more >>"$work/first/sources/bash/1/bash.tar.xz"
broken 'a file that is not the one of its .dsc'
rm "$work/first/sources/bash/1/bash.tar.xz"
broken 'a .dsc whose file is not there'
echo more >"$work/first/sources/bash/1/other"
broken 'a file that no .dsc names'
sed -i 's/^Version: 1$/Version: 2/' "$work/first/sources/bash/1/bash.dsc"
broken 'a .dsc of another version'

# The weekly run. weekly <ref>
weekly() {
	: >"$work/summary"
	PATH=$work/bin:$PATH STUB_PUBLIC=$work/public PACKAGES_PUBLIC_KEY_FILE=$work/$trusted.public.asc \
		RELEASES_PUBLIC=https://public.invalid SNAPSHOT=$c REF=$1 GITHUB_STEP_SUMMARY=$work/summary \
		"$here/weekly.sh" "$work/second" >"$work/log" 2>&1
}
trusted=rotated
rm -f "$work/asked"
weekly refs/tags/v1.2.3 || fail 'the weekly run failed over a list of a revoked subkey'
grep -q 'nothing to sign' "$work/summary" || fail 'the same packages were not said to be the same'
grep -q '?t=[0-9]*$' "$work/asked" || fail 'the weekly run reads through the edge'
rm "$work/public/garam/linux-system/list.json"
weekly refs/tags/v1.2.3 || fail 'the weekly run failed with nothing published'
grep -q -- "--ref v1.2.3 -f publish_snapshot=$c" "$work/summary" || fail 'the command to publish was not said'
weekly 0123456789012345678901234567890123456789 || fail 'the weekly run failed with no release'
grep -q 'no release holds this system' "$work/summary" || fail 'a commit was offered to publish from'
! grep -q -- '--ref' "$work/summary" || fail 'a commit was offered to publish from'
trusted=ours

printf 'bash 1 %064d\n' 1 >"$work/same"
made=$(sed -n 's/^  "number": \([0-9]*\),$/\1/p' "$work/b.list")
test "$(node "$here/list.mjs" due "$work/b.list" $((made + 30 * 86400)))" = false || fail 'a list of 30 days is due'
test "$(node "$here/list.mjs" due "$work/b.list" $((made + 32 * 86400)))" = true || fail 'a list of 32 days is not due'
test "$(node "$here/list.mjs" changed "$work/b.list" "$work/same" "$work/same")" = false ||
	fail 'the same packages read as changed'
test "$(node "$here/list.mjs" changed "$work/b.list" "$work/same" "$work/second/linux-arm64/lock")" = true ||
	fail 'another package of one architecture read as unchanged'
echo 'list.sh: ok'
