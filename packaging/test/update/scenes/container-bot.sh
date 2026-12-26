# shellcheck shell=sh
# The daemon before kept a bot's tool sockets in the folder that systemd
# removes at each restart. A bot in a container moves to the new folder
# with the update, and has its files still.
on 'case $(. /etc/os-release; echo $ID) in
	fedora) sudo dnf install -y moby-engine ;;
	arch) sudo pacman -S --noconfirm --needed docker ;;
	*) sudo apt-get install -y -qq docker.io ;;
	esac >>~/package.log 2>&1'
# An image that was never pushed has a digest in this store alone.
on 'sudo mkdir -p /etc/docker; echo "{\"features\":{\"containerd-snapshotter\":true}}" | sudo tee /etc/docker/daemon.json
	sudo systemctl restart docker; sudo docker load -i dist/images.tar; sudo usermod -aG docker tester'
in_vm 'sudo systemctl restart user@$(id -u)'
on "signed_in; package $v1; mkdir -p ~/.config/garam-bot"
on 'digest() { sudo docker image inspect --format "{{index .RepoDigests 0}}" "garam-update-test-$1:test"; }
	printf "DAEMON_WORKSPACE_FLAGS=\"--container-host=unix:///run/docker.sock --workspace-helper-image=%s --workspace-image=claude-code=%s\"\nDAEMON_EXTRA_FLAGS=--tool-socket-dir=/run/user/%s/garam-bot/tools\n" \
		"$(digest helper)" "$(digest engine)" "$(id -u)" >~/.config/garam-bot/daemon.env'
on 'systemctl --user daemon-reload; systemctl --user start garam-bot-daemon; pc daemon; pc signed-in; pc bot boxed container'
on "pc replies boxed b1 'word-1 word-2 word-3' 'work 3'"
binds() { on "sudo docker ps --quiet | xargs sudo docker inspect --format '{{range .Mounts}}{{.Source}} {{end}}' | grep -q 'garam-bot$1/'"; }
binds /tools
on "sed -i '/^DAEMON_EXTRA_FLAGS/d' ~/.config/garam-bot/daemon.env; package $v2; pc daemon-after $v2"
on "pc replies boxed b2 'lines: 3' 'look back'; pc replies boxed b3 'word-1 word-2' 'work 2'; pc replies boxed b4 'lines: 5' 'look back'"
binds -tools
