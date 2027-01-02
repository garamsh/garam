#!/bin/sh
# Checks tooling/release-publish.sh (ADR-0231) against a stand-in curl
# and a stand-in S3 client on the PATH: what it sends and in what order,
# and that it sends nothing when a file is already published,
# unanswerable, or when the public index is not an index. Every refusal
# is read beside the accepted control one edit away.
set -eu

root=$(pwd)
script=$root/tooling/release-publish.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

mkdir "$work/bin" "$work/packages"
printf 'deb' >"$work/packages/garam_0.1.0_amd64.deb"
printf 'arch' >"$work/packages/garam-0.1.0-x86_64.pkg.tar.zst"

# The stand-in curl answers from $work/answers: "<url> <status>", the
# body of an index from $work/index-body. Anything unlisted is a 500. A URL
# listed again answers its lines in turn and then keeps the last. The
# status `cut` is a 200 whose transfer does not complete. The stand-in
# sleep writes what it was asked to wait to sleep.log.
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
line=$(grep -n -F "$url " "$STUB_DIR/answers" | head -n 1)
status=${line##* }
status=${status:-500}
if [ "$(grep -c -F "$url " "$STUB_DIR/answers")" -gt 1 ]; then
	sed -i "${line%%:*}d" "$STUB_DIR/answers"
fi
echo "$url" >>"$STUB_DIR/curl.log"
if [ "$status" = cut ]; then
	printf 200
	exit 18
fi
if [ -n "$out" ] && [ "$out" != /dev/null ]; then cp "$STUB_DIR/index-body" "$out"; fi
printf '%s' "$status"
STUB
cat >"$work/bin/sleep" <<'STUB'
#!/bin/sh
echo "$1" >>"$STUB_DIR/sleep.log"
STUB
cat >"$work/bin/aws" <<'STUB'
#!/bin/sh
echo "$*" >>"$STUB_DIR/aws.log"
echo "${AWS_MAX_ATTEMPTS:-}" >>"$STUB_DIR/attempts.log"
STUB
chmod +x "$work/bin/curl" "$work/bin/aws" "$work/bin/sleep"

# What an app updates itself from, which every release carries, signed by
# a key made here.
mkdir -m 700 "$work/gpg"
mkdir "$work/programs"
for name in acp-adapter claude-adapter garam-bot garam-desktop sluice; do
	echo "$name" >"$work/programs/$name"
done
printf '{"runnerProtocols":{"oldest":1,"newest":1},"data":{"app":{"writes":1,"oldestReader":1},"daemon":{"writes":1,"oldestReader":1}},"release":{"follows":"0.0.0-0","systemPart":1,"urgent":null}}' >"$work/facts"
gpg --homedir "$work/gpg" --batch --quiet --passphrase '' --quick-generate-key 'test <test@example.invalid>' ed25519 cert never 2>/dev/null
gpg --homedir "$work/gpg" --batch --quiet --passphrase '' --quick-add-key \
	"$(gpg --homedir "$work/gpg" --batch --quiet --with-colons --list-keys 2>/dev/null | awk -F: '$1 == "fpr" { print $10; exit }')" ed25519 sign 1d
gpg --homedir "$work/gpg" --batch --quiet --armor --export >"$work/public.asc"
gpg --homedir "$work/gpg" --batch --quiet --armor --export-secret-subkeys >"$work/secret.asc"
PACKAGES_PUBLIC_KEY_FILE=$work/public.asc
export PACKAGES_PUBLIC_KEY_FILE
# update <dist> <version>: the packages beside an unsigned update.
update() {
	cp -r "$work/packages" "$1"
	"$root/tooling/update-bundle.sh" make "$2" 2026-12-26T00:00:00Z "$work/facts" "$work/programs" "$1" >/dev/null
}
sign() {
	PACKAGES_SIGNING_KEY_FILE=$work/secret.asc "$root/tooling/update-bundle.sh" sign "$1" >/dev/null 2>&1
}
update "$work/dist" 0.1.0
sign "$work/dist"

cases=0
failed=0
fail() {
	echo "release-publish-test: $1" >&2
	failed=$((failed + 1))
}

# run <dist> <answers> [<pin-dir>]: runs the script, leaving its status in
# $status and what it sent in aws.log.
run() {
	cases=$((cases + 1))
	: >"$work/aws.log"
	: >"$work/curl.log"
	: >"$work/sleep.log"
	printf '%s' "$2" >"$work/answers"
	if env PATH="$work/bin:$PATH" STUB_DIR="$work" \
		RELEASES_ENDPOINT=https://s3.test RELEASES_BUCKET=releases RELEASES_PUBLIC=https://dl.test \
		AWS_ACCESS_KEY_ID=k AWS_SECRET_ACCESS_KEY=s \
		"$script" 0.1.0 false "$1" ${3:+"$3"} >"$work/out" 2>&1; then
		status=0
	else
		status=$?
	fi
}

parts='https://dl.test/garam/0.1.0/garam-0.1.0-linux-amd64.tar.gz 404
https://dl.test/garam/0.1.0/update.json 404
https://dl.test/garam/0.1.0/update.json.sig 404
https://dl.test/garam/0.1.0/packages.json 404
https://dl.test/garam/0.1.0/packages.json.sig 404
'
free='https://dl.test/garam/0.1.0/garam_0.1.0_amd64.deb 404
https://dl.test/garam/0.1.0/garam-0.1.0-x86_64.pkg.tar.zst 404
'"$parts"
printf '{"releases":[]}' >"$work/index-body"

# Control: files free, no index yet. The two packages, the list of them
# and its signature and the three files of the update, then the index last.
run "$work/dist" "${free}https://dl.test/garam/index.json 404
"
test "$status" -eq 0 || fail "the accepted release was refused"
test "$(grep -c 's3 cp' "$work/aws.log")" -eq 8 || fail "expected eight uploads"
grep -qx 'configure set default.s3.max_concurrent_requests 4' "$work/aws.log" || fail "the concurrency was not set"
grep -qx 10 "$work/attempts.log" || fail "the uploads were not tried ten times"
tail -n 1 "$work/aws.log" | grep -q 's3://releases/garam/index.json' || fail "the index was not last"
grep -q -- '--endpoint-url https://s3.test' "$work/aws.log" || fail "the endpoint was not used"

for f in garam_0.1.0_amd64.deb garam-0.1.0-x86_64.pkg.tar.zst garam-0.1.0-linux-amd64.tar.gz update.json update.json.sig packages.json packages.json.sig; do
	grep "garam/0.1.0/$f " "$work/aws.log" | grep -q -- "--cache-control public, max-age=31536000, immutable" ||
		fail "$f was not marked immutable"
done
tail -n 1 "$work/aws.log" | grep -q -- "--cache-control public, max-age=60" || fail "the index was not marked max-age=60"

# A pin directory: the pin is written first, over what is there and with a
# minute's lifetime, the signature before the pin, then the release as before.
mkdir "$work/pin"
printf '{}' >"$work/pin/browser-pin.json"
printf 'sig' >"$work/pin/browser-pin.json.sig"
run "$work/dist" "${free}https://dl.test/garam/index.json 404
" "$work/pin"
test "$status" -eq 0 || fail "a release with a pin was refused"
test "$(grep -c 's3 cp' "$work/aws.log")" -eq 10 || fail "expected ten uploads with a pin"
sed -n 2p "$work/aws.log" | grep -qx 'configure set default.s3.max_concurrent_requests 4' || fail "the pin went up before the settings"
grep 's3 cp' "$work/aws.log" >"$work/uploads.log"
test "$(sed -n 1p "$work/uploads.log" | grep -c 's3://releases/garam/browser/browser-pin.json.sig')" -eq 1 || fail "the signature was not first"
test "$(sed -n 2p "$work/uploads.log" | grep -c 's3://releases/garam/browser/browser-pin.json ')" -eq 1 || fail "the pin was not second"
sed -n 1,2p "$work/uploads.log" | grep -vc -- "--cache-control public, max-age=60" | grep -qx 0 || fail "the pin was not marked max-age=60"
tail -n 1 "$work/aws.log" | grep -q 's3://releases/garam/index.json' || fail "the index was not last with a pin"
grep 's3 cp' "$work/aws.log" | grep -v -e 'garam/0.1.0/' -e 'garam/index.json' -e 'garam/browser/browser-pin.json' && fail "something else was written"

# A 200 index that is an index is read; the new release is added.
run "$work/dist" "${free}https://dl.test/garam/index.json 200
"
test "$status" -eq 0 || fail "a valid public index was refused"

# A read that a server error, a 429 or a cut transfer answered is asked
# again, and the next answer counts.
first=https://dl.test/garam/0.1.0/garam_0.1.0_amd64.deb
for once in 525 429 cut; do
	run "$work/dist" "$first $once
${free}https://dl.test/garam/index.json $once
https://dl.test/garam/index.json 404
"
	test "$status" -eq 0 || fail "one $once before an answer refused the release"
	test "$(tr '\n' ' ' <"$work/sleep.log")" = '1 1 ' || fail "one $once per read did not wait once for each"
done

# Refusals, each sending nothing.
refused() {
	test "$status" -ne 0 || fail "$1: accepted"
	test ! -s "$work/aws.log" || fail "$1: something was sent"
}
# Every file answers it, since which is asked first follows the locale.
run "$work/dist" "$(printf '%s' "$free" | sed 's/404$/525/')
"
refused "a server error that lasts"
test "$(grep -c . "$work/curl.log")" -eq 5 || fail "a lasting 525 was not asked five times"
test "$(tr '\n' ' ' <"$work/sleep.log")" = '1 2 4 8 ' || fail "the waits between tries did not grow"
grep -q 'answered 525: nothing published' "$work/out" || fail "a lasting 525 was not named"
run "$work/dist" "https://dl.test/garam/0.1.0/garam_0.1.0_amd64.deb 200
https://dl.test/garam/0.1.0/garam-0.1.0-x86_64.pkg.tar.zst 404
${parts}https://dl.test/garam/index.json 404
"
refused "a file already published"
run "$work/dist" "https://dl.test/garam/0.1.0/garam_0.1.0_amd64.deb 403
https://dl.test/garam/0.1.0/garam-0.1.0-x86_64.pkg.tar.zst 404
${parts}https://dl.test/garam/index.json 404
"
refused "an unanswerable name"
test "$(grep -cxF "$first" "$work/curl.log")" -eq 1 || fail "a 403 was asked again"
run "$work/dist" "${free}https://dl.test/garam/index.json 503
"
refused "an unreadable index"
printf '' >"$work/index-body"
run "$work/dist" "${free}https://dl.test/garam/index.json 200
"
refused "a 200 index with an empty body"
printf '<html>' >"$work/index-body"
run "$work/dist" "${free}https://dl.test/garam/index.json 200
"
refused "a 200 index that is not JSON"

# The pin does not lift the rule for anything else: a published file still
# stops everything, the pin too, and a pin directory that is not the pin
# and its signature sends nothing.
run "$work/dist" "https://dl.test/garam/0.1.0/garam_0.1.0_amd64.deb 200
https://dl.test/garam/0.1.0/garam-0.1.0-x86_64.pkg.tar.zst 404
${parts}https://dl.test/garam/index.json 404
" "$work/pin"
refused "a file already published beside a pin"
mkdir "$work/pin-extra" "$work/pin-short"
printf '{}' >"$work/pin-extra/browser-pin.json"
printf 'sig' >"$work/pin-extra/browser-pin.json.sig"
printf 'x' >"$work/pin-extra/other.json"
run "$work/dist" "${free}https://dl.test/garam/index.json 404
" "$work/pin-extra"
refused "a pin directory with another file"
printf '{}' >"$work/pin-short/browser-pin.json"
run "$work/dist" "${free}https://dl.test/garam/index.json 404
" "$work/pin-short"
refused "a pin directory with no signature"

printf '{"releases":[]}' >"$work/index-body"
every="${free}https://dl.test/garam/0.1.0/garam-0.1.1-linux-amd64.tar.gz 404
https://dl.test/garam/index.json 404
"
update "$work/dist-unsigned" 0.1.0
run "$work/dist-unsigned" "$every"
refused "an update nobody signed"
cp -r "$work/dist" "$work/dist-short"
rm "$work/dist-short/update.json"
run "$work/dist-short" "$every"
refused "an update without its update.json"
run "$work/packages" "$every"
refused "a release without an update"
cp -r "$work/dist" "$work/dist-unlisted"
rm "$work/dist-unlisted/packages.json"
run "$work/dist-unlisted" "$every"
refused "packages that no packages.json lists"
update "$work/dist-other" 0.1.1
sign "$work/dist-other"
run "$work/dist-other" "$every"
refused "the update of another version"

# programs <dist>: an image of the programs of garam's Linux and its list.
programs() {
	image=garam-0.1.0-linux-arm64-programs.img
	echo programs >"$1/$image"
	printf '{"product":"garam-linux-programs","image":{"name":"%s","size":%s,"sha256":"%s"}}\n' \
		"$image" "$(wc -c <"$1/$image" | tr -d ' ')" "$(sha256sum "$1/$image" | cut -d ' ' -f 1)" >"$1/linux-programs.json"
}
with="https://dl.test/garam/0.1.0/garam-0.1.0-linux-arm64-programs.img 404
https://dl.test/garam/0.1.0/linux-programs.json 404
https://dl.test/garam/0.1.0/linux-programs.json.sig 404
$every"
update "$work/dist-programs" 0.1.0
programs "$work/dist-programs"
sign "$work/dist-programs"
run "$work/dist-programs" "$with"
test "$status" -eq 0 || fail "a release with the programs of garam's Linux was refused"
test "$(grep -c 's3 cp' "$work/aws.log")" -eq 11 || fail "expected eleven uploads with the programs"
cp -r "$work/dist-programs" "$work/dist-unnamed"
rm "$work/dist-unnamed/linux-programs.json" "$work/dist-unnamed/linux-programs.json.sig"
run "$work/dist-unnamed" "$with"
refused "an image of the programs that nothing lists"
cp -r "$work/dist-programs" "$work/dist-unmade"
rm "$work"/dist-unmade/*-programs.img
run "$work/dist-unmade" "$with"
refused "a list of programs without its image"
cp -r "$work/dist-programs" "$work/dist-changed"
echo Programs >"$work/dist-changed/garam-0.1.0-linux-arm64-programs.img"
run "$work/dist-changed" "$with"
refused "an image of the programs that is not the listed one"
cp -r "$work/dist-programs" "$work/dist-unsaid"
rm "$work/dist-unsaid/linux-programs.json.sig"
run "$work/dist-unsaid" "$with"
refused "a list of programs nobody signed"

cp -r "$work/dist-programs" "$work/dist-other-name"
echo programs >"$work/dist-other-name/garam-0.1.0-programs.img"
run "$work/dist-other-name" "https://dl.test/garam/0.1.0/garam-0.1.0-programs.img 404
$with"
refused "an image of the programs that no list is for"

# The x86-64 image has a list of its own, held to it in the same way. Every
# name of it is free, so that the check alone refuses.
with_x86="https://dl.test/garam/0.1.0/garam-0.1.0-linux-amd64-programs.img 404
https://dl.test/garam/0.1.0/linux-programs-amd64.json 404
https://dl.test/garam/0.1.0/linux-programs-amd64.json.sig 404
$with"
cp -r "$work/dist-programs" "$work/dist-x86"
echo programs >"$work/dist-x86/garam-0.1.0-linux-amd64-programs.img"
run "$work/dist-x86" "$with_x86"
refused "an x86-64 image of the programs that nothing lists"
printf '{"product":"garam-linux-programs","image":{"name":"garam-0.1.0-linux-amd64-programs.img","size":9,"sha256":"%s"}}\n' \
	"$(sha256sum "$work/dist-x86/garam-0.1.0-linux-amd64-programs.img" | cut -d ' ' -f 1)" >"$work/dist-x86/linux-programs-amd64.json"
sign "$work/dist-x86"
test -s "$work/dist-x86/linux-programs-amd64.json.sig" || fail "the x86-64 list was not signed"
run "$work/dist-x86" "$with_x86"
test "$status" -eq 0 || fail "a release with the x86-64 programs was refused"
test "$(grep -c 's3 cp' "$work/aws.log")" -eq 14 || fail "expected fourteen uploads with both images"
echo Programs >"$work/dist-x86/garam-0.1.0-linux-amd64-programs.img"
run "$work/dist-x86" "$with_x86"
refused "an x86-64 image of the programs that is not the listed one"

if env -u AWS_SECRET_ACCESS_KEY PATH="$work/bin:$PATH" STUB_DIR="$work" \
	RELEASES_ENDPOINT=x RELEASES_BUCKET=x RELEASES_PUBLIC=x AWS_ACCESS_KEY_ID=k \
	"$script" 0.1.0 false "$work/dist" >/dev/null 2>&1; then
	fail "an unset key was accepted"
fi

test "$failed" -eq 0 || exit 1
echo "release-publish-test: $cases runs ok"
