# shellcheck shell=sh
# From the release that people have to this tree's, in the order they
# meet it: the app of before finds the new version and says to install
# its package, since that changes the system part, and the version after
# comes by the button. Two bots work all the while. The gateway of the
# app of before ends with it.
on "first $before; sudo cp dist/release.pub.asc /usr/share/garam/packages-key.asc; pc signed-in; pc open; pc runs $before"
on "pc ask words w1 'work 240'; pc ask tools t1 'use a tool, work 240'; pc keep but-the-gateway; pc released $v1; pc looks; pc press Back"
on "pc see 'New version $v1'; pc see 'also changes garam’s system files'; pc see 'Download'"
on "package $v1; pc daemon-after $v1; pc same"
on "pc close; pc open; pc runs $v1; pc undone-none; pc gateways 1; pc same"
on "pc released $v2; pc offered $v2; pc press Update; pc runs $v2; pc gateways 1; pc same"
on "pc answered words w1 word 240; pc answered tools t1 tool 240; pc undone-none"
