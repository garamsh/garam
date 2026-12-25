#!/bin/sh
# Installs the Arch package given as $1 in a container that runs no systemd and
# checks what it installs, without starting the service. `make test-package-arch`
# runs it; it changes the machine it runs on.
set -eu

package=$1
unit=/usr/lib/systemd/user/garam-bot-daemon.service
runner=/usr/lib/systemd/user/garam-bot-runner@.service
slice=/usr/lib/systemd/user/garam-bots.slice
policy=/usr/share/polkit-1/actions/sh.garam.bot.admit.policy

fail() {
	echo "install test: $*" >&2
	exit 1
}

pacman -U --noconfirm --assume-installed git "$package"

for file in \
	/usr/bin/garam-bot \
	/usr/lib/garam-bot/claude-adapter \
	"$unit" \
	"$runner" \
	"$slice" \
	/usr/lib/tmpfiles.d/garam-bot.conf \
	"$policy"
do
	[ -e "$file" ] || fail "$file is not installed"
done

# The daemon is each person's own systemd --user service (ADR 0100): no account, no group and no
# system unit.
! getent passwd garam-bot >/dev/null || fail "the package made an account garam-bot"
! getent group garam-bot-users >/dev/null || fail "the package made a group garam-bot-users"
! getent group docker >/dev/null || fail "the package made a docker group"
[ ! -e /usr/lib/systemd/system/garam-bot-daemon.service ] || fail "the package installs a system unit"
for gone in daemon-start docker-group containers.conf; do
	[ ! -e "/usr/lib/garam-bot/$gone" ] || fail "/usr/lib/garam-bot/$gone is installed"
done

# A user manager reads the runtime directory of a logged-in account, which a container has none of.
XDG_RUNTIME_DIR=$(mktemp -d) systemd-analyze --user verify "$unit" "$runner" "$slice" || fail "a unit does not verify"
grep -qx 'WantedBy=default.target' "$unit" || fail "$unit is not a user service"
! grep -Eq '^(User|Group|SupplementaryGroups|ProtectHome)=' "$unit" || fail "$unit names an account, a group or hides the home"
grep -q -- '--developer-mode-file=/etc/garam-bot/developer-mode' "$unit" || fail "$unit does not read the developer mode file"
pacman -Qip "$package" | grep -q bubblewrap || fail "bubblewrap is not an optional dependency"

for action in developer-mode system-state; do
	grep -q "id=\"sh.garam.bot.$action\"" "$policy" || fail "the polkit policy holds no action sh.garam.bot.$action"
done
# Developer mode does not outlast the package: a reinstall starts with the sandbox on.
touch /etc/garam-bot/developer-mode
pacman -R --noconfirm garam-bot-daemon
[ ! -e /etc/garam-bot/developer-mode ] || fail "developer mode is left after the removal"
[ ! -e /usr/bin/garam-bot ] || fail "/usr/bin/garam-bot is left after the removal"
[ ! -e /etc/garam-bot ] || fail "/etc/garam-bot is left after the removal"

echo "install test: $package passed"
