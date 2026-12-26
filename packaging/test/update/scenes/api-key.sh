# shellcheck shell=sh
# A bot that writes a long answer with an API key goes on while the app
# is replaced: by a version with the same gateway, which takes its
# keeper over, and by one with another, which starts a keeper beside it.
on "curl -sS -m 5 https://api.anthropic.com/v1/messages -d '{\"content\":\"say 1\"}' | grep -q word-1"
on "first $v1; ./dist/garam-seed keyed keyed; pc open"
bot=$(on 'pc bots')
on "pc ask $bot first 'ask the model, work 45'; pc keep; pc gateways 1; pc memory"
on "pc released $v2; pc offered $v2; pc press Update; pc runs $v2; pc same; pc gateways 1"
on "pc answered $bot first word 45; pc shorts"

on "pc ask $bot second 'ask the model, work 60'; pc keep; pc released $v3"
on "pc offered $v3; pc press Update; pc runs $v3; pc same; pc gateways 2"
on "pc answered $bot second word 60; pc shorts"
# The one before has nobody any more.
on "pc gateways 1; pc ask $bot third 'ask the model, work 3'; pc answered $bot third word 3; pc shorts"
