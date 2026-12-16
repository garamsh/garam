#!/bin/sh
# Installs the `garam` bundle's Arch package, given as $1, in a
# container that runs no systemd and checks what it installs, without
# starting the connector's service or a person's daemon. The libraries the app links are assumed
# installed, so the check is of the package and not of Arch's copies of
# them. `make test-package-arch` runs it; it changes the machine it
# runs on.
set -eu

package=$1
desktop=/usr/share/applications/garam-desktop.desktop
connector_unit=/usr/lib/systemd/system/garam-connector.service
daemon_unit=/usr/lib/systemd/user/garam-bot-daemon.service

fail() {
	echo "install test: $*" >&2
	exit 1
}

mode() {
	got=$(stat -c '%a %U:%G' "$1")
	[ "$got" = "$2" ] || fail "$1 is [$got], want [$2]"
}

pacman -U --noconfirm \
	--assume-installed gtk4 \
	--assume-installed webkitgtk-6.0 \
	--assume-installed libsoup3 \
	--assume-installed ca-certificates \
	"$package"

for file in \
	/usr/bin/garam-desktop \
	"$desktop" \
	/usr/share/icons/hicolor/scalable/apps/garam-desktop.svg \
	/usr/bin/garam-connector \
	"$connector_unit" \
	/etc/garam/connector.env \
	/etc/garam/server-root.crt \
	/usr/lib/sysusers.d/garam-connector.conf \
	/usr/bin/garam-bot \
	/usr/lib/garam-bot/claude-adapter \
	/usr/lib/garam-bot/acp-adapter \
	"$daemon_unit" \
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

grep -qx 'Exec=garam-desktop' "$desktop" || fail "the desktop entry runs another command"
grep -qx 'Name=garam' "$desktop" || fail "the desktop entry names another app"

getent passwd garam-connector >/dev/null || fail "systemd-sysusers made no account garam-connector"
getent group garam-connector >/dev/null || fail "systemd-sysusers made no group garam-connector"
# The daemon is each person's own systemd --user service (garam-bot
# ADR 0100): no account of its own, and no docker group (#2429).
! getent passwd garam-bot >/dev/null || fail "the package made an account garam-bot"
! getent group docker >/dev/null || fail "the package made a docker group"
[ -z "$(ls -A /etc/garam-bot/admit.d)" ] || fail "post_install admitted an account"
[ ! -e /usr/lib/systemd/system/garam-bot-daemon.service ] || fail "the package installs a system unit for the daemon"

mode /usr/lib/garam-bot/claude-adapter "755 root:root"
mode /usr/lib/garam-bot/acp-adapter "755 root:root"
mode /etc/garam/connector.env "644 root:root"
grep -qx 'GARAM_CONNECTOR_SERVER_URL=https://machine.garam.sh:8443' /etc/garam/connector.env ||
	fail "connector.env names another server"
mode /etc/garam/server-root.crt "644 root:root"
grep -q 'BEGIN CERTIFICATE' /etc/garam/server-root.crt ||
	fail "the server root is not a certificate"

systemd-analyze verify "$connector_unit" || fail "$connector_unit does not verify"
systemd-analyze --user verify "$daemon_unit" || fail "$daemon_unit does not verify"
grep -qx 'WantedBy=default.target' "$daemon_unit" || fail "$daemon_unit is not a user service"
! grep -Eq '^(User|Group|SupplementaryGroups|ProtectHome)=' "$daemon_unit" ||
	fail "$daemon_unit names an account, a group or hides the home"
grep -q -- '--developer-mode-file=/etc/garam-bot/developer-mode' "$daemon_unit" ||
	fail "$daemon_unit does not read the developer mode file"
grep -q 'id="sh.garam.bot.system-state"' /usr/share/polkit-1/actions/sh.garam.bot.admit.policy ||
	fail "no polkit action moves the system service's state"

info=$(pacman -Qip "$package")
for dep in gtk4 webkitgtk-6.0 libsoup3 systemd shadow; do
	printf '%s\n' "$info" | grep -q "$dep" || fail "$dep is not a dependency"
done
for opt in bubblewrap docker polkit; do
	printf '%s\n' "$info" | grep -q "$opt" || fail "$opt is not an optional dependency"
done
for conflict in garam-desktop garam-connector garam-bot-daemon; do
	printf '%s\n' "$info" | grep -q "$conflict" || fail "$conflict is not a conflict"
done

pacman -R --noconfirm garam
for file in /usr/bin/garam-desktop /usr/bin/garam-connector /usr/bin/garam-bot; do
	[ ! -e "$file" ] || fail "$file is left after the removal"
done
[ ! -e /etc/garam-bot ] || fail "/etc/garam-bot is left after the removal"

echo "install test: $package passed"
