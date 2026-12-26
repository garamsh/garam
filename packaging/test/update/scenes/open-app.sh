# shellcheck shell=sh
# What a person had open is there after the press: the chat, and the
# words that were not sent. A bot that calls the app's own tools all the
# while has each call answered once.
on "first $v1; ./dist/garam-seed keyed keyed; pc open"
on "pc released $v2; pc offered $v2"
on "pc types 'Message to keyed' 'call the hub, work 60'; pc press Send; pc types 'Message to keyed' 'not sent yet'; pc keep"
on "pc press Update; pc runs $v2; pc holds 'Message to keyed' 'not sent yet'; pc same; pc documents 60"
# Written nowhere but in the two windows.
on "! grep -rqs 'not sent yet' ~/.local/share/garam ~/.local/state/garam ~/app.log; ! journalctl --user --no-pager | grep -q 'not sent yet'"
