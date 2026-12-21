#!/bin/sh
# Makes and signs the browser target's pin (ADR-0368, garam ADR 0366 §2).
# Usage: browser-pin.sh <source.json> <out-dir>
#
# The source is bot/browser/chrome-for-testing.json: the version of the
# Chrome for Testing chrome-headless-shell and the sha256 of its linux64
# zip, which only a pull request moves. The script writes
# <out-dir>/browser-pin.json, holding the two and a notAfter 21 days from
# now, and <out-dir>/browser-pin.json.sig, a detached OpenPGP signature
# of it by the garam packages key, the key the packages are signed with
# (ADR-0322). The key is the file PACKAGES_SIGNING_KEY_FILE names; it is
# imported into a keyring of its own in a private temporary directory and
# never printed. The signature is then checked against a second keyring
# holding the committed public key alone, the way the daemon checks it
# (PACKAGES_PUBLIC_KEY_FILE, packaging/packages-key.asc where unset): a
# secret that is not the committed key's fails here, so no release
# publishes a pin the packages' own key file would refuse.
set -eu
LC_ALL=C
export LC_ALL

test $# -eq 2 ||
	{
		echo 'browser-pin: takes <source.json> <out-dir>' >&2; exit 2
	}
source=$1
out=$2
: "${PACKAGES_SIGNING_KEY_FILE:?browser-pin: PACKAGES_SIGNING_KEY_FILE is unset: nothing signed}"
test -r "$PACKAGES_SIGNING_KEY_FILE" ||
	{
		echo 'browser-pin: the signing key file is not readable: nothing signed' >&2; exit 1
	}

public=${PACKAGES_PUBLIC_KEY_FILE:-packaging/packages-key.asc}
test -r "$public" ||
	{
		echo "browser-pin: the public key file $public is not readable: nothing signed" >&2; exit 1
	}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
chmod 700 "$work"

# The pin holds the three members the daemon reads and no other, so the
# version and the digest are checked here against the shapes it accepts.
node -e '
const fs = require("fs");
const [source, dest] = process.argv.slice(1);
const notAfter = new Date(Date.now() + 21 * 24 * 3600 * 1000).toISOString().replace(/\.\d+Z$/, "Z");
const given = JSON.parse(fs.readFileSync(source, "utf8"));
const members = Object.keys(given).sort().join(",");
if (members !== "sha256,version") throw new Error("the source holds " + members + ", not sha256 and version");
if (!/^[0-9]{1,5}(\.[0-9]{1,6}){3}$/.test(given.version)) throw new Error("the source version is not four numbers");
if (!/^[0-9a-f]{64}$/.test(given.sha256)) throw new Error("the source sha256 is not 64 lowercase hex digits");
fs.writeFileSync(dest, JSON.stringify({ version: given.version, sha256: given.sha256, notAfter: notAfter }) + "\n");
' "$source" "$work/browser-pin.json" ||
	{
		echo "browser-pin: $source is not a usable source: nothing signed" >&2; exit 1
	}

export GNUPGHOME=$work/sign
mkdir "$GNUPGHOME"
chmod 700 "$GNUPGHOME"
gpg --batch --quiet --import "$PACKAGES_SIGNING_KEY_FILE"
gpg --batch --quiet --yes --detach-sign --output "$work/browser-pin.json.sig" "$work/browser-pin.json"

verify=$work/verify
mkdir "$verify"
chmod 700 "$verify"
GNUPGHOME=$verify gpg --batch --quiet --import "$public"
GNUPGHOME=$verify gpg --batch --quiet --verify "$work/browser-pin.json.sig" "$work/browser-pin.json"

mkdir -p "$out"
cp "$work/browser-pin.json" "$work/browser-pin.json.sig" "$out/"
echo "browser-pin: signed $(tr -d '\n' <"$work/browser-pin.json")"
