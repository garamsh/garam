# Sourced by the install tests of the bundle: what every package
# installs, and what its scripts and the launcher keep of the versions
# before (packaging/README.md). For the latter the caller has `upgrade`,
# which runs the package's preinstall as its manager does at an upgrade.

fail() {
	echo "install test: $*" >&2
	exit 1
}

mode() {
	got=$(stat -c '%a %U:%G' "$1")
	[ "$got" = "$2" ] || fail "$1 is [$got], want [$2]"
}

# check_installed checks what every package installs; $1 is the format
# garam-install has to find.
check_installed() {
	for file in \
		/usr/bin/garam-desktop \
		/usr/bin/garam-bot \
		/usr/lib/garam/claude-adapter \
		/usr/lib/garam/acp-adapter \
		/usr/lib/garam/garam-desktop \
		/usr/lib/garam/garam-bot \
		/usr/lib/garam/garam-launch \
		/usr/lib/garam/garam-install \
		/usr/share/polkit-1/actions/sh.garam.update.policy \
		/usr/lib/garam/garam-confirm \
		/usr/share/polkit-1/actions/sh.garam.remote.policy \
		/usr/lib/systemd/user/garam-egress@.service \
		/usr/lib/garam/sluice \
		/usr/lib/garam/update.json \
		/usr/share/garam/packages-key.asc \
		/etc/garam-bot/declarations/workspaceclass-container.yaml \
		/usr/lib/systemd/user/garam-bot-daemon.service \
		/usr/lib/systemd/user/garam-bot-runner@.service \
		/usr/lib/systemd/user/garam-bots.slice \
		/etc/garam-bot/daemon.env
	do
		[ -e "$file" ] || fail "$file is not installed"
	done
	# The daemon removes a deleted chat from opencode's database with it.
	command -v sqlite3 >/dev/null || fail "the package brought no sqlite3"
	# The program the password is asked for is root's alone to change.
	mode /usr/lib/garam/garam-confirm '755 root:root'
	mode /usr/share/polkit-1/actions/sh.garam.remote.policy '644 root:root'
	grep -qx 'MimeType=x-scheme-handler/garam;' /usr/share/applications/garam-desktop.desktop ||
		fail "the desktop entry takes no garam address"
	# What a person and the units start is the launcher, and the programs it
	# runs are one version's (ADR-0395).
	[ /usr/bin/garam-desktop -ef /usr/lib/garam/garam-desktop ] && fail "/usr/bin/garam-desktop is the app and not the launcher"
	[ "$(sha256sum </usr/bin/garam-desktop)" = "$(sha256sum </usr/bin/garam-bot)" ] || fail "the two commands are not one launcher"
	[ "$(readlink -f /usr/lib/garam/garam-launch)" = "$(readlink -f /usr/bin/garam-bot)" ] || fail "garam-launch is not the launcher"
	garam-bot --help | grep -q 'garam-bot \[command\]' || fail "/usr/bin/garam-bot does not become the package's garam-bot"
	/usr/lib/garam/garam-launch 2>&1 | grep -q 'settle' || fail "garam-launch does not take its own verbs"
	[ "$(/usr/lib/garam/garam-install format)" = "$1" ] || fail "garam-install does not find the package installed"
	# Root installs nothing that is not signed, and nothing where the
	# administrator turned updates in the app off.
	if /usr/lib/garam/garam-install install </usr/lib/garam/update.json 2>/dev/null; then fail "garam-install took what nobody signed"; fi
	mkdir -p /etc/garam
	echo 'in-app-updates = off' >/etc/garam/update.conf
	/usr/lib/garam/garam-install install </dev/null 2>&1 | grep -q 'updates in the app are off' || fail "garam-install does not read the administrator's file"
	rm -r /etc/garam
	# No host connector (ADR-0331): no account, unit or setting of its own.
	! getent passwd garam-connector >/dev/null || fail "the package made an account garam-connector"
	for file in /usr/bin/garam-connector /usr/lib/systemd/system/garam-connector.service \
		/usr/lib/sysusers.d/garam-connector.conf /etc/garam/connector.env /etc/garam/server-root.crt; do
		[ ! -e "$file" ] || fail "$file is installed"
	done
	# The daemon is each person's own systemd --user service (garam-bot
	# ADR 0100): the package makes no account for it and enables it for
	# every account (ADR-0359).
	[ -L /etc/systemd/user/default.target.wants/garam-bot-daemon.service ] || fail "the daemon is not enabled for every account"
	# Its filter makes openat2 fail, which the host sandbox needs (ADR-0360).
	! grep -q '^RestrictSUIDSGID=' /usr/lib/systemd/user/garam-bot-daemon.service || fail "the unit restricts SUID and SGID files, which stops openat2"
	! getent passwd garam-bot >/dev/null || fail "the package made an account garam-bot"
	mode /usr/lib/garam/claude-adapter "755 root:root"
	mode /usr/lib/garam/acp-adapter "755 root:root"
	mode /usr/lib/garam/sluice "755 root:root"
	mode /usr/lib/garam/update.json "644 root:root"
	mode /usr/share/garam/packages-key.asc "644 root:root"
	# The daemon trusts a browser pin by this key and only this key (ADR-0368): a public block, no secret.
	head -n 1 /usr/share/garam/packages-key.asc | grep -qx -- '-----BEGIN PGP PUBLIC KEY BLOCK-----' ||
		fail "/usr/share/garam/packages-key.asc is not a public key block"
	check_isolation
}

# check_isolation writes a bot's setting as pkexec has the package's
# program do, under any umask, and takes it back. It leaves one, which
# the caller's removal of the package has to delete.
check_isolation() {
	for action in isolation-off isolation-on; do
		grep -q "id=\"sh.garam.bot.$action\"" /usr/share/polkit-1/actions/sh.garam.bot.admit.policy ||
			fail "there is no polkit action for $action"
	done
	bot=0b7b5a0e-9d0f-4d5a-8f43-2a1f0c9e7d11
	entry=/var/lib/garam/isolation/1000/$bot
	(umask 077 && PKEXEC_UID=1000 garam-bot isolation-off "Ada=$bot") || fail "isolation-off failed"
	mode /var/lib/garam/isolation "755 root:root"
	mode /var/lib/garam/isolation/1000 "755 root:root"
	mode "$entry" "644 root:root"
	grep -qx '{"version":1,"isolation":"off"}' "$entry" || fail "$entry does not say off"
	PKEXEC_UID=1000 garam-bot isolation-on "Ada=$bot" || fail "isolation-on failed"
	[ ! -e "$entry" ] || fail "isolation-on left $entry"
	if garam-bot isolation-off "Ada=$bot" 2>/dev/null; then fail "isolation-off wrote for nobody"; fi
	PKEXEC_UID=1000 garam-bot isolation-off "Ada=$bot" || fail "isolation-off failed"
}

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
