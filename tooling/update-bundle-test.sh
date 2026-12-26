#!/bin/sh
# Checks tooling/update-bundle.sh (ADR-0395) with throwaway keys made
# here: that the same programs make the same bytes, that what is signed
# checks and nothing changed after it does, that a key file with two
# signing subkeys leaves a signature by each, and that an archive an app
# would refuse is signed by nobody. Each refusal is read beside the
# accepted control one edit away.
set -eu

root=$(pwd)
script=$root/tooling/update-bundle.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
chmod 700 "$work"

failed=0
cases=0
fail() {
	echo "update-bundle-test: $1" >&2
	failed=$((failed + 1))
}
date=2026-12-26T01:02:03Z

programs() {
	rm -rf "$1"
	mkdir "$1"
	for name in acp-adapter claude-adapter garam-bot garam-desktop sluice; do
		printf 'the program %s\n' "$name" >"$1/$name"
	done
	chmod "$2" "$1"/*
}
# facts <follows> <urgent>
facts() {
	printf '{"runnerProtocols":{"oldest":1,"newest":2},"data":{"app":{"writes":66,"oldestReader":65},"daemon":{"writes":1,"oldestReader":1}},"release":{"follows":"%s","systemPart":3,"urgent":%s}}' "$1" "$2"
}
programs "$work/programs" 755
facts 0.1.0-rc.1 null >"$work/facts"

# run <verb> [<argument>...]: leaves the status in $status.
run() {
	cases=$((cases + 1))
	if PACKAGES_SIGNING_KEY_FILE=${key-$work/one.asc} PACKAGES_PUBLIC_KEY_FILE=${public-$work/public.asc} "$script" "$@" >"$work/log" 2>&1; then
		status=0
	else
		status=$?
	fi
}
accepted() { test "$status" -eq 0 || fail "$1: refused: $(tail -n 1 "$work/log")"; }
# refused <case> <what the log says>
refused() {
	test "$status" -ne 0 || fail "$1: accepted"
	grep -q -- "$2" "$work/log" || fail "$1: refused for another reason: $(tail -n 2 "$work/log")"
}

# --- make ---
run make 0.1.7 "$date" "$work/facts" "$work/programs" "$work/out"
accepted 'the programs'
archive=$work/out/garam-0.1.7-linux-amd64.tar.gz
sleep 1
programs "$work/again" 700
run make 0.1.7 "$date" "$work/facts" "$work/again" "$work/out2"
accepted 'the programs again'
cmp "$archive" "$work/out2/garam-0.1.7-linux-amd64.tar.gz" || fail 'the same programs made another archive'
cmp "$work/out/update.json" "$work/out2/update.json" || fail 'the same programs made another update.json'

node -e '
const { deepStrictEqual } = require("assert");
const { createHash } = require("crypto");
const { readFileSync, statSync } = require("fs");
const [manifest, archive] = process.argv.slice(1);
const hash = (b) => createHash("sha256").update(b).digest("hex");
const { archive: a, files, ...said } = JSON.parse(readFileSync(manifest, "utf8"));
deepStrictEqual(said, {
  product: "garam", system: "linux", architecture: "amd64", version: "0.1.7", date: "2026-12-26T01:02:03Z",
  follows: "0.1.0-rc.1", systemPart: 3, runnerProtocols: { oldest: 1, newest: 2 },
  data: { app: { oldestReader: 65, writes: 66 }, daemon: { oldestReader: 1, writes: 1 } },
});
deepStrictEqual(a, { name: "garam-0.1.7-linux-amd64.tar.gz", size: statSync(archive).size, sha256: hash(readFileSync(archive)) });
deepStrictEqual(files, ["acp-adapter", "claude-adapter", "garam-bot", "garam-desktop", "sluice"].map((path) => {
  const body = `the program ${path}\n`;
  return { path, size: body.length, mode: "0500", sha256: hash(body) };
}));
' "$work/out/update.json" "$archive" || fail 'update.json does not say what was made'

facts 0.1.0 '{"version":"0.1.7","why":"closes a hole"}' >"$work/urgent"
run make 0.1.7 "$date" "$work/urgent" "$work/programs" "$work/u"
accepted 'an urgent release'
grep -q '"urgent": "closes a hole"' "$work/u/update.json" || fail 'an urgent release does not say why'
run make 0.1.8 "$date" "$work/urgent" "$work/programs" "$work/u"
accepted 'the release after an urgent one'
grep -q urgent "$work/u/update.json" && fail 'a release says why another was urgent'

# unmade <case> <what the log says> <version> <date> <facts> <programs>
unmade() {
	rm -rf "$work/no"
	run make "$3" "$4" "$5" "$6" "$work/no"
	refused "$1" "$2"
	test ! -e "$work/no" || fail "$1: something was made"
}
unmade 'a version with a path' 'not a version' ../0.1.7 "$date" "$work/facts" "$work/programs"
unmade 'a date with an offset' 'not a UTC time' 0.1.7 2026-12-26T01:02:03+09:00 "$work/facts" "$work/programs"
facts latest null >"$work/f"
unmade 'a version to follow that is none' 'not a version' 0.1.7 "$date" "$work/f" "$work/programs"
facts 9.0.0 null >"$work/f"
unmade 'a version to follow above its own' 'not below 0.1.7' 0.1.7 "$date" "$work/f" "$work/programs"
facts 0.1.7 null >"$work/f"
unmade 'a version to follow that is its own' 'not below 0.1.7' 0.1.7 "$date" "$work/f" "$work/programs"
unmade 'a version to follow above a candidate' 'not below 0.1.7-rc.10' 0.1.7-rc.10 "$date" "$work/f" "$work/programs"
facts 0.1.7-rc.9 null >"$work/f"
run make 0.1.7-rc.10 "$date" "$work/f" "$work/programs" "$work/rc"
accepted 'a candidate after the ninth'
facts 0.1.0 '{"version":"0.1.7","why":"two\nlines"}' >"$work/f"
unmade 'a reason of two lines' 'no line of 1 to 200' 0.1.7 "$date" "$work/f" "$work/programs"
sed 's/"systemPart":3/"systemPart":3,"more":1/' "$work/facts" >"$work/f"
unmade 'a fact nobody reads' 'release.json holds' 0.1.7 "$date" "$work/f" "$work/programs"
sed 's/"oldestReader":65/"oldestReader":67/' "$work/facts" >"$work/f"
unmade 'a form read by none that wrote it' 'is above' 0.1.7 "$date" "$work/f" "$work/programs"
programs "$work/p" 755
rm "$work/p/sluice"
unmade 'a program missing' 'the programs are' 0.1.7 "$date" "$work/facts" "$work/p"
ln -s /bin/sh "$work/p/sluice"
unmade 'a link for a program' 'no regular file' 0.1.7 "$date" "$work/facts" "$work/p"
programs "$work/p" 755
echo >"$work/p/more"
unmade 'a program more' 'the programs are' 0.1.7 "$date" "$work/facts" "$work/p"

# --- keys: a primary with two signing subkeys, as a rotation has it ---
GNUPGHOME=$work/gpg
export GNUPGHOME
mkdir "$GNUPGHOME"
chmod 700 "$GNUPGHOME"
quietly() { gpg --batch --quiet --no-auto-check-trustdb "$@"; }
quietly --passphrase '' --quick-generate-key 'test <test@example.invalid>' ed25519 cert never
primary=$(quietly --with-colons --list-keys | awk -F: '$1 == "fpr" { print $10; exit }')
quietly --passphrase '' --quick-add-key "$primary" ed25519 sign 1d
quietly --armor --export >"$work/public.asc"
quietly --armor --export-secret-subkeys >"$work/one.asc"
quietly --passphrase '' --quick-add-key "$primary" ed25519 sign 2d
quietly --armor --export >"$work/public-both.asc"
quietly --armor --export-secret-subkeys >"$work/both.asc"
gpgconf --kill gpg-agent
rm -r "$GNUPGHOME"
mkdir "$GNUPGHOME"
chmod 700 "$GNUPGHOME"
# A key of ten days ago that was good for one, and what it signed then.
quietly --faked-system-time "$(($(date +%s) - 864000))" --passphrase '' --quick-generate-key 'old <old@example.invalid>' ed25519 sign 1d
quietly --armor --export >"$work/expired.asc"
quietly --faked-system-time "$(($(date +%s) - 860000))" --detach-sign --output "$work/expired.sig" "$work/out/update.json"
gpgconf --kill gpg-agent
rm -r "$GNUPGHOME"
mkdir "$GNUPGHOME"
chmod 700 "$GNUPGHOME"
quietly --passphrase '' --quick-generate-key 'other <other@example.invalid>' ed25519 sign 1d
quietly --armor --export >"$work/other.asc"
gpgconf --kill gpg-agent
unset GNUPGHOME

# --- sign and check ---
run check "$work/out"
refused 'an update nobody signed' 'no update.json.sig'
run sign "$work/out"
accepted 'the signing key'
grep -q 'with 1 subkey' "$work/log" || fail 'one subkey did not make one signature'
grep -q 'PRIVATE' "$work/log" && fail 'the log shows a private key'
run check "$work/out"
accepted 'what was signed'
run check "$work/out" 0.1.7
accepted 'what was signed, by its version'
run check "$work/out" 0.1.8
refused 'the update of another version' "is not 0.1.8's"
gpg --batch --quiet --homedir "$work" --dearmor <"$work/public.asc" >"$work/public.gpg" 2>/dev/null
gpgv --quiet --keyring "$work/public.gpg" "$work/out/update.json.sig" "$work/out/update.json" 2>/dev/null || fail 'gpgv alone does not take the signature'

public=$work/other.asc
run check "$work/out"
refused 'a signature by another key' 'not signed by the committed key'
rm -rf "$work/c"
cp -r "$work/out2" "$work/c"
run sign "$work/c"
refused "a secret that is not the committed key's" 'nothing written'
test ! -e "$work/c/update.json.sig" || fail 'a signature nobody can check was written'
unset public

# --- packages.json ---
rm -rf "$work/c"
cp -r "$work/out2" "$work/c"
for name in garam-0.1.7-x86_64.pkg.tar.zst garam_0.1.7_amd64.deb garam-0.1.7.x86_64.rpm; do
	echo "$name" >"$work/c/$name"
done
run check "$work/c"
refused 'packages beside an update nobody signed' 'no update.json.sig'
run sign "$work/c"
accepted 'an update and its packages'
node -e '
const { deepStrictEqual } = require("assert");
const { createHash } = require("crypto");
const said = JSON.parse(require("fs").readFileSync(process.argv[1], "utf8"));
const of = (format, name) => ({ format, name, size: name.length + 1, sha256: createHash("sha256").update(`${name}\n`).digest("hex") });
deepStrictEqual(said, {
  product: "garam", system: "linux", architecture: "amd64", version: "0.1.7",
  packages: [of("arch", "garam-0.1.7-x86_64.pkg.tar.zst"), of("deb", "garam_0.1.7_amd64.deb"), of("rpm", "garam-0.1.7.x86_64.rpm")],
});
' "$work/c/packages.json" || fail 'packages.json does not say what lies there'
run check "$work/c"
accepted 'the packages that are listed'
test ! -e "$work/out/packages.json" || fail 'an update with no package has a packages.json'
cp -r "$work/c" "$work/c2"
echo more >>"$work/c2/garam_0.1.7_amd64.deb"
run check "$work/c2"
refused 'a package that was changed' 'does not list these packages'
cp "$work/c/garam_0.1.7_amd64.deb" "$work/c2/"
cp "$work/c2/update.json.sig" "$work/c2/packages.json.sig"
run check "$work/c2"
refused 'a packages.json with the signature of update.json' 'packages.json is not signed'
rm "$work/c2/packages.json" "$work/c2/packages.json.sig"
run check "$work/c2"
refused 'packages that no packages.json lists' 'no packages.json'

# The time in a signature is what its maker wrote, so one of before the
# key's end is no better.
rm -rf "$work/c"
cp -r "$work/out" "$work/c"
cp "$work/expired.sig" "$work/c/update.json.sig"
public=$work/expired.asc
run check "$work/c"
refused 'a signature by a subkey that has expired' 'expired or was revoked'
unset public

# A rotation: an app knows the old subkey or both.
key=$work/both.asc public=$work/public-both.asc
run sign "$work/c"
accepted 'two subkeys'
grep -q 'with 2 subkey' "$work/log" || fail 'two subkeys did not make two signatures'
run check "$work/c"
accepted 'two signatures'
public=$work/public.asc
run sign "$work/c"
refused 'a new subkey the committed key does not have' 'nothing written'
key=$work/none.asc
run sign "$work/c"
refused 'a key file that is not there' 'not readable'
unset key public
cases=$((cases + 1))
if env -u PACKAGES_SIGNING_KEY_FILE "$script" sign "$work/c" >/dev/null 2>&1; then
	fail 'an unset key was accepted'
fi

# changed <case> <what the log says>: the check after one edit of $work/c.
changed() {
	run check "$work/c"
	refused "$1" "$2"
	rm -rf "$work/c"
	cp -r "$work/out" "$work/c"
}
rm -rf "$work/c"
cp -r "$work/out" "$work/c"
run check "$work/c"
accepted 'the copy the edits are made of'
sed -i 's/"systemPart": 3/"systemPart": 2/' "$work/c/update.json"
changed 'a changed update.json' 'not signed by the committed key'
printf ' ' >>"$work/c/garam-0.1.7-linux-amd64.tar.gz"
changed 'a longer archive' "size or SHA-256"
rm "$work/c/garam-0.1.7-linux-amd64.tar.gz"
changed 'no archive' 'holds no garam-0.1.7'

# otherwise <case> <what the log says> <script>: a manifest that <script>
# changed, m, is signed by nobody.
otherwise() {
	rm -rf "$work/c"
	cp -r "$work/out" "$work/c"
	rm "$work/c/update.json.sig"
	node -e '
const { readFileSync, writeFileSync } = require("fs");
const m = JSON.parse(readFileSync(process.argv[1], "utf8"));
new Function("m", process.argv[2])(m);
writeFileSync(process.argv[1], JSON.stringify(m));
' "$work/c/update.json" "$3"
	run sign "$work/c"
	if test -n "$2"; then
		refused "$1" "$2"
		test ! -e "$work/c/update.json.sig" || fail "$1: signed"
	else
		accepted "$1"
	fi
}
otherwise 'the same manifest' '' ''
otherwise 'another product' 'the product is mvmd' 'm.product = "mvmd"'
otherwise 'another system' 'the system is darwin' 'm.system = "darwin"'
otherwise 'another architecture' 'the architecture is arm64' 'm.architecture = "arm64"'
otherwise 'a member nobody knows' 'update.json holds' 'm.more = 1'
otherwise 'a member of the archive nobody knows' 'the archive holds' 'm.archive.more = 1'
otherwise 'a member of a file nobody knows' 'a file holds' 'm.files[0].more = 1'
otherwise 'a member missing' 'update.json holds' 'delete m.systemPart'
otherwise 'a system part that is no number' 'systemPart is 0' 'm.systemPart = 0'
otherwise 'a date that is none' 'not a UTC time' 'm.date = "today"'
otherwise 'protocols out of order' 'is above' 'm.runnerProtocols = { oldest: 3, newest: 2 }'
otherwise 'a form of one part missing' 'the data forms holds' 'delete m.data.app'
otherwise 'an urgent why of two lines' 'no line of 1 to 200' 'm.urgent = "a\nb"'
otherwise 'a version to follow above its own' 'not below 0.1.7' 'm.follows = "9.0.0"'

# unsigned <case> <what the log says> <tar argument>...: an archive made
# otherwise, whose size and hash update.json names, is signed by nobody.
unsigned() {
	name=$1 says=$2
	shift 2
	rm -rf "$work/c"
	cp -r "$work/out" "$work/c"
	rm "$work/c/update.json.sig"
	(cd "$work/t" && tar --create --format=ustar --sort=name --owner=0 --group=0 --numeric-owner \
		--file "$work/t.tar" "$@" 2>/dev/null)
	${tail:-:} "$work/t.tar"
	gzip -c "$work/t.tar" >"$work/c/garam-0.1.7-linux-amd64.tar.gz"
	${after:-:} "$work/c/garam-0.1.7-linux-amd64.tar.gz"
	node -e '
const { createHash } = require("crypto");
const { readFileSync, writeFileSync } = require("fs");
const [manifest, archive] = process.argv.slice(1);
const m = JSON.parse(readFileSync(manifest, "utf8"));
const body = readFileSync(archive);
m.archive.size = body.length;
m.archive.sha256 = createHash("sha256").update(body).digest("hex");
writeFileSync(manifest, JSON.stringify(m));
' "$work/c/update.json" "$work/c/garam-0.1.7-linux-amd64.tar.gz"
	run sign "$work/c"
	if test -n "$says"; then
		refused "$name" "$says"
		test ! -e "$work/c/update.json.sig" || fail "$name: signed"
	else
		accepted "$name"
	fi
}
record() { head -c 10240 /dev/zero | tr '\0' "$2" >>"$1"; }
more() { record "$1" x; }
zeros() { record "$1" '\0'; }
garbage() { printf garbage >>"$1"; }
member() { more "$work/m" && gzip -c "$work/m" >>"$1"; }
# The last record's own zeros hold it.
within() { printf x | dd of="$1" bs=1 seek="$(($(wc -c <"$1") - 1))" conv=notrunc 2>/dev/null; }
five='acp-adapter claude-adapter garam-bot garam-desktop sluice'
programs "$work/t" 500
# shellcheck disable=SC2086 # the five are five arguments
{
	unsigned 'the same archive made here' '' $five
	tail=more
	unsigned 'data after the end' 'unpacks to 20480' $five
	tail=zeros
	unsigned 'zeros after the end' 'unpacks to 20480' $five
	tail=within
	unsigned 'data in the last record' 'data after its end' $five
	unset tail
	after=garbage
	unsigned 'data after the compressed end' 'data after its end' $five
	after=member
	unsigned 'a second compressed part' 'unpacks to 20480' $five
	unset after
	unsigned 'a program listed and not there' 'holds 4 entries' acp-adapter claude-adapter garam-bot garam-desktop
	echo more >"$work/t/more"
	unsigned 'a program there and not listed' 'holds 6 entries' $five more
	unsigned 'a program given twice' 'holds 6 entries' $five ./sluice
	unsigned 'a path out of the folder' 'a program is not\|the programs are' --absolute-names --transform 's,^sluice$,../sluice,' $five
	chmod 755 "$work/t/sluice"
	unsigned 'another mode' 'the archive holds -rwxr-xr-x' $five
	rm "$work/t/sluice"
	ln -s garam-bot "$work/t/sluice"
	unsigned 'a link' 'the archive holds l' $five
	rm "$work/t/sluice"
	printf 'the program SLUICE\n' >"$work/t/sluice"
	chmod 500 "$work/t/sluice"
	unsigned 'a changed program' 'a program is not the one listed' $five
}

test "$failed" -eq 0 || exit 1
echo "update-bundle-test: $cases runs ok"
