# shellcheck shell=sh
# The package manager installs a newer package while both bots work and
# the app is open. The daemon follows at once, and the app as it is
# opened again: the person's quitting ends its gateway, which no bot
# uses here. Then a second one, before the bots are done.
on "first $v1; pc signed-in; pc open; pc runs $v1"
on "pc ask words w1 'work 80'; pc ask tools t1 'use a tool, work 80'; pc keep but-the-gateway"
on "package $v2; pc daemon-after $v2; pc same; pc close; pc open; pc runs $v2; pc same"
on "package $v3; pc daemon-after $v3; pc same"
on 'pc answered words w1 word 80; pc answered tools t1 tool 80'
on "pc close; pc open; pc runs $v3"
