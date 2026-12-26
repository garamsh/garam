#!/bin/sh
# Registers the apt repository as the download page says, with file
# addresses, installs from it, takes the next releases by a system
# upgrade and installs an earlier one again. /first and /last are the
# storage after publish.sh's first and last releases. Changes the
# machine it runs on.
set -eu

export DEBIAN_FRONTEND=noninteractive
rm -rf /etc/apt/sources.list /etc/apt/sources.list.d/*
ln -s /first /repo
mkdir -p /etc/apt/keyrings
cp /first/signing-key.asc /etc/apt/keyrings/garam.asc
echo 'deb [signed-by=/etc/apt/keyrings/garam.asc arch=amd64] file:///repo/garam/apt stable main' \
	>/etc/apt/sources.list.d/garam.list
installed() {
	test "$(dpkg-query -W -f '${Version}' garam)" = "$1" || {
		echo "install test: apt has $(dpkg-query -W -f '${Version}' garam), want $1" >&2
		exit 1
	}
}
apt-get update -q --error-on=any
apt-get install -y -q garam
installed '0.1.0~dev.1'

ln -sfn /last /repo
apt-get update -q --error-on=any
apt-get upgrade -y -q
installed '0.1.0~rc.1'

apt-get install -y -q --allow-downgrades 'garam=0:0.1.0~dev.1'
installed '0.1.0~dev.1'
echo 'repositories test: apt passed'
