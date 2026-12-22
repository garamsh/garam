#!/bin/sh
# Publishes the apt, dnf and pacman repositories of the release storage
# (ADR-0376). Usage: repo-publish.sh <version>
#
# Each repository is built from what it already lists, where that
# listing's signature verifies, plus the releases garam/index.json and
# <version> name that it lacks. A package is taken from
# garam/<v>/, checked against the committed public key and its own
# name and version, and copied beside the repository that lists it.
# A listing that is absent or does not verify is built again from every
# release, so a run stopped partway is repaired by the next.
#
# Packages and hashed metadata go first and the file a reader starts
# from goes last: apt's InRelease, dnf's repomd.xml, pacman's garam.db.
#
# The storage is written like release-publish.sh writes it (the same
# variables) and read through RELEASES_PUBLIC alone, each read with a
# query of its own so that no edge answers from its cache. The key is
# the file PACKAGES_SIGNING_KEY_FILE names; PACKAGES_PUBLIC_KEY_FILE is
# its public half, packaging/packages-key.asc where unset. Where
# REPO_PURGE_LIST names a file, the address of every upload is appended
# to it.
#
# Needs gpg, curl, jq, ar, dpkg-deb, rpm and rpmkeys, createrepo_c,
# mergerepo_c, repo-add, bsdtar and aws.
set -eu
LC_ALL=C
export LC_ALL

test $# -eq 1 ||
	{
		echo 'repo-publish: takes <version>' >&2; exit 2
	}
own=$1
: "${RELEASES_ENDPOINT:?repo-publish: RELEASES_ENDPOINT is unset}"
: "${RELEASES_BUCKET:?repo-publish: RELEASES_BUCKET is unset}"
: "${RELEASES_PUBLIC:?repo-publish: RELEASES_PUBLIC is unset}"
: "${AWS_ACCESS_KEY_ID:?repo-publish: the storage key is unset: nothing published}"
: "${AWS_SECRET_ACCESS_KEY:?repo-publish: the storage key is unset: nothing published}"
: "${PACKAGES_SIGNING_KEY_FILE:?repo-publish: PACKAGES_SIGNING_KEY_FILE is unset: nothing published}"
public=${PACKAGES_PUBLIC_KEY_FILE:-packaging/packages-key.asc}

die() {
	echo "repo-publish: $*" >&2
	exit 1
}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
chmod 700 "$work"
stamp=$$-$(date +%s)

export GNUPGHOME=$work/sign
mkdir -m 700 "$GNUPGHOME" "$work/verify"
gpg --batch --quiet --import "$PACKAGES_SIGNING_KEY_FILE"
GNUPGHOME=$work/verify gpg --batch --quiet --import "$public"
rpmkeys --dbpath "$work/rpmdb" --import "$public"

# signed_by_us <signature> [<file>]: checks against the public key
# alone.
signed_by_us() {
	GNUPGHOME=$work/verify gpg --batch --quiet --verify "$@" >/dev/null 2>&1
}

# get <path> <file>: reads a published object. Returns 1 where there is
# none and stops on any other answer, so that an outage is never read as
# an empty repository.
get() {
	status=$(curl --silent --show-error --output "$2" --write-out '%{http_code}' "$RELEASES_PUBLIC/$1?t=$stamp")
	case $status in
	200) return 0 ;;
	404) return 1 ;;
	*) die "reading $1 answered $status" ;;
	esac
}

published() {
	status=$(curl --silent --show-error --head --output /dev/null --write-out '%{http_code}' "$RELEASES_PUBLIC/$1?t=$stamp")
	case $status in
	200) return 0 ;;
	404) return 1 ;;
	*) die "asking $1 answered $status" ;;
	esac
}

immutable='public, max-age=31536000, immutable'
# A file replaced in place is revalidated by every reader, so that a
# listing and its signature are never read from two generations.
mutable='no-cache'

# put <file> <path> <cache-control>
put() {
	aws --endpoint-url "$RELEASES_ENDPOINT" s3 cp "$1" "s3://$RELEASES_BUCKET/$2" \
		--cache-control "$3"
	test -z "${REPO_PURGE_LIST:-}" || printf '%s\n' "$RELEASES_PUBLIC/$2" >>"$REPO_PURGE_LIST"
}

