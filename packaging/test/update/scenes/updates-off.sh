# shellcheck shell=sh
# An administrator turned updates in the app off: it brings nothing,
# runs the package's version alone, and root's helper refuses.
on "first $v1; pc open; pc released $v2; pc offered $v2; pc press Update; pc runs $v2; pc close"
on "sudo mkdir -p /etc/garam; echo 'in-app-updates = off' | sudo tee /etc/garam/update.conf"
on "systemctl --user restart garam-bot-daemon; pc open; pc runs $v1; pc released $v2 $v3; pc close; pc open"
on "pc press Settings; pc press This computer; pc see 'This PC’s administrator manages its updates'; test ! -e ~/.local/share/garam/versions/$v3"
on "python3 handed.py dist/$v4 | sudo /usr/lib/garam/garam-install install 2>&1 | grep 'updates in the app are off'"
