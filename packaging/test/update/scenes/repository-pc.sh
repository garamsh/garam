# shellcheck shell=sh
# A PC that takes garam from its repository, where the button and the
# system's update bring a version in turn.
on "signed_in; publish $v1; system_update; test \"\$(pc installed)\" = $v1"
on "systemctl --user daemon-reload; systemctl --user start garam-bot-daemon; pc daemon; pc signed-in; pc open"
on "pc ask words w1 'work 150'; pc ask tools t1 'use a tool, work 150'; pc keep but-the-gateway"
on "pc released $v2; pc offered $v2; pc press Update; pc runs $v2; pc same; test \"\$(pc installed)\" = $v1"
on "publish $v3; system_update; pc daemon-after $v3; pc same; pc close; pc open; pc runs $v3"
on "pc released $v6; pc offered $v6; pc press Update; pc runs $v6; pc same; test \"\$(pc installed)\" = $v3"
on 'pc answered words w1 word 150; pc answered tools t1 tool 150'
