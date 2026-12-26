#!/bin/sh
# Installs the `garam` bundle's Arch package, given as $1, in a
# container that runs no systemd and checks what it installs, without
# starting a person's daemon. The libraries the app links are assumed
# installed, so the check is of the package and not of Arch's copies of
# them. `make test-package-arch` runs it; it changes the machine it
# runs on.
set -eu

package=$1
desktop=/usr/share/applications/garam-desktop.desktop
daemon_unit=/usr/lib/systemd/user/garam-bot-daemon.service
runner_unit=/usr/lib/systemd/user/garam-bot-runner@.service
slice=/usr/lib/systemd/user/garam-bots.slice

fail() {
	echo "install test: $*" >&2
	exit 1
}
. "$(dirname "$0")/previous.sh"

mode() {
	got=$(stat -c '%a %U:%G' "$1")
	[ "$got" = "$2" ] || fail "$1 is [$got], want [$2]"
}

pacman -U --noconfirm \
	--assume-installed gtk4 \
	--assume-installed webkitgtk-6.0 \
	--assume-installed libsoup3 \
	--assume-installed ca-certificates \
	--assume-installed git \
	"$package"

for file in \
	/usr/bin/garam-desktop \
	"$desktop" \
	/usr/share/icons/hicolor/scalable/apps/garam-desktop.svg \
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
	"$daemon_unit" \
	"$runner_unit" \
	"$slice" \
	/etc/garam-bot/daemon.env \
	/etc/garam-bot/declarations/workspaceclass-standard.yaml \
	/etc/garam-bot/declarations/workspaceclass-container.yaml \
	/etc/garam-bot/bindings \
	/etc/garam-bot/admit.d \
	/usr/lib/tmpfiles.d/garam-bot.conf \
	/usr/share/polkit-1/actions/sh.garam.bot.admit.policy
do
	[ -e "$file" ] || fail "$file is not installed"
done

grep -qx 'Exec=garam-desktop %u' "$desktop" || fail "the desktop entry runs another command"
grep -qx 'MimeType=x-scheme-handler/garam;' "$desktop" || fail "the desktop entry takes no garam address"
grep -qx 'Name=garam' "$desktop" || fail "the desktop entry names another app"

# What a person and the units start is the launcher, and the programs it
# runs are one version's (ADR-0395).
[ /usr/bin/garam-desktop -ef /usr/lib/garam/garam-desktop ] && fail "/usr/bin/garam-desktop is the app and not the launcher"
[ "$(sha256sum </usr/bin/garam-desktop)" = "$(sha256sum </usr/bin/garam-bot)" ] || fail "the two commands are not one launcher"
[ "$(readlink -f /usr/lib/garam/garam-launch)" = "$(readlink -f /usr/bin/garam-bot)" ] || fail "garam-launch is not the launcher"
garam-bot --help | grep -q 'garam-bot \[command\]' || fail "/usr/bin/garam-bot does not become the package's garam-bot"
/usr/lib/garam/garam-launch 2>&1 | grep -q 'settle' || fail "garam-launch does not take its own verbs"
[ "$(/usr/lib/garam/garam-install format)" = arch ] || fail "garam-install does not find the package installed"
# Root installs nothing that is not signed, and nothing where the
# administrator turned updates in the app off.
if /usr/lib/garam/garam-install install </usr/lib/garam/update.json 2>/dev/null; then fail "garam-install took what nobody signed"; fi
mkdir -p /etc/garam
echo 'in-app-updates = off' >/etc/garam/update.conf
/usr/lib/garam/garam-install install </dev/null 2>&1 | grep -q 'updates in the app are off' || fail "garam-install does not read the administrator's file"
rm -r /etc/garam

# No host connector (ADR-0331): no account, unit or setting of its own.
! getent passwd garam-connector >/dev/null || fail "the package made an account garam-connector"
! getent group garam-connector >/dev/null || fail "the package made a group garam-connector"
for file in /usr/bin/garam-connector /usr/lib/systemd/system/garam-connector.service \
	/usr/lib/sysusers.d/garam-connector.conf /etc/garam/connector.env /etc/garam/server-root.crt; do
	[ ! -e "$file" ] || fail "$file is installed"
