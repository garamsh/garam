# shellcheck shell=sh
# What the launcher runs: the version that the person turned on, the
# package's where that is newer, and the package's where a file of the
# person's version is not as it was signed.
on "first $v1; pc open; pc released $v2; pc offered $v2; pc press Update; pc runs $v2"
on "pc close; systemctl --user restart garam-bot-daemon; pc open; pc runs $v2; test \"\$(pc installed)\" = $v1"
on "pc close; package $v3; pc open; pc runs $v3; test \"\$(pc installed)\" = $v3"

on "package $v1; pc close; pc open; pc runs $v1; pc offered $v2; pc press Update; pc runs $v2; pc close"
on "systemctl --user stop garam-bot-daemon; cd ~/.local/share/garam/versions/$v2; chmod u+w . garam-desktop garam-bot; echo x >>garam-desktop; echo x >>garam-bot"
on "systemctl --user start garam-bot-daemon; pc open; pc runs $v1"
