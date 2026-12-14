#!/bin/sh
# Installs the Arch package given as $1 in a container that runs no systemd and
# checks what it installs, without starting the service. `make test-package-arch`
# runs it; it changes the machine it runs on.
set -eu

package=$1
unit=/usr/lib/systemd/system/garam-bot-daemon.service

fail() {
	echo "install test: $*" >&2
	exit 1
}

pacman -U --noconfirm "$package"

for file in \
	/usr/bin/garam-bot \
	/usr/lib/garam-bot/daemon-start \
	/usr/lib/garam-bot/claude-adapter \
	/usr/lib/garam-bot/acp-adapter \
	/usr/lib/garam-bot/docker-group \
	/usr/lib/garam-bot/containers.conf \
	"$unit" \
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

getent passwd garam-bot >/dev/null || fail "systemd-sysusers made no account garam-bot"
[ "$(id -gn garam-bot)" = garam-bot ] || fail "garam-bot's group is not garam-bot"
for group in garam-bot garam-bot-users; do
	getent group "$group" >/dev/null || fail "systemd-sysusers made no group $group"
done
# The host sandbox needs no engine, and a member of docker can act as root: no docker group, and the
# daemon in none (#2429).
! getent group docker >/dev/null || fail "the package made a docker group"
[ -z "$(getent group garam-bot-users | cut -d: -f4)" ] || fail "the package added a member to garam-bot-users"

systemd-analyze verify "$unit" || fail "$unit does not verify"
! grep -Eq '^(SupplementaryGroups=.*docker|After=.*docker)' "$unit" || fail "$unit puts the daemon in docker or after it"
pacman -Qip "$package" | grep -q bubblewrap || fail "bubblewrap is not an optional dependency"

# An install of a release before #2429 put garam-bot in docker. The upgrade takes it out; where
# daemon.env gives Bots containers, it installs the drop-in that gives the group back, which
# verifies. A docker group stands for the engine's. pacman runs post_upgrade for a reinstall of the
# same version.
dropin=/etc/systemd/system/garam-bot-daemon.service.d/containers.conf
groupadd --system docker
usermod --append --groups docker garam-bot
pacman -U --noconfirm "$package"
! id -nG garam-bot | grep -qw docker || fail "the upgrade left garam-bot in docker"
[ ! -e "$dropin" ] || fail "the upgrade installed $dropin where daemon.env gives no containers"

usermod --append --groups docker garam-bot
sed -i 's|^#DAEMON_WORKSPACE_FLAGS=|DAEMON_WORKSPACE_FLAGS=|' /etc/garam-bot/daemon.env
pacman -U --noconfirm "$package"
! id -nG garam-bot | grep -qw docker || fail "the upgrade left garam-bot in docker in /etc/group"
[ "$(cat "$dropin" 2>&1)" = "$(cat /usr/lib/garam-bot/containers.conf)" ] || fail "the upgrade did not install $dropin where daemon.env gives containers"
systemd-analyze verify "$unit" || fail "$unit does not verify with $dropin"
# daemon.env as installed again, so that the removal leaves no .pacsave.
sed -i 's|^DAEMON_WORKSPACE_FLAGS=|#DAEMON_WORKSPACE_FLAGS=|' /etc/garam-bot/daemon.env

grep -q 'id="sh.garam.bot.developer-mode"' /usr/share/polkit-1/actions/sh.garam.bot.admit.policy ||
	fail "the polkit policy holds no action sh.garam.bot.developer-mode"
grep -q -- '--sandbox-developer-mode' /usr/lib/garam-bot/daemon-start || fail "daemon-start does not add the developer mode flag"
grep -q 'id="sh.garam.bot.engine-login"' /usr/share/polkit-1/actions/sh.garam.bot.admit.policy ||
	fail "the polkit policy holds no action sh.garam.bot.engine-login"
grep -q -- '--engine-login-dir=/var/lib/garam-bot-daemon/engines' /usr/lib/garam-bot/daemon-start ||
	fail "daemon-start does not name the packaged engine login folder"
# Developer mode does not outlast the package: a reinstall starts with the sandbox on.
touch /etc/garam-bot/developer-mode
pacman -R --noconfirm garam-bot-daemon
[ ! -e /etc/garam-bot/developer-mode ] || fail "developer mode is left after the removal"
[ ! -e /usr/bin/garam-bot ] || fail "/usr/bin/garam-bot is left after the removal"
[ ! -e /etc/garam-bot ] || fail "/etc/garam-bot is left after the removal"

echo "install test: $package passed"
