# Sourced by the install tests of the bundle: what its scripts and the
# launcher keep of the versions before (packaging/README.md). The caller
# has `fail`, and `upgrade` runs the package's preinstall as its manager
# does at an upgrade.

previous=/usr/lib/garam-previous

# becomes has the version installed be another, as an upgrade's files do.
becomes() {
	sed -i "s/^  \"version\": .*/  \"version\": \"$1\",/" /usr/lib/garam/update.json
	/usr/lib/garam/garam-launch prune-previous || fail "the launcher does not prune $previous"
}

keeps() {
	got=$(ls "$previous" | xargs)
	[ "$got" = "$*" ] || fail "$previous holds [$got], want [$*]"
	[ ! -e "$previous/.replaced" ] || fail "the note of the version replaced is left"
}

check_previous() {
	now=$(sed -n 's/^  "version": "\(.*\)",$/\1/p' /usr/lib/garam/update.json)
	[ -n "$now" ] || fail "update.json names no version"
	[ "$(stat -c '%a %U:%G' /var/lib/garam/passed)" = "1777 root:root" ] || fail "nobody can say which version passed"

	upgrade
	for name in garam-desktop garam-bot claude-adapter acp-adapter sluice update.json; do
		[ "$previous/$now/$name" -ef "/usr/lib/garam/$name" ] || fail "$previous/$now/$name is not the version replaced"
	done
	# The same version again, which rpm does not tell from an upgrade.
	becomes "$now"
	keeps ""

	upgrade
	becomes 99.0.0
	keeps "$now"
	# It passed for someone, and none after it did.
	: >"/var/lib/garam/passed/garam-desktop_${now}_1"
	upgrade
	becomes 99.1.0
	upgrade
	becomes 99.2.0
	keeps "$now 99.1.0"
	upgrade
	becomes 99.2.0
	keeps "$now 99.1.0"
}