# A package is copied once: its name holds its version and never
# changes.
put_once() {
	published "$2" || put "$1" "$2" "$immutable"
}

# package <version> <file name>: the file, downloaded and checked, in
# $work/pkg.
mkdir "$work/pkg"
package() {
	test -f "$work/pkg/$2" && return 0
	get "garam/$1/$2" "$work/part" || die "garam/$1/$2 is not published"
	case $2 in
	*.deb)
		rm -rf "$work/ar"
		mkdir "$work/ar"
		(cd "$work/ar" && ar x ../part)
		members=$(ar t "$work/part" | tr '\n' ' ')
		case $members in
		'debian-binary control.tar.'*' data.tar.'*' _gpgorigin ') ;;
		*) die "$2 holds other members than a signed package: $members" ;;
		esac
		test "$(ar t "$work/part" | wc -l)" -eq 4 || die "$2 holds more than four members"
		(cd "$work/ar" && cat debian-binary control.tar.* data.tar.*) >"$work/signed"
		signed_by_us "$work/ar/_gpgorigin" "$work/signed" || die "$2 is not signed with the packages key"
		rm -f "$work/signed"
		is=$(dpkg-deb -f "$work/part" Package)/$(dpkg-deb -f "$work/part" Version | sed 's/^0://')
		want=garam/$(printf '%s' "$1" | sed 's/-/~/')
		;;
	*.rpm)
		rpmkeys --dbpath "$work/rpmdb" --define '_pkgverify_level all' -K "$work/part" >/dev/null ||
			die "$2 is not signed with the packages key"
		is=$(rpm --dbpath "$work/rpmdb" -qp --qf '%{NAME}/%{VERSION}' "$work/part")
		want=garam/$(printf '%s' "$1" | sed 's/-/~/')
		;;
	*.pkg.tar.zst)
		get "garam/$1/$2.sig" "$work/pkg/$2.sig" || die "garam/$1/$2.sig is not published"
		signed_by_us "$work/pkg/$2.sig" "$work/part" || die "$2 is not signed with the packages key"
		info=$(bsdtar -xOf "$work/part" .PKGINFO)
		is=$(printf '%s\n' "$info" | sed -n 's/^pkgname = //p')/$(printf '%s\n' "$info" | sed -n 's/^pkgver = \(0:\)\{0,1\}\(.*\)-[0-9]*$/\2/p')
		want=garam/$(printf '%s' "$1" | sed 's/-//')
		;;
	*) die "$2 is no package" ;;
	esac
	test "$is" = "$want" || die "$2 is $is inside, not $want"
	mv "$work/part" "$work/pkg/$2"
}

version_pattern='[0-9]+\.[0-9]+\.[0-9]+(-(dev|rc)\.[0-9]+)?'

# The releases to list: those the download index names, and this one,
# which a release publishing beside this one may have left out of it.
if get garam/index.json "$work/index.json"; then
	jq -r '.releases[] | select(any(.files[]; .product == "garam")) | .version' "$work/index.json" >"$work/indexed" ||
		die 'garam/index.json is not a release index'
else
	: >"$work/indexed"
fi
{
	cat "$work/indexed"
	echo "$own"
} | sort -u >"$work/wanted"
if grep -Evx "$version_pattern" "$work/wanted" >/dev/null; then
	die "a version is not a release's: $(grep -Evx "$version_pattern" "$work/wanted" | head -n 1)"
fi

# A system upgrade takes the highest version listed, so a pre-release
# above the highest release is not listed (ADR-0399). A tilde sorts
# before what it follows.
highest=$(grep -v -e - "$work/wanted" | sort -V | tail -n 1) || highest=
if test -n "$highest"; then
	while read -r v; do
		tilde=$(printf '%s' "$v" | sed 's/-/~/')
		if test "$tilde" = "$v" ||
			test "$(printf '%s\n' "$tilde" "$highest" | sort -V | tail -n 1)" = "$highest"; then
			echo "$v"
		fi
	done <"$work/wanted" >"$work/offered"
	mv "$work/offered" "$work/wanted"
fi

# missing <listed-versions-file>: the wanted versions it lacks.
missing() {
	sort -u "$1" | comm -13 - "$work/wanted"
}

aws configure set default.s3.addressing_style path

# apt ----------------------------------------------------------------

