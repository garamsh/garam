#!/bin/sh
# Runs tooling/repo-publish.sh in an Ubuntu container against a release
# storage that is a directory: the S3 client is a stand-in that copies
# into it, and a local server answers the public reads, or 525 as many
# times as /tmp/fault says. It releases
# 0.1.0-dev.1, then 0.1.0-dev.2 and 0.1.0-rc.1, with a run stopped
# partway, a listing altered in the storage and a package of another
# key, and leaves the storage as it was after the first release in
# /out/first and after the last in /out/last. Mounts: /src the
# repository, /made what build.sh wrote, /out, whose files are given to
# HOST_OWNER. Changes the machine it runs on.
set -eu
trap 'chown -R "$HOST_OWNER" /out; chmod -R a+rX /out' EXIT

export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq --no-install-recommends \
	binutils createrepo-c curl gnupg jq libarchive-tools makepkg pacman-package-manager python3 rpm ca-certificates >/dev/null

fail() {
	echo "repositories test: $*" >&2
	exit 1
}

mkdir /storage /bin-stub
cat >/bin-stub/aws <<'STUB'
#!/bin/sh
# Takes `aws --endpoint-url <url> s3 cp <file> s3://releases/<key> ...`.
# With FAIL_AT=<key> the upload of that key fails, as a run stopped
# there would leave the storage.
test "$1" = configure && exit 0
key=${6#s3://releases/}
test "$key" != "${FAIL_AT:-}" || exit 1
mkdir -p "/storage/$(dirname "$key")"
cp "$5" "/storage/$key"
echo "$key" >>/tmp/uploads
echo "${AWS_MAX_ATTEMPTS:-}" >/tmp/attempts
STUB
chmod +x /bin-stub/aws
export PATH="/bin-stub:$PATH"

cat >/bin-stub/serve.py <<'STUB'
import functools
import http.server
import pathlib

FAULT = pathlib.Path("/tmp/fault")


class Storage(http.server.SimpleHTTPRequestHandler):
    def send_head(self):
        left = int(FAULT.read_text()) if FAULT.exists() else 0
        if left > 0:
            FAULT.write_text(str(left - 1))
            self.send_error(525)
            return None
        return super().send_head()


handler = functools.partial(Storage, directory="/storage")
http.server.ThreadingHTTPServer(("127.0.0.1", 8000), handler).serve_forever()
STUB
python3 /bin-stub/serve.py >/dev/null 2>&1 &
until curl -s -o /dev/null http://127.0.0.1:8000/; do sleep 0.2; done

export RELEASES_ENDPOINT=http://unused RELEASES_BUCKET=releases RELEASES_PUBLIC=http://127.0.0.1:8000
export AWS_ACCESS_KEY_ID=k AWS_SECRET_ACCESS_KEY=s
export PACKAGES_SIGNING_KEY_FILE=/made/key.sec.asc PACKAGES_PUBLIC_KEY_FILE=/made/key.pub.asc
export REPO_PURGE_LIST=/tmp/purge
cp /made/key.pub.asc /storage/signing-key.asc
cd /src

# release <version>: what release-publish.sh leaves, packages and index.
release() {
	mkdir -p "/storage/garam/$1"
	cp "/made/$1"/* "/storage/garam/$1/"
	test -f /storage/garam/index.json || echo '{"releases":[]}' >/storage/garam/index.json
	jq --arg v "$1" '.releases |= [{version: $v, files: [{product: "garam"}]}] + .' \
		/storage/garam/index.json >/tmp/index.json
	cp /tmp/index.json /storage/garam/index.json
}
publish() {
	: >/tmp/uploads
	: >/tmp/purge
	tooling/repo-publish.sh "$1"
}
# The versions each repository lists.
apt_lists() { sed -n 's/^Version: 0://p' /storage/garam/apt/dists/stable/main/binary-amd64/Packages | sort | tr '\n' ' '; }
dnf_lists() {
	gzip -dc /storage/garam/rpm/x86_64/repodata/"$(sed -n 's|.*href="repodata/\([^"]*-primary\.xml\.gz\)".*|\1|p' /storage/garam/rpm/x86_64/repodata/repomd.xml)" |
		sed -n 's|.*<location href="\([^"]*\)".*|\1|p' | sort | tr '\n' ' '
}
arch_lists() { bsdtar -xOf /storage/garam/arch/x86_64/garam.db '*/desc' | grep '\.pkg\.tar\.zst$' | tr '\n' ' '; }
want() {
	test "$1" = "$2" || fail "$3 lists [$1], want [$2]"
}
one_rpm=garam-0.1.0-dev.1.x86_64.rpm
all_rpm="$one_rpm garam-0.1.0-dev.2.x86_64.rpm garam-0.1.0-rc.1.x86_64.rpm "

release 0.1.0-dev.1
publish 0.1.0-dev.1
want "$(apt_lists)" '0.1.0~dev.1 ' apt
want "$(dnf_lists)" "$one_rpm " rpm
want "$(arch_lists)" 'garam-0.1.0-dev.1-x86_64.pkg.tar.zst ' arch
# What a reader starts from goes after all it names, in each set.
for pair in \
	'apt/pool/ apt/dists/stable/InRelease' \
	'apt/dists/stable/main/binary-amd64/by-hash/ apt/dists/stable/InRelease' \
	'rpm/x86_64/garam- rpm/x86_64/repodata/repomd.xml$' \
	'rpm/x86_64/repodata/[0-9a-f]\{64\} rpm/x86_64/repodata/repomd.xml$' \
	'arch/x86_64/garam- arch/x86_64/garam.db$' \
	'arch/x86_64/garam.files$ arch/x86_64/garam.db$'; do
	last_part=$(grep -n "garam/${pair% *}" /tmp/uploads | tail -n 1 | cut -d: -f1)
	pointer=$(grep -n "garam/${pair#* }" /tmp/uploads | tail -n 1 | cut -d: -f1)
	test -n "$last_part" && test -n "$pointer" && test "$last_part" -lt "$pointer" ||
		fail "${pair% *} was not uploaded before ${pair#* }"
done
grep -qx 'http://127.0.0.1:8000/garam/apt/dists/stable/InRelease' /tmp/purge || fail 'InRelease is not to be purged'
grep -qx 'metadata_expire=1h' /storage/garam/rpm/garam.repo || fail 'garam.repo keeps metadata for dnf5 default'
# A run again copies no package a repository already holds, and every
# file it writes, new ones included, is to be purged.
publish 0.1.0-dev.1
grep -qx 10 /tmp/attempts || fail 'the uploads were not tried ten times'
grep -E '\.(deb|rpm|zst|zst\.sig)$' /tmp/uploads && fail 'a package already there was uploaded again'
sed "s|^|$RELEASES_PUBLIC/|" /tmp/uploads | cmp -s - /tmp/purge || fail 'what was uploaded is not what is to be purged'
for f in rpm/garam.repo arch/x86_64/garam.files arch/x86_64/garam.files.sig; do
	grep -qx "$RELEASES_PUBLIC/garam/$f" /tmp/purge || fail "$f is not to be purged"
done
cp -a /storage /out/first

# One server error is asked again and the run goes on. One that lasts
# stops the run before anything is uploaded.
echo 1 >/tmp/fault
publish 0.1.0-dev.1 2>/tmp/log || fail "one 525 stopped the run: $(cat /tmp/log)"
grep -q 'answered 525, asking again' /tmp/log || fail 'the 525 was not asked again'
echo 1000 >/tmp/fault
publish 0.1.0-dev.1 2>/tmp/log && fail 'a storage that only answers 525 was published to'
grep -q 'answered 525$' /tmp/log || fail "refused for another reason: $(cat /tmp/log)"
test ! -s /tmp/uploads || fail 'something was uploaded beside the refusal'
rm /tmp/fault

# A run stopped before apt's InRelease leaves the listing as it was and
# every file it names in place.
release 0.1.0-dev.2
: >/tmp/uploads
FAIL_AT=garam/apt/dists/stable/InRelease tooling/repo-publish.sh 0.1.0-dev.2 && fail 'a stopped run succeeded'
old=$(awk '$3 == "main/binary-amd64/Packages" { print $1; exit }' /storage/garam/apt/dists/stable/InRelease)
grep -c '^Package:' "/storage/garam/apt/dists/stable/main/binary-amd64/by-hash/SHA256/$old" | grep -qx 1 ||
	fail 'the listing InRelease names is not there'
# And one stopped between dnf's signature and repomd.xml, whose pair
# then does not verify, is repaired by the next run.
FAIL_AT=garam/rpm/x86_64/repodata/repomd.xml tooling/repo-publish.sh 0.1.0-dev.2 && fail 'a stopped run succeeded'
publish 0.1.0-dev.2 2>/tmp/log
grep -q 'rpm: the listing does not verify: built again' /tmp/log || fail 'the half-written rpm listing was trusted'
want "$(apt_lists)" '0.1.0~dev.1 0.1.0~dev.2 ' apt
want "$(dnf_lists)" "$one_rpm garam-0.1.0-dev.2.x86_64.rpm " rpm

# A listing altered in the storage is not signed again.
sed -i 's/^Origin: garam$/Origin: intruder/' /storage/garam/apt/dists/stable/InRelease
release 0.1.0-rc.1
publish 0.1.0-rc.1 2>/tmp/log
grep -q 'apt: InRelease does not verify: built again' /tmp/log || fail 'an altered InRelease was trusted'
want "$(apt_lists)" '0.1.0~dev.1 0.1.0~dev.2 0.1.0~rc.1 ' apt
want "$(dnf_lists)" "$all_rpm" rpm
want "$(arch_lists)" 'garam-0.1.0-rc.1-x86_64.pkg.tar.zst ' arch
for v in 0.1.0-dev.1 0.1.0-dev.2 0.1.0-rc.1; do
	test -f "/storage/garam/arch/x86_64/garam-$v-x86_64.pkg.tar.zst.sig" || fail "arch $v is gone"
done

# A release the index lost to one beside it stays listed, and an older
# tag run again does not take pacman's database back.
jq 'del(.releases[] | select(.version == "0.1.0-rc.1"))' /storage/garam/index.json >/tmp/index.json
cp /tmp/index.json /storage/garam/index.json
publish 0.1.0-dev.2
want "$(dnf_lists)" "$all_rpm" rpm
want "$(arch_lists)" 'garam-0.1.0-rc.1-x86_64.pkg.tar.zst ' arch
cp -a /storage /out/last

# Once a release is out, a pre-release above it is listed nowhere and a
# system upgrade stays on the release.
release 0.1.0
publish 0.1.0
release 0.1.1-dev.1
publish 0.1.1-dev.1
want "$(apt_lists)" '0.1.0 0.1.0~dev.1 0.1.0~dev.2 0.1.0~rc.1 ' apt
want "$(dnf_lists)" "${all_rpm}garam-0.1.0.x86_64.rpm " rpm
want "$(arch_lists)" 'garam-0.1.0-x86_64.pkg.tar.zst ' arch
# The next release is listed, and so then is what led to it.
release 0.1.1
publish 0.1.1
want "$(apt_lists)" '0.1.0 0.1.0~dev.1 0.1.0~dev.2 0.1.0~rc.1 0.1.1 0.1.1~dev.1 ' apt
want "$(arch_lists)" 'garam-0.1.1-x86_64.pkg.tar.zst ' arch

# A package another key signed, and one holding another version than its
# name, publish nothing.
release 0.1.0-rc.2
: >/tmp/uploads
publish 0.1.0-rc.2 2>/tmp/log && fail "a stranger's package was published"
grep -q 'not signed with the packages key' /tmp/log || fail "refused for another reason: $(cat /tmp/log)"
test ! -s /tmp/uploads || fail 'something was uploaded beside the refusal'
cp /storage/garam/0.1.0-rc.1/garam_0.1.0-rc.1_amd64.deb /storage/garam/0.1.0-rc.2/garam_0.1.0-rc.2_amd64.deb
publish 0.1.0-rc.2 2>/tmp/log && fail 'a renamed package was published'
grep -q 'inside, not garam/0.1.0~rc.2' /tmp/log || fail "refused for another reason: $(cat /tmp/log)"

echo 'repositories test: publishing passed'
