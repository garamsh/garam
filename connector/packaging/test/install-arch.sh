#!/bin/sh
# Installs the Arch package given as $1 in a container that runs no
# systemd and checks what it installs, without starting the service.
# `make -C connector test-package-arch` runs it; it changes the
# machine it runs on.
set -eu

package=$1
unit=/usr/lib/systemd/system/garam-connector.service

fail() {
	echo "install test: $*" >&2
	exit 1
}

mode() {
	got=$(stat -c '%a %U:%G' "$1")
	[ "$got" = "$2" ] || fail "$1 is [$got], want [$2]"
}

pacman -U --noconfirm "$package"

for file in \
	/usr/bin/garam-connector \
	"$unit" \
	/etc/garam/connector.env \
	/etc/garam/server-root.crt \
	/usr/lib/sysusers.d/garam-connector.conf
do
	[ -e "$file" ] || fail "$file is not installed"
done

getent passwd garam-connector >/dev/null || fail "systemd-sysusers made no account garam-connector"
[ "$(id -gn garam-connector)" = garam-connector ] || fail "garam-connector's group is not garam-connector"
for group in garam-connector garam-bot-users; do
	getent group "$group" >/dev/null || fail "systemd-sysusers made no group $group"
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

systemd-analyze verify "$unit" || fail "$unit does not verify"

echo "install test: $package passed"