dist=garam/apt/dists/stable
binary=main/binary-amd64
apt=$work/apt
mkdir -p "$apt/by-hash"
: >"$apt/Packages"
: >"$apt/listed"
if get "$dist/InRelease" "$apt/InRelease.old"; then
	if signed_by_us "$apt/InRelease.old"; then
		GNUPGHOME=$work/verify gpg --batch --quiet --decrypt "$apt/InRelease.old" >"$apt/Release.old" 2>/dev/null
		hash=$(awk -v f="$binary/Packages" '$1 == "SHA256:" { in256 = 1; next } in256 && $3 == f { print $1; exit }' "$apt/Release.old")
		if test -n "$hash" && get "$dist/$binary/by-hash/SHA256/$hash" "$apt/Packages.old" &&
			test "$(sha256sum "$apt/Packages.old" | cut -d' ' -f1)" = "$hash"; then
			cp "$apt/Packages.old" "$apt/Packages"
			sed -n 's|^Filename: pool/garam_\(.*\)_amd64\.deb$|\1|p' "$apt/Packages" >"$apt/listed"
		else
			echo "repo-publish: apt: the listing InRelease names is not there: built again" >&2
		fi
	else
		echo "repo-publish: apt: InRelease does not verify: built again" >&2
	fi
fi
for v in $(missing "$apt/listed"); do
	name=garam_${v}_amd64.deb
	package "$v" "$name"
	put_once "$work/pkg/$name" "garam/apt/pool/$name"
	{
		dpkg-deb -f "$work/pkg/$name"
		printf 'Filename: pool/%s\n' "$name"
		printf 'Size: %s\n' "$(wc -c <"$work/pkg/$name" | tr -d ' ')"
		printf 'SHA256: %s\n\n' "$(sha256sum "$work/pkg/$name" | cut -d' ' -f1)"
	} >>"$apt/Packages"
done
gzip -9nc "$apt/Packages" >"$apt/Packages.gz"
{
	printf 'Origin: garam\nLabel: garam\nSuite: stable\nCodename: stable\n'
	printf 'Architectures: amd64\nComponents: main\nAcquire-By-Hash: yes\n'
	printf 'Date: %s\n' "$(date -u '+%a, %d %b %Y %H:%M:%S UTC')"
	printf 'SHA256:\n'
	for f in Packages Packages.gz; do
		printf ' %s %s %s\n' "$(sha256sum "$apt/$f" | cut -d' ' -f1)" "$(wc -c <"$apt/$f" | tr -d ' ')" "$binary/$f"
	done
} >"$apt/Release"
gpg --batch --quiet --yes --clearsign --output "$apt/InRelease" "$apt/Release"
signed_by_us "$apt/InRelease" || die 'the key signed with is not the committed public key'

# dnf ----------------------------------------------------------------

rpmdir=garam/rpm/x86_64
dnf=$work/dnf
mkdir -p "$dnf/old/repodata" "$dnf/new"
: >"$dnf/listed"
old=false
if get "$rpmdir/repodata/repomd.xml" "$dnf/old/repodata/repomd.xml" &&
	get "$rpmdir/repodata/repomd.xml.asc" "$dnf/repomd.xml.asc.old"; then
	if signed_by_us "$dnf/repomd.xml.asc.old" "$dnf/old/repodata/repomd.xml"; then
		old=true
		for href in $(sed -n 's|.*<location href="\(repodata/[^"]*\)".*|\1|p' "$dnf/old/repodata/repomd.xml"); do
			printf '%s\n' "$href" | grep -Eqx 'repodata/[0-9a-f]{64}-[A-Za-z0-9._-]+' ||
				die "rpm: repomd.xml names $href"
			if ! get "$rpmdir/$href" "$dnf/old/$href" ||
				test "repodata/$(sha256sum "$dnf/old/$href" | cut -d' ' -f1)" != "${href%%-*}"; then
				old=false
			fi
		done
	fi
	if test "$old" = true; then
		gzip -dc "$dnf"/old/repodata/*-primary.xml.gz |
			sed -n 's|.*<location href="garam-\(.*\)\.x86_64\.rpm".*|\1|p' >"$dnf/listed"
	else
		echo "repo-publish: rpm: the listing does not verify: built again" >&2
	fi
fi
for v in $(missing "$dnf/listed"); do
	name=garam-$v.x86_64.rpm
	package "$v" "$name"
	put_once "$work/pkg/$name" "$rpmdir/$name"
	cp "$work/pkg/$name" "$dnf/new/"
done
createrepo_c --quiet "$dnf/new"
if test "$old" = true; then
	mergerepo_c --all --omit-baseurl --no-database --compress-type gz \
		--repo "file://$dnf/old" --repo "file://$dnf/new" --outputdir "$dnf/merged" >/dev/null
	metadata=$dnf/merged/repodata
else
	metadata=$dnf/new/repodata
fi
gpg --batch --quiet --yes --armor --detach-sign --output "$dnf/repomd.xml.asc" "$metadata/repomd.xml"

# pacman -------------------------------------------------------------

archdir=garam/arch/x86_64
arch=$work/arch
mkdir -p "$arch"
: >"$arch/listed"
if get "$archdir/garam.db" "$arch/garam.db.old" && get "$archdir/garam.db.sig" "$arch/garam.db.sig.old"; then
	if signed_by_us "$arch/garam.db.sig.old" "$arch/garam.db.old"; then
		bsdtar -xOf "$arch/garam.db.old" '*/desc' |
			sed -n 's|^garam-\(.*\)-x86_64\.pkg\.tar\.zst$|\1|p' >"$arch/listed"
	else
		echo "repo-publish: arch: garam.db does not verify: built again" >&2
	fi
