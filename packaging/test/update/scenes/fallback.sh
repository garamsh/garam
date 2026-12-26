# shellcheck shell=sh
# A version that fails gives way to the one before, by the button and by
# the package manager, and both bots go on through each.
# An app that ends with the sign-in did not fail, so the person has one
# that lasts longer than a command of this scene.
on "first $v1; at_the_screen; pc signed-in; pc open; pc runs $v1"
# works <name> <seconds> [but-the-gateway]: that one ends with an app
# that the person closes.
works() { on "pc ask words $1w 'work $2'; pc ask tools $1t 'use a tool, work $2'; pc keep ${3:-}"; }
did() { on "pc same; pc answered words $1w word $2; pc answered tools $1t tool $2"; }
# again [<version>]: as if no other version had ever been here, with
# that one released.
again() {
	on "rm -f ~/fault; pc close; package $v1; systemctl --user stop garam-bot-daemon"
	on "rm -rf ~/.local/share/garam/launcher ~/.local/share/garam/versions; systemctl --user start garam-bot-daemon; pc daemon; pc released ${1:-}; pc open; pc runs $v1"
}

echo '-- by the button: no window'
works a 60
on "pc fails garam-desktop $v2 hangs; pc released $v2; pc offered $v2; pc press Update; pc tells $v2; pc runs $v1; pc undone garam-desktop $v2"
did a 60

echo '-- by the button: a migration that fails'
again "$v5"
works b 45
on "pc offered $v5; pc press Update; pc tells $v5; pc runs $v1; pc undone garam-desktop $v5"
did b 45

for how in exits hangs; do
	echo "-- by the button: the daemon $how"
	again "$v2"
	works "c$how" 120
	on "pc fails garam-bot $v2 $how; pc offered $v2; pc press Update; pc undone garam-bot $v2 180; pc daemon-after $v1"
	did "c$how" 120
done

echo '-- by the button: the daemon dies twice once it was ready, and the app'
again "$v2"
works d 90
on "pc bot late"
on "pc offered $v2; pc press Update; pc runs $v2"
# What was written once it was ready is there after it is undone.
on "pc replies late later 'word-1 word-2' 'work 2'; pc crash garam-bot; pc daemon-after $v2; pc crash garam-bot; pc daemon-after $v1; pc undone garam-bot $v2"
on "pc crash garam-desktop; pc open; pc crash garam-desktop; pc open; pc undone garam-desktop $v2; pc runs $v1; pc kept late later 'word-1 word-2'"
did d 90

echo '-- by the package: no window'
again
works e 100 but-the-gateway
on "pc fails garam-desktop $v2 hangs; pc close; package $v2; pc daemon-after $v2; garam-desktop >/dev/null 2>&1 & sleep 25; pc close KILL"
on "garam-desktop >/dev/null 2>&1 & sleep 25; pc close KILL; pc open; pc undone garam-desktop $v2"
did e 100

echo '-- by the package: a migration that fails'
again
works f 60 but-the-gateway
on "pc close; package $v5; (garam-desktop; garam-desktop) >/dev/null 2>&1 || true; pc open; pc undone garam-desktop $v5"
did f 60

for how in exits hangs; do
	echo "-- by the package: the daemon $how"
	again
	works "g$how" 120
	on "pc fails garam-bot $v2 $how; package $v2; pc undone garam-bot $v2 180; pc daemon-after $v1"
	did "g$how" 120
done

echo '-- by the package: the daemon dies twice once it was ready, and the app'
again
works h 90 but-the-gateway
on "pc close; package $v2; pc open; pc runs $v2; pc crash garam-bot; pc daemon-after $v2; pc crash garam-bot; pc daemon-after $v1"
on "pc crash garam-desktop; pc open; pc crash garam-desktop; pc open; pc runs $v1; pc undone garam-desktop $v2; pc undone garam-bot $v2"
did h 90