done
# The daemon is each person's own systemd --user service (garam-bot
# ADR 0100): no account of its own, and no docker group (#2429).
! getent passwd garam-bot >/dev/null || fail "the package made an account garam-bot"
! getent group docker >/dev/null || fail "the package made a docker group"
[ -z "$(ls -A /etc/garam-bot/admit.d)" ] || fail "post_install admitted an account"
[ -L /etc/systemd/user/default.target.wants/garam-bot-daemon.service ] || fail "the daemon is not enabled for every account (ADR-0359)"
# Its filter makes openat2 fail, which the host sandbox needs (ADR-0360).
! grep -q '^RestrictSUIDSGID=' /usr/lib/systemd/user/garam-bot-daemon.service || fail "the unit restricts SUID and SGID files, which stops openat2"
[ ! -e /usr/lib/systemd/system/garam-bot-daemon.service ] || fail "the package installs a system unit for the daemon"

mode /usr/lib/garam/claude-adapter "755 root:root"
mode /usr/lib/garam/acp-adapter "755 root:root"
mode /usr/lib/garam/sluice "755 root:root"
mode /usr/lib/garam/update.json "644 root:root"
mode /usr/share/garam/packages-key.asc "644 root:root"
# The daemon trusts a browser pin by this key and only this key (ADR-0368): a public block, no secret.
head -n 1 /usr/share/garam/packages-key.asc | grep -qx -- '-----BEGIN PGP PUBLIC KEY BLOCK-----' ||
	fail "/usr/share/garam/packages-key.asc is not a public key block"

# A user manager reads the runtime directory of a logged-in account, which a container has none of.
XDG_RUNTIME_DIR=$(mktemp -d) systemd-analyze --user verify "$daemon_unit" "$runner_unit" "$slice" /usr/lib/systemd/user/garam-egress@.service || fail "a unit does not verify"
grep -q -- '--sandbox-runner-unit=garam-bot-runner@.service' "$daemon_unit" || fail "$daemon_unit runs the bots' workspaces itself"
# A runner of another version is replaced once its bot is idle, by the version built into the program (ADR-0395).
version=$(basename "$package" -x86_64.pkg.tar.zst)
grep -q "${version#garam-}" /usr/lib/garam/garam-bot || fail "the daemon does not know its version"
grep -qx 'WantedBy=default.target' "$daemon_unit" || fail "$daemon_unit is not a user service"
! grep -Eq '^(User|Group|SupplementaryGroups|ProtectHome)=' "$daemon_unit" ||
	fail "$daemon_unit names an account, a group or hides the home"
grep -q -- '--developer-mode-file=/etc/garam-bot/developer-mode' "$daemon_unit" ||
	fail "$daemon_unit does not read the developer mode file"
grep -q 'id="sh.garam.bot.system-state"' /usr/share/polkit-1/actions/sh.garam.bot.admit.policy ||
	fail "no polkit action moves the system service's state"

info=$(pacman -Qip "$package")
for dep in gtk4 webkitgtk-6.0 libsoup3 systemd; do
	printf '%s\n' "$info" | grep -q "$dep" || fail "$dep is not a dependency"
done
for opt in bubblewrap docker polkit noto-fonts-cjk gst-plugins-good gst-libav; do
	printf '%s\n' "$info" | grep -q "$opt" || fail "$opt is not an optional dependency"
done
for conflict in garam-desktop garam-connector garam-bot-daemon; do
	printf '%s\n' "$info" | grep -q "$conflict" || fail "$conflict is not a conflict"
done

# An upgrade keeps the version it replaces, for the launcher to go back
# to, and the same version again is no upgrade.
hook() { (. "$(echo /var/lib/pacman/local/garam-*/install)" && "$@"); }
hook pre_upgrade 0:0.1.0-1 0:0.1.0-1
[ ! -e /usr/lib/garam-previous ] || fail "the same version again was kept as the one before"
upgrade() { hook pre_upgrade 0:0.1.1-1 0:0.1.0-1; }
check_previous

pacman -R --noconfirm garam
[ ! -e /usr/lib/garam ] && [ ! -e /usr/lib/garam-previous ] && [ ! -e /var/lib/garam ] || fail "the removal left a version"
for file in /usr/bin/garam-desktop /usr/bin/garam-bot; do
	[ ! -e "$file" ] || fail "$file is left after the removal"
done
[ ! -e /etc/garam-bot ] || fail "/etc/garam-bot is left after the removal"
[ ! -e /etc/systemd/user/default.target.wants/garam-bot-daemon.service ] && [ ! -L /etc/systemd/user/default.target.wants/garam-bot-daemon.service ] || fail "the daemon is still enabled after the removal"

echo "install test: $package passed"
