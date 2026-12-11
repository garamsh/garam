#!/bin/sh
# Installs the `garam` bundle's Arch package, given as $1, in a
# container that runs no systemd and checks what it installs, without
# starting either service. The libraries the app links are assumed
# installed, so the check is of the package and not of Arch's copies of
# them. `make test-package-arch` runs it; it changes the machine it
# runs on.
set -eu

package=$1
desktop=/usr/share/applications/garam-desktop.desktop
connector_unit=/usr/lib/systemd/system/garam-connector.service
daemon_unit=/usr/lib/systemd/system/garam-bot-daemon.service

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
	/usr/lib/garam-bot/daemon-start \
	/usr/lib/garam-bot/docker-group \
	/usr/lib/garam-bot/containers.conf \
	"$daemon_unit" \
	/etc/garam-bot/daemon.env \
	/etc/garam-bot/declarations/workspaceclass-standard.yaml \
	/etc/garam-bot/declarations/workspaceclass-container.yaml \
	/etc/garam-bot/bindings \
	/etc/garam-bot/admit.d \
	/usr/lib/sysusers.d/garam-bot.conf \
	/usr/lib/tmpfiles.d/garam-bot.conf \
	/usr/share/polkit-1/actions/sh.garam.bot.admit.policy
do
	[ -e "$file" ] || fail "$file is not installed"
done

grep -qx 'Exec=garam-desktop' "$desktop" || fail "the desktop entry runs another command"
grep -qx 'Name=garam' "$desktop" || fail "the desktop entry names another app"

getent passwd garam-connector >/dev/null || fail "systemd-sysusers made no account garam-connector"
getent passwd garam-bot >/dev/null || fail "systemd-sysusers made no account garam-bot"
[ "$(id -gn garam-bot)" = garam-bot ] || fail "garam-bot's group is not garam-bot"
for group in garam-connector garam-bot garam-bot-users; do
	getent group "$group" >/dev/null || fail "systemd-sysusers made no group $group"
done
id -nG garam-connector | grep -qw garam-bot-users || fail "garam-connector is not in garam-bot-users"
# The host sandbox needs no engine, and a member of docker can act as
# root: no docker group, and the daemon in none (#2429).
! getent group docker >/dev/null || fail "the package made a docker group"

# The post_install admits the connector's account: a file named by its
# uid in the daemon's admission directory.
connector_uid=$(id -u garam-connector)
[ -e "/etc/garam-bot/admit.d/$connector_uid" ] ||
	fail "post_install did not admit garam-connector"

mode /usr/lib/garam-bot/claude-adapter "755 root:root"
mode /usr/lib/garam-bot/acp-adapter "755 root:root"
mode /etc/garam/connector.env "644 root:root"
grep -qx 'GARAM_CONNECTOR_SERVER_URL=https://machine.garam.sh:8443' /etc/garam/connector.env ||
	fail "connector.env names another server"
mode /etc/garam/server-root.crt "644 root:root"
grep -q 'BEGIN CERTIFICATE' /etc/garam/server-root.crt ||
	fail "the server root is not a certificate"

systemd-analyze verify "$connector_unit" || fail "$connector_unit does not verify"
systemd-analyze verify "$daemon_unit" || fail "$daemon_unit does not verify"
! grep -Eq '^(SupplementaryGroups=.*docker|After=.*docker)' "$daemon_unit" ||
	fail "$daemon_unit puts the daemon in docker or after it"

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

# An install of a release before #2429 put garam-bot in docker. The
# upgrade takes it out; where daemon.env gives Bots containers, it
# installs the drop-in that gives the group back, which verifies. A
# docker group stands for the engine's. pacman runs post_upgrade for a
# reinstall of the same version.
dropin=/etc/systemd/system/garam-bot-daemon.service.d/containers.conf
groupadd --system docker
usermod --append --groups docker garam-bot
pacman -U --noconfirm --assume-installed gtk4 --assume-installed webkitgtk-6.0 \
	--assume-installed libsoup3 --assume-installed ca-certificates "$package"
! id -nG garam-bot | grep -qw docker || fail "the upgrade left garam-bot in docker"
[ ! -e "$dropin" ] || fail "the upgrade installed $dropin where daemon.env gives no containers"

usermod --append --groups docker garam-bot
sed -i 's|^#DAEMON_WORKSPACE_FLAGS=|DAEMON_WORKSPACE_FLAGS=|' /etc/garam-bot/daemon.env
pacman -U --noconfirm --assume-installed gtk4 --assume-installed webkitgtk-6.0 \
	--assume-installed libsoup3 --assume-installed ca-certificates "$package"
! id -nG garam-bot | grep -qw docker || fail "the upgrade left garam-bot in docker in /etc/group"
[ "$(cat "$dropin" 2>&1)" = "$(cat /usr/lib/garam-bot/containers.conf)" ] || fail "the upgrade did not install $dropin where daemon.env gives containers"
systemd-analyze verify "$daemon_unit" || fail "$daemon_unit does not verify with $dropin"
# daemon.env as installed again, so that the removal leaves no .pacsave.
sed -i 's|^DAEMON_WORKSPACE_FLAGS=|#DAEMON_WORKSPACE_FLAGS=|' /etc/garam-bot/daemon.env

pacman -R --noconfirm garam
for file in /usr/bin/garam-desktop /usr/bin/garam-connector /usr/bin/garam-bot; do
	[ ! -e "$file" ] || fail "$file is left after the removal"
done
[ ! -e /etc/garam-bot ] || fail "/etc/garam-bot is left after the removal"

echo "install test: $package passed"
