# shellcheck shell=sh
# An app that starts over a gateway that another filled empties it,
# where a secret is taken back and the keyring is locked. A program of a
# bot's that runs all the while trusts the gateway still once the app
# has put its table.
on "first $v1; pc signed-in; ./dist/garam-seed site visitor; pc open"
bot=$(on 'pc bots' | tr ' ' '\n' | grep -vx 'words\|tools')
on "pc ask $bot look 'visit the site, work 300'; pc visits ok; pc close KILL; pc visits ok"
on "./dist/garam-seed empties; pc visits-not ok; pc open; pc visits ok"
