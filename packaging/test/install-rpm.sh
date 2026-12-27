#!/bin/sh
# Installs the bundle's .rpm over the three stand-in packages it
# replaces, and then fresh, in a container that runs no systemd, and
# checks what it installs. `make test-packages` runs it; it changes the
# machine it runs on. The container is unprivileged: a privileged
# container, or systemd inside one, crashed this host (sauce,
# 2026-12-08), and neither is needed to install with rpm and dnf and
# read what they wrote.
set -eu

bundle=$1
separate=/separate
DNF_NET=${DNF_NET:-}

. "$(dirname "$0")/checks.sh"

# The three separate packages, installed first.
rpm -i "$separate"/garam-desktop-*.rpm "$separate"/garam-connector-*.rpm \
	"$separate"/garam-bot-daemon-*.rpm
for pkg in garam-desktop garam-connector garam-bot-daemon; do
	rpm -q "$pkg" >/dev/null || fail "$pkg did not install"
done

# The bundle replaces them (ADR-0217): Obsoletes on rpm.
dnf install -y -q --setopt=install_weak_deps=False $DNF_NET "$bundle"
rpm -q garam >/dev/null || fail "garam did not install"
for pkg in garam-desktop garam-connector garam-bot-daemon; do
	rpm -q "$pkg" >/dev/null 2>&1 && fail "$pkg is still installed"
done

check_installed rpm

rpm -q --recommends garam | grep -qx bubblewrap || fail "bubblewrap is not recommended"
rpm -q --recommends garam | grep -qx google-noto-sans-cjk-fonts || fail "the CJK fonts are not recommended"
rpm -q --recommends garam | grep -qx gstreamer1-plugin-libav || fail "the video decoders are not recommended"

# An upgrade keeps the version it replaces, for the launcher to go back
# to. rpm tells the script of the same version again as of an upgrade.
rpm -U --replacepkgs "$bundle"
[ -d /usr/lib/garam-previous ] && [ -z "$(ls -A /usr/lib/garam-previous)" ] || fail "the same version again was kept as the one before"
rpm -q --scripts garam | sed -n '/^preinstall scriptlet/,/^postinstall scriptlet/p' | sed '1d;$d' >/tmp/pre
upgrade() { sh /tmp/pre 2; }
check_previous

# The bundle also installs where none of them is present.
rpm -e garam
[ ! -e /usr/lib/garam ] && [ ! -e /usr/lib/garam-previous ] && [ ! -e /var/lib/garam ] || fail "the removal left a version"
[ ! -e /etc/systemd/user/default.target.wants/garam-bot-daemon.service ] && [ ! -L /etc/systemd/user/default.target.wants/garam-bot-daemon.service ] || fail "the daemon is still enabled after the removal"
dnf install -y -q --setopt=install_weak_deps=False $DNF_NET "$bundle"
rpm -q garam >/dev/null || fail "the fresh install did not take"
[ -L /etc/systemd/user/default.target.wants/garam-bot-daemon.service ] || fail "the fresh install did not enable the daemon"

echo "install test: $bundle passed"
