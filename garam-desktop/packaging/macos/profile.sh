# Sourced by sign.sh. A provisioning profile is what lets a Developer ID
# program claim an entitlement of the keychain: one that does not fit has
# macOS end the program as it starts. It uses work, team and fail of what
# sources it, and says no value of a profile.

# profile_fits holds the profile in $1 to the bundle ID $2, the team, the
# keychain group $3, the certificate whose SHA-256 is $4, and the day.
profile_fits() {
	decoded=$work/profile.plist
	security cms -D -i "$1" -o "$decoded" >/dev/null 2>&1 ||
		fail "the profile of $2 cannot be read"
	test "$(profile_says 'Entitlements.com\.apple\.application-identifier')" = "$team.$2" ||
		fail "the profile of $2 is for another bundle ID or team"

	grants=
	count=$(profile_says Entitlements.keychain-access-groups) || count=0
	i=0
	while test "$i" -lt "$count"; do
		case $(profile_says "Entitlements.keychain-access-groups.$i") in
		"$team.*" | "$3") grants=yes ;;
		esac
		i=$((i + 1))
	done
	test -n "$grants" || fail "the profile of $2 does not grant the keychain group"

	holds=
	count=$(profile_says DeveloperCertificates) || count=0
	i=0
	while test "$i" -lt "$count"; do
		of=$(profile_says "DeveloperCertificates.$i" | base64 --decode | openssl dgst -sha256 -r)
		test "$(fingerprint "${of%% *}")" != "$(fingerprint "$4")" || holds=yes
		i=$((i + 1))
	done
	test -n "$holds" || fail "the profile of $2 is not for the signing certificate"

	test "$(profile_says ProvisionsAllDevices)" = true ||
		fail "the profile of $2 is not for programs given out by Developer ID"
	ends=$(profile_says ExpirationDate) || fail "the profile of $2 says no day it ends"
	# Both are written as 2006-01-02T15:04:05Z, which orders as text. A
	# build is not to end with its profile while it may still be in use.
	later=$(($(date -u +%Y) + 5))-$(date -u +%m-%dT%H:%M:%SZ)
	expr "x$ends" \> "x$later" >/dev/null ||
		fail "the profile of $2 ends within five years"
}

# entitled holds the entitlements of the signed program $1 to the file $2.
entitled() {
	codesign -d --entitlements - --xml "$1" >"$work/signed.plist"
	plutil -convert xml1 -o "$work/signed.xml" "$work/signed.plist"
	plutil -convert xml1 -o "$work/wanted.xml" "$2"
	cmp -s "$work/signed.xml" "$work/wanted.xml" ||
		fail "the entitlements of a signed program are not those it was to have"
}

# bundle_is holds the bundle at $1 to the bundle ID $2, which is the one
# its profile was held to.
bundle_is() {
	test "$(plutil -extract CFBundleIdentifier raw -o - "$1/Contents/Info.plist" 2>/dev/null)" = "$2" ||
		fail "a bundle's ID is not that of its profile, $2"
}

# hardened holds the signed program $1 to the hardened runtime. What
# codesign says of it names the certificate, and stays in the folder.
hardened() {
	codesign -d --verbose=2 "$1" >"$work/described" 2>&1 ||
		fail "a signed program cannot be described"
	grep -q '^CodeDirectory .*flags=0x[0-9a-f]*(.*runtime.*)' "$work/described" ||
		fail "a signed program has no hardened runtime"
}

profile_says() { plutil -extract "$1" raw -o - "$decoded" 2>/dev/null; }

# fingerprint is $1 as one way of writing it, whoever copied it.
fingerprint() { printf '%s' "$1" | tr -d ': \n' | tr 'A-F' 'a-f'; }
