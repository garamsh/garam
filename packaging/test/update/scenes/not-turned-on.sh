# shellcheck shell=sh
# A version that was brought and not pressed is run by nothing: not by
# a daemon that starts again, nor by the next sign-in.
on "first $v1; pc open; pc released $v2; pc offered $v2; test \"\$(pc versions)\" = $v2"
on "systemctl --user restart garam-bot-daemon; pc runs $v1; pc close"
in_vm 'sudo systemctl restart user@$(id -u)'
on "signed_in; pc daemon; pc open; pc runs $v1; pc offered $v2"
on 'test -z "$(ls ~/.local/share/garam/launcher/*/copies 2>/dev/null)"'
