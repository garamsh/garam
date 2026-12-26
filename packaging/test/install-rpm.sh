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

fail() {
	echo "install test: $*" >&2
	exit 1
}
. "$(dirname "$0")/previous.sh"

mode() {
	got=$(stat -c '%a %U:%G' "$1")
	[ "$got" = "$2" ] || fail "$1 is [$got], want [$2]"
}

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
grep -qx 'MimeType=x-scheme-handler/garam;' /usr/share/applications/garam-desktop.desktop ||
	fail "the desktop entry takes no garam address"
# What a person and the units start is the launcher, and the programs it
# runs are one version's (ADR-0395).
[ /usr/bin/garam-desktop -ef /usr/lib/garam/garam-desktop ] && fail "/usr/bin/garam-desktop is the app and not the launcher"
[ "$(sha256sum </usr/bin/garam-desktop)" = "$(sha256sum </usr/bin/garam-bot)" ] || fail "the two commands are not one launcher"
[ "$(readlink -f /usr/lib/garam/garam-launch)" = "$(readlink -f /usr/bin/garam-bot)" ] || fail "garam-launch is not the launcher"
garam-bot --help | grep -q 'garam-bot \[command\]' || fail "/usr/bin/garam-bot does not become the package's garam-bot"
/usr/lib/garam/garam-launch 2>&1 | grep -q 'settle' || fail "garam-launch does not take its own verbs"
[ "$(/usr/lib/garam/garam-install format)" = rpm ] || fail "garam-install does not find the package installed"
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