fi
# Every release's package stays beside the database, which lists the
# newest alone: pacman keeps one version of a name in a database.
for v in $(cat "$work/wanted"); do
	name=garam-$v-x86_64.pkg.tar.zst
	published "$archdir/$name" && published "$archdir/$name.sig" && continue
	package "$v" "$name"
	put_once "$work/pkg/$name.sig" "$archdir/$name.sig"
	put_once "$work/pkg/$name" "$archdir/$name"
done
# A tilde sorts before what it follows, so -dev and -rc come before the
# release.
newest=$(cat "$work/wanted" "$arch/listed" | sed 's/-/~/' | sort -V | tail -n 1 | sed 's/~/-/')
name=garam-$newest-x86_64.pkg.tar.zst
package "$newest" "$name"
repo-add --quiet "$arch/garam.db.tar.gz" "$work/pkg/$name" >/dev/null
gpg --batch --quiet --yes --detach-sign --output "$arch/garam.db.sig" "$arch/garam.db.tar.gz"
# repo-add writes the file lists beside the database: pacman -Fy reads
# them.
gpg --batch --quiet --yes --detach-sign --output "$arch/garam.files.sig" "$arch/garam.files.tar.gz"

# The listings: each set's files that are new by name first, and the one
# a reader starts from last.
for f in Packages Packages.gz; do
	put "$apt/$f" "$dist/$binary/by-hash/SHA256/$(sha256sum "$apt/$f" | cut -d' ' -f1)" "$immutable"
done
for f in Packages Packages.gz; do
	put "$apt/$f" "$dist/$binary/$f" "$mutable"
done
put "$apt/InRelease" "$dist/InRelease" "$mutable"

for f in "$metadata"/*; do
	test "${f##*/}" = repomd.xml || put "$f" "$rpmdir/repodata/${f##*/}" "$immutable"
done
put "$dnf/repomd.xml.asc" "$rpmdir/repodata/repomd.xml.asc" "$mutable"
put "$metadata/repomd.xml" "$rpmdir/repodata/repomd.xml" "$mutable"
cat >"$dnf/garam.repo" <<EOF
[garam]
name=garam
baseurl=$RELEASES_PUBLIC/$rpmdir
enabled=1
gpgcheck=1
repo_gpgcheck=1
metadata_expire=1h
gpgkey=$RELEASES_PUBLIC/signing-key.asc
EOF
put "$dnf/garam.repo" garam/rpm/garam.repo "$mutable"

put "$arch/garam.files.sig" "$archdir/garam.files.sig" "$mutable"
put "$arch/garam.files.tar.gz" "$archdir/garam.files" "$mutable"
put "$arch/garam.db.sig" "$archdir/garam.db.sig" "$mutable"
put "$arch/garam.db.tar.gz" "$archdir/garam.db" "$mutable"

echo "repo-publish: $(wc -l <"$work/wanted" | tr -d ' ') releases listed, pacman's newest $newest"
