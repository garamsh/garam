#!/bin/sh
# Checks tooling/browser-pin.sh (ADR-0368) with a throwaway key made
# here: that the pin it writes holds the source's version and digest and a
# notAfter 21 days out, that the signature is the key's and covers that
# file alone, and that a source or key that is not usable, or a secret
# that is not the committed public key's, signs nothing.
# Each refusal is read beside the accepted control one edit away.
set -eu

root=$(pwd)
script=$root/tooling/browser-pin.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
chmod 700 "$work"

sum=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
printf '{"version":"1.2.3.4","sha256":"%s"}' "$sum" >"$work/source.json"

mkdir "$work/gpg"
chmod 700 "$work/gpg"
GNUPGHOME=$work/gpg gpg --batch --quiet --passphrase '' --quick-generate-key 'test <test@example.invalid>' ed25519 sign 1d
GNUPGHOME=$work/gpg gpg --batch --quiet --armor --export-secret-keys >"$work/key.asc"
GNUPGHOME=$work/gpg gpg --batch --quiet --armor --export >"$work/public.asc"
# Another key's public half, which the pin's signature must not satisfy.
mkdir "$work/gpg2"
chmod 700 "$work/gpg2"
GNUPGHOME=$work/gpg2 gpg --batch --quiet --passphrase '' --quick-generate-key 'other <other@example.invalid>' ed25519 sign 1d
GNUPGHOME=$work/gpg2 gpg --batch --quiet --armor --export >"$work/other-public.asc"

failed=0
fail() {
	echo "browser-pin-test: $1" >&2
	failed=$((failed + 1))
}
cases=0

# run <source>: leaves the status in $status and the files in $work/out.
run() {
	cases=$((cases + 1))
	rm -rf "$work/out"
	if PACKAGES_SIGNING_KEY_FILE=$work/key.asc PACKAGES_PUBLIC_KEY_FILE=${public:-$work/public.asc} "$script" "$1" "$work/out" >"$work/log" 2>&1; then
		status=0
	else
		status=$?
	fi
}

run "$work/source.json"
test "$status" -eq 0 || fail "the accepted source was refused"
node -e '
const pin = JSON.parse(require("fs").readFileSync(process.argv[1], "utf8"));
const days = (Date.parse(pin.notAfter) - Date.now()) / 86400000;
if (Object.keys(pin).sort().join() !== "notAfter,sha256,version") throw new Error("members");
if (pin.version !== "1.2.3.4" || pin.sha256 !== process.argv[2]) throw new Error("content");
if (days < 20.9 || days > 21.1) throw new Error("notAfter is " + days + " days out");
' "$work/out/browser-pin.json" "$sum" || fail "the pin is not the source's and 21 days out"

# The signature is the key's, over that file, and over nothing else.
mkdir "$work/check"
chmod 700 "$work/check"
GNUPGHOME=$work/gpg gpg --batch --quiet --export >"$work/public.gpg"
GNUPGHOME=$work/check gpg --batch --quiet --import "$work/public.gpg"
GNUPGHOME=$work/check gpg --batch --quiet --verify "$work/out/browser-pin.json.sig" "$work/out/browser-pin.json" 2>/dev/null ||
	fail "the signature does not verify"
printf ' ' >>"$work/out/browser-pin.json"
if GNUPGHOME=$work/check gpg --batch --quiet --verify "$work/out/browser-pin.json.sig" "$work/out/browser-pin.json" 2>/dev/null; then
	fail "the signature covers a changed pin"
fi
grep -q 'BEGIN PGP PRIVATE' "$work/log" && fail "the log shows a private key"

# Refusals, each writing nothing.
refused() {
	test "$status" -ne 0 || fail "$1: accepted"
	test ! -e "$work/out/browser-pin.json" || fail "$1: a pin was written"
	test ! -e "$work/out/browser-pin.json.sig" || fail "$1: a signature was written"
}
printf '{"version":"1.2.3.4","sha256":"%s","url":"https://evil.example"}' "$sum" >"$work/s"
run "$work/s"; refused "a source with a member the pin does not hold"
printf '{"version":"../1.2.3","sha256":"%s"}' "$sum" >"$work/s"
run "$work/s"; refused "a version with a path"
printf '{"version":"1.2.3.4","sha256":"ABCD"}' >"$work/s"
run "$work/s"; refused "a short sha256"
printf '{"version":"1.2.3.4","sha256":"%s"}' "$(printf '%s' "$sum" | tr a-f A-F)" >"$work/s"
run "$work/s"; refused "an upper-case sha256"
printf 'not json' >"$work/s"
run "$work/s"; refused "a source that is not JSON"
run "$work/missing.json"; refused "a source that is not there"

public=$work/other-public.asc
run "$work/source.json"; refused "a secret that is not the committed public key's"
public=$work/nokey.asc
run "$work/source.json"; refused "a public key file that is not there"
unset public

cases=$((cases + 1))
rm -rf "$work/out"
if env -u PACKAGES_SIGNING_KEY_FILE "$script" "$work/source.json" "$work/out" >/dev/null 2>&1; then
	fail "an unset key was accepted"
fi
test ! -e "$work/out/browser-pin.json" || fail "an unset key: a pin was written"
cases=$((cases + 1))
rm -rf "$work/out"
if PACKAGES_SIGNING_KEY_FILE=$work/nokey.asc "$script" "$work/source.json" "$work/out" >/dev/null 2>&1; then
	fail "an unreadable key was accepted"
fi

test "$failed" -eq 0 || exit 1
echo "browser-pin-test: $cases runs ok"
