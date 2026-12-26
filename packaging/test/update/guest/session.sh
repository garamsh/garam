# The person's session, for each command of a scene: a screen of its
# own, a keyring that is open, and the releases of the test.
XDG_RUNTIME_DIR=/run/user/$(id -u)
DBUS_SESSION_BUS_ADDRESS=unix:path=$XDG_RUNTIME_DIR/bus
DISPLAY=:9
LANG=C.UTF-8
GARAM_RELEASES_URL=http://127.0.0.1:8098
export XDG_RUNTIME_DIR DBUS_SESSION_BUS_ADDRESS DISPLAY LANG GARAM_RELEASES_URL

pc() { python3 ~/kit/pc.py "$@"; }

# as_unit <name> <command>...: starts it once in the background.
as_unit() {
	name=$1
	shift
	systemctl --user is-active --quiet "$name" ||
		systemd-run --user --quiet --collect --setenv=DISPLAY=:9 --unit "$name" "$@"
}

# signed_in starts what a session has of itself.
signed_in() {
	as_unit screen Xvfb :9 -screen 0 1280x900x24
	as_unit releases python3 -m http.server --bind 127.0.0.1 --directory "$HOME/kit/dist" 8098
	until test -S /tmp/.X11-unix/X9; do sleep 0.2; done
	as_unit windows openbox
	systemctl --user import-environment DISPLAY LANG GARAM_RELEASES_URL
	pgrep -u "$(id -u)" -x gnome-keyring-d >/dev/null ||
		printf garam | setsid gnome-keyring-daemon --daemonize --unlock --components=secrets >/dev/null
}

# at_the_screen [<x11|wayland>]: signs the person in at the PC's own
# screen, for as long as the VM runs. The session is a graphical one,
# which counts for the person before one over ssh.
at_the_screen() {
	sudo sed -i "1i session optional pam_systemd.so type=${1:-x11} class=user" /etc/pam.d/login
	sudo mkdir -p /etc/systemd/system/getty@tty1.service.d
	printf '[Service]\nExecStart=\nExecStart=-/sbin/agetty --autologin tester --noclear tty1 linux\n' |
		sudo tee /etc/systemd/system/getty@tty1.service.d/tester.conf >/dev/null
	sudo systemctl daemon-reload
	sudo systemctl restart getty@tty1
	for _ in $(seq 30); do
		at=$(loginctl show-user tester --property Display --value)
		test "$(loginctl show-session "$at" --property Seat --value)" = seat0 && return 0
		sleep 1
	done
	loginctl list-sessions >&2
	return 1
}

# on_wayland <labwc|cosmic-comp>: that compositor has the PC's screen,
# and the mouse and the keyboard are the kernel's (hands.py). labwc puts
# a window in the screen's corner. at_the_screen wayland goes before.
on_wayland() {
	sudo modprobe uinput
	sudo chmod 0666 /dev/uinput
	mkdir -p ~/.config/labwc
	cat >~/.config/labwc/rc.xml <<-'EOF'
		<labwc_config><windowRules>
		<windowRule identifier="*" serverDecoration="no">
		<action name="ResizeTo" width="1100" height="700"/><action name="MoveTo" x="0" y="0"/>
		</windowRule>
		</windowRules></labwc_config>
	EOF
	unset DISPLAY
	while pkill -x 'labwc|cosmic-comp'; do sleep 0.5; done
	rm -f "$XDG_RUNTIME_DIR"/wayland-*
	as_unit "$1" env -u DISPLAY -u WAYLAND_DISPLAY WLR_RENDERER=pixman COSMIC_BACKEND=kms "$1"
	until WAYLAND_DISPLAY=$(cd "$XDG_RUNTIME_DIR" && ls -d wayland-? 2>/dev/null); do sleep 0.2; done
	export WAYLAND_DISPLAY
}

# package <version>: installs that version's package as the system does.
package() {
	. /etc/os-release
	at=$HOME/kit/dist/$1
	case $ID in
	ubuntu | debian) sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends --allow-downgrades "$at/garam_$1_amd64.deb" ;;
	fedora)
		if rpm -q garam >/dev/null; then
			sudo dnf upgrade -y "$at/garam-$1.x86_64.rpm" && test "$(pc installed)" = "$1" ||
				sudo dnf downgrade -y "$at/garam-$1.x86_64.rpm"
		else
			sudo dnf install -y "$at/garam-$1.x86_64.rpm"
		fi
		;;
	arch) sudo pacman -U --noconfirm "$at/garam-$1-x86_64.pkg.tar.zst" ;;
	esac >>"$HOME/package.log" 2>&1 || {
		tail -n 5 "$HOME/package.log" >&2
		return 1
	}
	test "$(pc installed)" = "$1"
	echo "installed: $1"
}

# first <version>: signs in, and installs garam for the first time. The
# daemon starts at the sign-in after that, which a scene does not wait
# for.
first() {
	signed_in
	package "$1"
	systemctl --user daemon-reload
	systemctl --user start garam-bot-daemon
	pc daemon
}

# publish <version>: has garam's repository of this distribution hold
# that version, as a PC that takes its updates from there knows it.
publish() {
	. /etc/os-release
	at=$HOME/kit/dist
	case $ID in
	ubuntu | debian)
		mkdir -p "$at/apt"
		cp "$at/$1"/*.deb "$at/apt/"
		(cd "$at/apt" && dpkg-scanpackages --multiversion . >Packages 2>/dev/null)
		echo "deb [trusted=yes] $GARAM_RELEASES_URL/apt ./" | sudo tee /etc/apt/sources.list.d/garam.list >/dev/null
		;;
	fedora)
		mkdir -p "$at/rpm/x86_64"
		cp "$at/$1"/*.rpm "$at/rpm/x86_64/"
		createrepo_c --quiet "$at/rpm/x86_64"
		printf '[garam]\nname=garam\nbaseurl=%s/rpm/x86_64\ngpgcheck=0\nmetadata_expire=0\n' "$GARAM_RELEASES_URL" |
			sudo tee /etc/yum.repos.d/garam.repo >/dev/null
		;;
	arch)
		mkdir -p "$at/arch/x86_64"
		cp "$at/$1"/*.zst "$at/arch/x86_64/"
		repo-add --quiet "$at/arch/x86_64/garam.db.tar.gz" "$at/arch/x86_64"/*"$1"*.zst
		grep -q '^\[garam\]' /etc/pacman.conf ||
			printf '[garam]\nSigLevel = Never\nServer = %s/arch/x86_64\n' "$GARAM_RELEASES_URL" | sudo tee -a /etc/pacman.conf >/dev/null
		;;
	esac
}

# system_update updates garam as the system's own update does.
system_update() {
	. /etc/os-release
	case $ID in
	ubuntu | debian)
		sudo apt-get update -qq
		sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends garam
		;;
	fedora) if rpm -q garam >/dev/null; then sudo dnf upgrade -y garam; else sudo dnf install -y garam; fi ;;
	arch) sudo pacman -Sy --noconfirm garam ;;
	esac >>"$HOME/package.log" 2>&1
}

# unpackage takes the package away as the system does.
unpackage() {
	. /etc/os-release
	case $ID in
	ubuntu | debian) sudo apt-get remove -y -qq garam ;;
	fedora) sudo dnf remove -y garam ;;
	arch) sudo pacman -R --noconfirm garam ;;
	esac >>"$HOME/package.log" 2>&1
}
