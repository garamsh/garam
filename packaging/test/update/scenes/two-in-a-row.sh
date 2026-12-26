# shellcheck shell=sh
# Two updates in the app, one after the other, within one task.
on "first $v1; pc signed-in; pc open; pc released $v2; pc offered $v2"
on "pc ask words w1 'work 150'; pc ask tools t1 'use a tool, work 150'; pc keep"
on "pc press Update; pc runs $v2; pc same; pc keep but-the-gateway"
# The second brings another gateway, and no bot uses the one before.
on "pc released $v3; pc close; pc open; pc offered $v3; pc press Update; pc runs $v3; pc same"
on 'pc answered words w1 word 150; pc answered tools t1 tool 150'
