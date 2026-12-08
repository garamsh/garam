#!/bin/sh
# Installs the package given as $1 on a booted systemd, checks what it
# installs and removes it. `make -C connector test-packages` runs it in
# a disposable container; it changes the machine it runs on. The daemon
# is not installed, and no registration exists, so nothing is sent to
# garam.
set -eu

package=$1
unit=garam-connector.service
state=/var/lib/garam-connector

fail() {
	echo "install test: $*" >&2
	exit 1
}

mode() {
	got=$(stat -c '%a %U:%G' "$1")
	[ "$got" = "$2" ] || fail "$1 is [$got], want [$2]"
}

case $package in
*.deb) apt-get install -y -q --no-install-recommends "$package" ;;
*.rpm) dnf install -y -q --setopt=install_weak_deps=False "$package" ;;
*) fail "$package is neither a .deb nor a .rpm" ;;
esac

systemd-analyze verify "/usr/lib/systemd/system/$unit"
getent passwd garam-connector >/dev/null || fail "no account garam-connector"
for group in garam-connector garam-bot-users; do
	getent group "$group" >/dev/null || fail "no group $group"
done
id -nG garam-connector | grep -qw garam-bot-users || fail "garam-connector is not in garam-bot-users"
getent group garam-bot-users | cut -d: -f4 | tr ',' '\n' | grep -qx garam-connector ||
	fail "the daemon's start would not read garam-connector as a member of garam-bot-users"
mode /etc/garam/connector.env "644 root:root"
grep -qx 'GARAM_CONNECTOR_SERVER_URL=https://machine.garam.sh:8443' /etc/garam/connector.env ||
	fail "connector.env names another server"
mode /etc/garam/server-root.crt "644 root:root"
grep -q 'BEGIN CERTIFICATE' /etc/garam/server-root.crt ||
	fail "the server root is not a certificate"

systemctl enable --now "$unit"
# Longer than a failed start takes to show.
sleep 5
systemctl is-active --quiet "$unit" || { journalctl -u "$unit" --no-pager; fail "$unit is not active"; }
[ "$(systemctl show -p NRestarts --value "$unit")" = 0 ] || fail "$unit restarted"
journalctl -u "$unit" --no-pager | grep -q 'host connector started' || fail "the connector did not start"
mode "$state" "700 garam-connector:garam-connector"

case $package in
*.deb) apt-get remove -y -q garam-connector ;;
*.rpm) dnf remove -y -q garam-connector ;;
esac
! systemctl is-active --quiet "$unit" || fail "$unit still runs after the removal"
[ ! -e /usr/bin/garam-connector ] || fail "/usr/bin/garam-connector is left after the removal"

echo "install test: $package passed"
