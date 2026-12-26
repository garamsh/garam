#!/bin/sh
# Tests tooling/release-order.sh: 0.2.0 comes after 0.1.6 in what the
# package repositories list and in what the package managers compare
# (ADR-0443). The repositories hold the versions the packages carry
# inside, so each of dpkg, rpm and vercmp that is on this system reads
# those forms; at least one of the three has to be.
set -eu
LC_ALL=C
export LC_ALL

here=$(dirname "$0")
. "$here/release-order.sh"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

fail() {
	echo "release-order-test: $*" >&2
	exit 1
}

# offered <wanted versions> <expected listed versions>
offered() {
	printf '%s\n' $1 >"$work/wanted"
	got=$(offered_versions "$work/wanted" | tr '\n' ' ')
	test "$got" = "$2 " || fail "of $1 listed $got, not $2"
}
offered '0.1.6 0.2.0-dev.1' '0.1.6'
offered '0.1.6 0.2.0-dev.1 0.2.0' '0.1.6 0.2.0-dev.1 0.2.0'
offered '0.10.0 0.2.0 0.2.1-rc.1 0.10.1-rc.1' '0.10.0 0.2.0 0.2.1-rc.1'
offered '0.2.0-dev.1' '0.2.0-dev.1'

# newest <versions> <expected>
newest() {
	printf '%s\n' $1 >"$work/listed"
	got=$(newest_version "$work/listed")
	test "$got" = "$2" || fail "of $1 the newest is $got, not $2"
}
newest '0.2.0 0.1.6' '0.2.0'
newest '0.2.0 0.10.0' '0.10.0'
newest '0.1.6 0.2.0-dev.1' '0.2.0-dev.1'
newest '0.2.0-rc.1 0.2.0 0.2.0-dev.2' '0.2.0'

# Lowest first, as the deb and rpm packages name them; the Arch package
# drops the tilde's place altogether (0.2.0dev.1).
ascending='0.1.6 0.2.0~dev.1 0.2.0~rc.1 0.2.0~rc.10 0.2.0 0.10.0 1.0.0'
compared=

previous=
for v in $ascending; do
	if test -n "$previous"; then
		if command -v dpkg >/dev/null; then
			dpkg --compare-versions "$previous" lt "$v" || fail "dpkg holds $v not above $previous"
			compared=1
		fi
		if command -v rpm >/dev/null; then
			# rpm's Lua answers -1 where the first is the lower.
			got=$(rpm --eval "%{lua:print(rpm.vercmp('$previous', '$v'))}")
			test "$got" = -1 || fail "rpm holds $v not above $previous"
			compared=1
		fi
		if command -v vercmp >/dev/null; then
			got=$(vercmp "$(printf '%s' "$previous" | sed 's/~//')" "$(printf '%s' "$v" | sed 's/~//')")
			test "$got" = -1 || fail "vercmp holds $v not above $previous"
			compared=1
		fi
	fi
	previous=$v
done
test -n "$compared" || fail 'none of dpkg, rpm and vercmp is here to compare with'

echo 'release-order-test: ok'
