#!/bin/sh
# Installs the bundle's .deb over the three stand-in packages it
# replaces, and then fresh, in a container that runs no systemd, and
# checks what it installs. `make test-packages` runs it; it changes the
# machine it runs on. The container is unprivileged: a privileged
# container, or systemd inside one, crashed this host (sauce,
# 2026-12-08), and neither is needed to install with dpkg and apt and
# read what they wrote.
set -eu

bundle=$1
separate=/separate

fail() {
	echo "install test: $*" >&2
	exit 1
}

kept() {
	for name in garam-desktop garam-bot claude-adapter acp-adapter sluice update.json; do
		[ "/usr/lib/garam-previous/$name" -ef "/usr/lib/garam/$name" ] || fail "/usr/lib/garam-previous/$name is not the version replaced"
	done
}
mode() {
	got=$(stat -c '%a %U:%G' "$1")
	[ "$got" = "$2" ] || fail "$1 is [$got], want [$2]"
}

export DEBIAN_FRONTEND=noninteractive
apt-get update -q

# The three separate packages, installed first.
dpkg -i "$separate"/garam-desktop_*.deb "$separate"/garam-connector_*.deb \
	"$separate"/garam-bot-daemon_*.deb
for pkg in garam-desktop garam-connector garam-bot-daemon; do
	dpkg -s "$pkg" >/dev/null 2>&1 || fail "$pkg did not install"
done

# The bundle replaces them (ADR-0217): Replaces and Conflicts on deb.
apt-get install -y -q --no-install-recommends "$bundle"
dpkg -s garam >/dev/null 2>&1 || fail "garam did not install"
for pkg in garam-desktop garam-connector garam-bot-daemon; do
	dpkg -s "$pkg" >/dev/null 2>&1 && fail "$pkg is still installed"
done

for file in \
	/usr/bin/garam-desktop \
	/usr/bin/garam-bot \
	/usr/lib/garam/claude-adapter \
	/usr/lib/garam/acp-adapter \
	/usr/lib/garam/garam-desktop \
	/usr/lib/garam/garam-bot \
	/usr/lib/garam/garam-launch \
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
grep -qx 'MimeType=x-scheme-handler/garam;' /usr/share/applications/garam-desktop.desktop ||
	fail "the desktop entry takes no garam address"
# What a person and the units start is the launcher, and the programs it
# runs are one version's (ADR-0395).
[ /usr/bin/garam-desktop -ef /usr/lib/garam/garam-desktop ] && fail "/usr/bin/garam-desktop is the app and not the launcher"
[ "$(sha256sum </usr/bin/garam-desktop)" = "$(sha256sum </usr/bin/garam-bot)" ] || fail "the two commands are not one launcher"
[ "$(readlink -f /usr/lib/garam/garam-launch)" = "$(readlink -f /usr/bin/garam-bot)" ] || fail "garam-launch is not the launcher"
garam-bot --help | grep -q 'garam-bot \[command\]' || fail "/usr/bin/garam-bot does not become the package's garam-bot"
/usr/lib/garam/garam-launch 2>&1 | grep -q 'settle' || fail "garam-launch does not take its own verbs"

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
# The profile that lets bubblewrap make a user namespace under Ubuntu's AppArmor.
mode /etc/apparmor.d/garam-bwrap "644 root:root"
grep -q '^  userns,$' /etc/apparmor.d/garam-bwrap || fail "the AppArmor profile does not allow userns"
# It is attached to garam's own copy, never to /usr/bin/bwrap (ADR-0361).
grep -q '^profile garam-bwrap /usr/lib/garam/bwrap ' /etc/apparmor.d/garam-bwrap || fail "the AppArmor profile is not attached to garam's copy of bubblewrap"
grep -q -- '--sandbox-bwrap=/usr/lib/garam/bwrap' /usr/lib/systemd/user/garam-bot-daemon.service.d/bwrap.conf || fail "the daemon is not told to run garam's copy of bubblewrap"
# The app's own, which lets its WebKitGTK sandbox start (ADR-0384).
mode /etc/apparmor.d/garam-desktop "644 root:root"
grep -q '^  userns,$' /etc/apparmor.d/garam-desktop || fail "the app's AppArmor profile does not allow userns"
grep -q '^profile garam-desktop /usr/bin/garam-desktop flags=(unconfined) {$' /etc/apparmor.d/garam-desktop ||
	fail "the app's AppArmor profile is not attached to the app, or confines it"
mode /usr/lib/garam/claude-adapter "755 root:root"
mode /usr/lib/garam/acp-adapter "755 root:root"
mode /usr/lib/garam/sluice "755 root:root"
mode /usr/lib/garam/update.json "644 root:root"
mode /usr/share/garam/packages-key.asc "644 root:root"
# The daemon trusts a browser pin by this key and only this key (ADR-0368): a public block, no secret.
head -n 1 /usr/share/garam/packages-key.asc | grep -qx -- '-----BEGIN PGP PUBLIC KEY BLOCK-----' ||
	fail "/usr/share/garam/packages-key.asc is not a public key block"
dpkg-query -W -f '${Recommends}' garam | grep -qw bubblewrap || fail "bubblewrap is not recommended"
dpkg-query -W -f '${Recommends}' garam | grep -qw fonts-noto-cjk || fail "the CJK fonts are not recommended"
dpkg-query -W -f '${Recommends}' garam | grep -qw gstreamer1.0-libav || fail "the video decoders are not recommended"

# An upgrade keeps the version it replaces, for the launcher to go back
# to, and the same version again is no upgrade.
/var/lib/dpkg/info/garam.preinst upgrade 0.1.0 0.1.0
[ ! -e /usr/lib/garam-previous ] || fail "the same version again was kept as the one before"
for _ in 1 2; do
	/var/lib/dpkg/info/garam.preinst upgrade 0.1.0 0.1.1
	kept
done

# The bundle also installs where none of them is present.
dpkg -r garam
[ ! -e /usr/lib/garam ] && [ ! -e /usr/lib/garam-previous ] || fail "the removal left a version"
[ ! -e /usr/lib/garam/bwrap ] || fail "the removal left garam's copy of bubblewrap"
[ ! -e /etc/systemd/user/default.target.wants/garam-bot-daemon.service ] && [ ! -L /etc/systemd/user/default.target.wants/garam-bot-daemon.service ] || fail "the daemon is still enabled after the removal"
apt-get install -y -q --no-install-recommends "$bundle"
dpkg -s garam >/dev/null 2>&1 || fail "the fresh install did not take"
[ -L /etc/systemd/user/default.target.wants/garam-bot-daemon.service ] || fail "the fresh install did not enable the daemon"

# A purge takes the profiles away.
apt-get purge -y -q garam
for file in /etc/apparmor.d/garam-bwrap /etc/apparmor.d/garam-desktop; do
	[ ! -e "$file" ] || fail "the purge left $file"
done

echo "install test: $bundle passed"
