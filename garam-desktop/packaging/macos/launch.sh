#!/bin/sh
# Starts the signed app of a disk image on a GitHub runner, which is the
# one Mac that may: macOS ends a program whose entitlements its profile
# does not bear out as it starts, which nothing before this sees. The
# app is to stay up, and to do so again once ended. The program in it
# that holds garam's Linux is to get past the key of the logins twice:
# no system was brought here, so it then says that and ends, with no
# machine started. It runs what was signed, so it needs no secret and
# refuses to run where anything the signing used is left. The app is to
# say the version it was built as.
#
# Usage: launch.sh <signed garam.dmg> <version>
set -eu
here=$(cd "$(dirname "$0")" && pwd)
fail() {
	echo "launch: $1" >&2
	exit 1
}
. "$here/bundle.sh"
dmg=$1
version=${2:?the version the app was built as}

# The program writes a key into the keychain of whoever runs it.
test "${GITHUB_ACTIONS:-}" = true || fail "this runs on a GitHub runner alone"
for name in GARAM_MAC_SIGNING_P12_BASE64 GARAM_MAC_SIGNING_P12_PASSWORD \
	GARAM_MAC_SIGNING_FINGERPRINT GARAM_MAC_PROFILE_APP_BASE64 \
	GARAM_MAC_PROFILE_LINUX_BASE64; do
	eval "test -z \"\${$name:-}\"" || fail "$name is given to the step that runs the app"
done
# The profiles in the app itself are part of it. These are the files
# that sign.sh makes of the secrets.
left=$(find "$RUNNER_TEMP" -name 'signing.*' -o -name '*.p12' -o -name '*.keychain-db' \
	-o -name app.provisionprofile -o -name linux.provisionprofile)
test -z "$left" || fail "files of the signing are left on this runner"
# Both answers name the certificate's holder, and are not printed.
keychains=$(security list-keychains -d user) || fail "the keychains cannot be listed"
case $keychains in
*signing.keychain*) fail "the signing keychain is still listed" ;;
esac
identities=$(security find-identity -v -p codesigning) || fail "the identities cannot be listed"
case $identities in
*"Developer ID Application:"*) fail "this runner can still sign as the Developer ID" ;;
esac

work=$(mktemp -d "$RUNNER_TEMP/launch.XXXXXX")
mount=$work/mount
mkdir "$mount"
pid=
# alive says whether the process $1 runs. One that ended and was not
# waited for does not.
alive() {
	state=$(ps -o stat= -p "$1" 2>/dev/null) || return 1
	case $state in
	'' | *Z*) return 1 ;;
	esac
}
# end ends what $pid names, by force where it does not end when asked.
end() {
	test -n "$pid" || return 0
	kill "$pid" 2>/dev/null || true
	n=0
	while alive "$pid" && test "$n" -lt 10; do
		sleep 1
		n=$((n + 1))
	done
	kill -9 "$pid" 2>/dev/null || true
	wait "$pid" 2>/dev/null || true
	pid=
}
cleanup() {
	end
	hdiutil detach "$mount" >/dev/null 2>&1 || true
	rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

hdiutil attach -readonly -nobrowse -mountpoint "$mount" "$dmg" >/dev/null
only_garam "$mount/garam.app"
cp -Rp "$mount/garam.app" "$work/"
hdiutil detach "$mount" >/dev/null
app=$work/garam.app

said=$("$app/Contents/MacOS/garam-desktop" --version) || fail "the app does not say its version"
echo "launch: the app says: $said"
test "$said" = "garam-desktop version $version" || fail "the app was to say version $version"

# stays starts the app and requires that it is up after the seconds a
# broken signature or a fault at its start would not give it.
stays() {
	"$app/Contents/MacOS/garam-desktop" >"$work/app.log" 2>&1 &
	pid=$!
	n=0
	while test "$n" -lt "${GARAM_LAUNCH_SECONDS:-30}"; do
		sleep 1
		n=$((n + 1))
		if ! alive "$pid"; then
			status=0
			wait "$pid" || status=$?
			pid=
			tail -n 20 "$work/app.log" >&2
			fail "the app ended with status $status $1"
		fi
	done
	end
}
stays "on its first start"
stays "when started again"

# holds runs the program that holds garam's Linux to the end it has
# where no system was brought, which is past the key: it reads the key,
# or makes it, before it asks for a system.
holds() {
	"$app/$holder_in_app/Contents/MacOS/garam-linux-holder" >"$work/holder.log" 2>&1 &
	pid=$!
	n=0
	while alive "$pid"; do
		test "$n" -lt "${GARAM_HOLDER_SECONDS:-60}" ||
			fail "the program that holds garam's Linux did not end $1"
		sleep 1
		n=$((n + 1))
	done
	status=0
	wait "$pid" || status=$?
	pid=
	if ! grep -q -x "garam-linux-holder: garam's Linux is not on this PC" "$work/holder.log"; then
		grep '^garam-linux-holder:' "$work/holder.log" >&2 || true
		fail "the program that holds garam's Linux ended with status $status $1, and not for want of a system"
	fi
}
holds "on its first start"
holds "when started again"
echo "launch: the app stayed up twice, and its holder got past the key twice"
