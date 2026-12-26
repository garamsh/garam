# shellcheck shell=sh
# Two people on one PC. One updates in the app, which changes nothing of
# the other's, and a package changes both.
other() { in_vm "sudo -iu other sh -c 'set -e; cd ~/kit; . ./session.sh; $*'" </dev/null; }
in_vm 'sudo useradd -m -s /bin/bash other && sudo loginctl enable-linger other && sudo cp -r ~/kit ~other/ && sudo chown -R other: ~other/kit'
on "first $v1; pc signed-in; pc open"
other 'systemctl --user daemon-reload; systemctl --user start garam-bot-daemon; pc daemon; pc signed-in; pc ask words w1 "work 100"; pc keep'
on "pc released $v2; pc offered $v2; pc press Update; pc runs $v2"
other "pc same; pc daemon-after $v1; test ! -e ~/.local/share/garam/versions"
on "package $v3; pc daemon-after $v3"
other "pc daemon-after $v3; pc same; pc answered words w1 word 100"
