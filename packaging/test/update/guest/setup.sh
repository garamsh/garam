#!/bin/sh
# Run once as root in a new VM: what garam depends on, so that a scene
# installs its package alone, what reads and presses the app's window,
# and the stand-ins of the engine and the model.
set -eu
cd "$(dirname "$0")"
. /etc/os-release

case $ID in
ubuntu | debian)
	export DEBIAN_FRONTEND=noninteractive
	apt-get update -qq
	apt-get install -y -qq --no-install-recommends \
		systemd git ca-certificates libgtk-4-1 libwebkitgtk-6.0-4 libsoup-3.0-0 desktop-file-utils sqlite3 bubblewrap \
		pkexec polkitd dbus-user-session xvfb openbox xdotool at-spi2-core python3-gi gir1.2-atspi-2.0 gnome-keyring curl openssl iproute2 dpkg-dev gpg gpg-agent
	systemctl disable --now unattended-upgrades.service apt-daily.timer apt-daily-upgrade.timer 2>/dev/null || true
	usermod -aG sudo tester
	;;
fedora)
	dnf install -y --setopt=install_weak_deps=False \
		systemd git-core ca-certificates gtk4 webkitgtk6.0 libsoup3 desktop-file-utils sqlite bubblewrap \
		polkit xorg-x11-server-Xvfb openbox xdotool at-spi2-core python3-gobject /usr/lib64/girepository-1.0/DBus-1.0.typelib gnome-keyring curl openssl iproute createrepo_c
	usermod -aG wheel tester
	;;
arch)
	pacman -Syu --noconfirm --needed \
		systemd git ca-certificates gtk4 webkitgtk-6.0 libsoup3 sqlite bubblewrap \
		polkit xorg-server-xvfb openbox xdotool labwc cosmic-comp at-spi2-core python-gobject gnome-keyring curl openssl iproute2
	usermod -aG wheel tester
	;;
esac
# What the polkit dialog is given.
echo tester:garam | chpasswd

# The model answers at the address of its provider's name, from a
# network of its own: the gateway sends nothing to the PC itself.
mkdir -p /opt/model
install -m 0644 standin.py /opt/model/
(
	cd /opt/model
	umask 077
	openssl req -x509 -newkey rsa:2048 -nodes -days 3650 -subj '/CN=update test' -keyout ca.key -out ca.pem
	openssl req -newkey rsa:2048 -nodes -subj '/CN=api.anthropic.com' -keyout key.pem -out request.pem
	echo 'subjectAltName=DNS:api.anthropic.com' >names
	openssl x509 -req -in request.pem -CA ca.pem -CAkey ca.key -CAcreateserial -days 3650 -extfile names -out cert.pem
	chmod 0644 ca.pem
)
case $ID in
ubuntu | debian)
	cp /opt/model/ca.pem /usr/local/share/ca-certificates/update-test.crt
	update-ca-certificates
	;;
*) trust anchor /opt/model/ca.pem ;;
esac
# A bot reaches public addresses alone, so the stand-in has one, which
# goes nowhere while the stand-in is not there.
echo '11.9.0.2 api.anthropic.com' >>/etc/hosts
cat >/etc/systemd/system/model.service <<'EOF'
[Service]
ExecStartPre=-/usr/bin/env ip netns add model
ExecStartPre=-/usr/bin/env ip link add model0 type veth peer name model1 netns model
ExecStartPre=/usr/bin/env ip route replace blackhole 11.9.0.0/24 metric 9000
ExecStartPre=/usr/bin/env ip addr replace 11.9.0.1/24 dev model0
ExecStartPre=/usr/bin/env ip link set model0 up
ExecStartPre=/usr/bin/env ip -n model addr replace 11.9.0.2/24 dev model1
ExecStartPre=/usr/bin/env ip -n model link set model1 up
ExecStart=/usr/bin/env ip netns exec model python3 -u /opt/model/standin.py
[Install]
WantedBy=multi-user.target
EOF
# It begins with the next start, which may be of another kernel.
systemctl enable model.service
echo 'the VM is set up'
