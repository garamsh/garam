# shellcheck shell=sh
# A bot reaches no version, no state of the launcher, no copy of data
# and no socket of a gateway's, while two generations of it run.
on "first $v1; ./dist/garam-seed keyed keyed; pc signed-in; pc open"
bot=$(on 'pc bots' | tr ' ' '\n' | grep -v '^words$\|^tools$')
on "pc reaches-nothing words; pc ask $bot first 'ask the model, work 60'; pc released $v3; pc offered $v3; pc press Update; pc runs $v3"
on "pc gateways 2; pc reaches-nothing words; pc reaches-nothing tools; pc answered $bot first word 60"
