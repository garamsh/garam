# shellcheck shell=sh
# A version that needs a newer system part comes as a package. The app
# says why it asks for a password, root's helper installs it, and both
# bots go on. A session that is not at the PC's own screen is told of
# the package instead.
on "first $v1; pc signed-in; pc open"
on "pc ask words w1 'work 90'; pc ask tools t1 'use a tool, work 90'; pc keep"
on "pc released $v4; pc looks; pc press Back; pc see 'New version $v4'; pc see 'Download the package and install it'; pc see Download"
on "at_the_screen; pc offered $v4; pc see 'asks for an administrator’s password'"
on 'pc give-password' &
asked=$!
sleep 3
on 'pc press Update'
wait $asked
on "pc runs $v4; pc same; test \"\$(pc installed)\" = $v4"
on 'pc answered words w1 word 90; pc answered tools t1 tool 90'
