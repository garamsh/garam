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

. "$(dirname "$0")/checks.sh"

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

check_installed deb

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
dpkg-query -W -f '${Recommends}' garam | grep -qw bubblewrap || fail "bubblewrap is not recommended"
dpkg-query -W -f '${Recommends}' garam | grep -qw fonts-noto-cjk || fail "the CJK fonts are not recommended"
dpkg-query -W -f '${Recommends}' garam | grep -qw gstreamer1.0-libav || fail "the video decoders are not recommended"

# An upgrade keeps the version it replaces, for the launcher to go back
# to, and the same version again is no upgrade.
/var/lib/dpkg/info/garam.preinst upgrade 0.1.0 0.1.0
[ ! -e /usr/lib/garam-previous ] || fail "the same version again was kept as the one before"
upgrade() { /var/lib/dpkg/info/garam.preinst upgrade 0.1.0 0.1.1; }
check_previous

# The bundle also installs where none of them is present.
dpkg -r garam
[ ! -e /usr/lib/garam ] && [ ! -e /usr/lib/garam-previous ] && [ ! -e /var/lib/garam ] || fail "the removal left a version"
[ ! -e /usr/lib/garam/bwrap ] || fail "the removal left garam's copy of bubblewrap"
[ ! -e /etc/systemd/user/default.target.wants/garam-bot-daemon.service ] && [ ! -L /etc/systemd/user/default.target.wants/garam-bot-daemon.service ] || fail "the daemon is still enabled after the removal"
# What an older package's removal would leave behind.
mkdir -p /var/lib/garam/isolation/1000
apt-get install -y -q --no-install-recommends "$bundle"
dpkg -s garam >/dev/null 2>&1 || fail "the fresh install did not take"
[ ! -e /var/lib/garam/isolation ] || fail "the fresh install kept a setting of an earlier one"
[ -L /etc/systemd/user/default.target.wants/garam-bot-daemon.service ] || fail "the fresh install did not enable the daemon"

# A purge takes the profiles away.
apt-get purge -y -q garam
for file in /etc/apparmor.d/garam-bwrap /etc/apparmor.d/garam-desktop; do
	[ ! -e "$file" ] || fail "the purge left $file"
done

echo "install test: $bundle passed"
