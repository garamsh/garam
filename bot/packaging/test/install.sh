#!/bin/sh
# Installs the package given as $1 on a booted systemd, checks what it installs and removes it.
# `make test-packages` runs it in a disposable container; it changes the machine it runs on.
set -eu

package=$1
unit=garam-bot-daemon.service
policy=/usr/share/polkit-1/actions/sh.garam.bot.admit.policy

fail() {
	echo "install test: $*" >&2
	exit 1
}

mode() {
	got=$(stat -c '%a %U:%G' "$1")
	[ "$got" = "$2" ] || fail "$1 is [$got], want [$2]"
}

# user runs a systemctl --user command in the user manager of $1.
user() {
	who=$1
	shift
	systemctl --user --machine="$who@" "$@"
}

case $package in
*.deb) apt-get install -y -q --no-install-recommends "$package" ;;
*.rpm) dnf install -y -q --setopt=install_weak_deps=False "$package" ;;
*) fail "$package is neither a .deb nor a .rpm" ;;
esac

# The daemon is each person's own systemd --user service (ADR 0100): no account and no system unit.
# A user manager reads the runtime directory of a logged-in account, which a container has none of.
XDG_RUNTIME_DIR=$(mktemp -d) systemd-analyze --user verify "/usr/lib/systemd/user/$unit" \
	/usr/lib/systemd/user/garam-bot-runner@.service /usr/lib/systemd/user/garam-bots.slice
! getent passwd garam-bot >/dev/null || fail "the package made an account garam-bot"
[ ! -e "/usr/lib/systemd/system/$unit" ] || fail "the package installs a system unit"

# A person whose user manager runs with nobody signed in, as lingering gives it.
useradd --create-home person
useradd --create-home outsider
uid=$(id -u person)
loginctl enable-linger person
for _ in $(seq 30); do
	user person is-system-running >/dev/null 2>&1 && break
	sleep 1
done
socket=/run/user/$uid/garam-bot/api.sock
versions() {
	runuser -u "$1" -- curl -sS --max-time 5 -o /dev/null -w '%{http_code}' \
		--unix-socket "$socket" http://localhost/daemon/versions
}

user person enable --now "$unit"
for _ in $(seq 30); do
	[ -S "$socket" ] && break
	sleep 1
done
user person is-active --quiet "$unit" || { journalctl --user-unit "$unit" --no-pager; fail "$unit is not active"; }
mode "/run/user/$uid/garam-bot" "700 person:person"
mode "$socket" "600 person:person"
mode /home/person/.local/state/garam-bot "700 person:person"
code=$(versions person) || fail "the person cannot reach their own socket"
[ "$code" = 200 ] || fail "the person is answered $code"
! versions outsider >/dev/null 2>&1 || fail "another account reached the person's socket"
pid() { user person show -p MainPID --value "$unit"; }
daemon_args() { tr '\0' ' ' <"/proc/$(pid)/cmdline"; }
daemon_args | grep -q -- --sandbox-runner-unit=garam-bot-runner@.service || fail "the daemon runs its Bots' workspaces itself"
daemon_args | grep -q -- --developer-mode-file=/etc/garam-bot/developer-mode || fail "the daemon does not read the developer mode file"
! daemon_args | grep -Eq -- '--socket-group|--admit-dir' || fail "the daemon shares its socket"

# Each polkit action is one polkitd reads, bound to its own subcommand, asking for an administrator.
for action in admit developer-mode system-state; do
	pkaction --action-id "sh.garam.bot.$action" --verbose >/tmp/action || fail "polkit does not list sh.garam.bot.$action"
	grep -q "exec.path -> /usr/bin/garam-bot$" /tmp/action || fail "sh.garam.bot.$action names another program"
	grep -q "exec.argv1 -> $action$" /tmp/action || fail "sh.garam.bot.$action is not bound to its subcommand"
	grep -q "implicit active: *auth_admin$" /tmp/action || fail "sh.garam.bot.$action does not ask for an administrator"
done
# pkexec runs the command without a password only where the rule below matches the package's action,
# so its success shows that pkexec picks that action.
cat >/etc/polkit-1/rules.d/10-install-test.rules <<'RULES'
polkit.addRule(function(action, subject) {
	if (action.id.indexOf("sh.garam.bot.") == 0 && subject.user != "outsider") return polkit.Result.YES;
});
RULES
sleep 2

# Developer mode restarts the daemon of the person who asked.
before=$(pid)
runuser -u person -- pkexec garam-bot developer-mode on || fail "pkexec garam-bot developer-mode on failed"
[ -e /etc/garam-bot/developer-mode ] || fail "no developer mode file after turning it on"
user person is-active --quiet "$unit" || fail "$unit is not active after turning developer mode on"
[ "$(pid)" != "$before" ] || fail "turning developer mode on did not restart the person's daemon"
runuser -u person -- pkexec garam-bot developer-mode off || fail "pkexec garam-bot developer-mode off failed"
! runuser -u outsider -- pkexec garam-bot developer-mode on >/dev/null 2>&1 || fail "an account polkit refuses set developer mode"
! runuser -u person -- pkexec garam-bot daemon --help >/dev/null 2>&1 || fail "the actions let pkexec run another subcommand"

# An earlier release's system service state moves into the caller's own empty folder alone, and is
# left in place.
useradd --system garam-bot
install -d -m 0700 -o garam-bot /var/lib/garam-bot-daemon /var/lib/garam-bot-daemon/engines
printf '{}' >/var/lib/garam-bot-daemon/state.json
chown garam-bot /var/lib/garam-bot-daemon/state.json
useradd --create-home mover
target=/home/mover/.local/state/garam-bot
runuser -u mover -- install -d -m 0700 "$target"
! runuser -u mover -- pkexec garam-bot system-state move /home/person/.local/state/garam-bot >/dev/null 2>&1 ||
	fail "the move wrote another person's folder"
runuser -u mover -- pkexec garam-bot system-state move "$target" || fail "pkexec garam-bot system-state move failed"
mode "$target/state.json" "644 mover:mover"
mode "$target/engines" "700 mover:mover"
[ -f /var/lib/garam-bot-daemon/state.json ] || fail "the move did not leave the old state"
! runuser -u mover -- pkexec garam-bot system-state move "$target" >/dev/null 2>&1 || fail "the move filled a folder that holds files"

case $package in
*.deb) apt-get remove -y -q garam-bot-daemon ;;
*.rpm) dnf remove -y -q garam-bot-daemon ;;
esac
! user person is-active --quiet "$unit" || fail "$unit still runs after the removal"
[ ! -e /usr/bin/garam-bot ] || fail "/usr/bin/garam-bot is left after the removal"
[ ! -e /etc/garam-bot/developer-mode ] || fail "developer mode is left after the removal: a reinstall would start with no sandbox"
case $package in
*.deb) apt-get purge -y -q garam-bot-daemon ;;
esac
[ ! -e /etc/garam-bot/admit.d ] || fail "who was admitted is left after the purge or rpm removal"

echo "install test: $package passed"
