#!/usr/bin/env bash
# change.sh changes the Bot's engine away from adam in the middle of a run: by the administrator's mark,
# and with the model changed too and the Bot's process started again (bot ADR 0153 decisions 14 to 20). It
# runs after move.sh, which left the Bot on claude-code.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=bot.sh
. "$here/bot.sh"
# shellcheck source=engines.sh
. "$here/engines.sh"

calls() { seen | jq '.calls | length'; }
uids() { kubectl -n "$1" get pods -o json | jq -r '.items[].metadata.uid'; }

# waiting N writes a command that runs for twice N seconds. Claude Code refuses a sleep alone.
waiting() { echo "run-command: for i in \$(seq $1); do sleep 2; done"; }

# running TEXT says TEXT, which has a command run, and returns once the model was asked for it and the
# command has had time to start. It sets turn to the turn's id, and fails where the turn has a reply
# already, since what comes next would not be in the middle of a run.
running() {
  local before end=$((SECONDS + 300))
  before=$(calls)
  turn=$(say "$1")
  until [ "$(calls)" -gt "$before" ]; do
    [ "$SECONDS" -lt "$end" ] || { echo "change.sh: no call of the model for $turn" >&2; return 1; }
    sleep 2
  done
  sleep 10
  [ -z "$(replied "$turn")" ] ||
    { echo "change.sh: $turn was answered before the change: $(replied "$turn")" >&2; return 1; }
}

# answered ID prints the reply to the turn ID once there is one.
answered() {
  local end=$((SECONDS + 900))
  until [ -n "$(replied "$1")" ]; do
    [ "$SECONDS" -lt "$end" ] || { echo "change.sh: no reply to $1 in 900s" >&2; return 1; }
    sleep 3
  done
  replied "$1"
}

# marked HARNESS declares the Bot on HARNESS with the administrator's mark while a command runs, and fails
# where a Pod of the new engine is there beside one of before: every uid in old is gone by then.
marked() {
  local generation now end=$((SECONDS + 600))
  declare_bot "$1"
  until [ "$(kubectl -n bots get bot bot-one -o jsonpath='{.spec.agent.harness}')" = "$1" ]; do sleep 1; done
  generation=$(kubectl -n bots get bot bot-one -o jsonpath='{.metadata.generation}')
  kubectl -n bots annotate bot bot-one --overwrite "bot.garam.sh/change-engine-now=$generation" >/dev/null
  until "$2"; do
    [ "$SECONDS" -lt "$end" ] || { echo "change.sh: $1 is not there in 600s" >&2; return 1; }
    sleep 1
  done
  now="$(uids garam-bodies) $(uids sandboxes)"
  for uid in $old; do
    if grep -qF "$uid" <<<"$now"; then
      echo "change.sh: the new engine is there while a Pod of before is" >&2
      kubectl get pods -A >&2
      return 1
    fi
  done
  echo "change.sh: the Pods of before were gone when $1 was there"
}
claude_called() {
  seen | jq -e --argjson before "$before" '.calls[$before:] | any(.agent | startswith("claude-cli"))' >/dev/null
}

echo "change.sh: the mark to adam, in the middle of a run"
running "$(waiting 60)"
old=$(uids sandboxes)
[ -n "$old" ] || { echo "change.sh: no computer runs" >&2; exit 1; }
marked adam a_body_is_there
echo "change.sh: $(answered "$turn")"
kubectl -n garam-bodies wait --for=condition=Ready pods --all --timeout=300s

if [ "$COMPUTER_JOINS" != true ]; then
  echo "change.sh: SKIPPED: the mark from adam, and the change with the process started again"
  moved claude-code no_body_is_left
  exit 0
fi

echo "change.sh: the mark from adam, in the middle of a run"
running "$(waiting 60)"
old="$(uids garam-bodies) $(uids sandboxes)"
before=$(calls)
marked claude-code claude_called
echo "change.sh: $(answered "$turn")"

echo "change.sh: to adam again"
moved adam a_body_is_there
kubectl -n garam-bodies wait --for=condition=Ready pods --all --timeout=300s

echo "change.sh: the engine and the model changed in the middle of a run, and the process started again"
running "$(waiting 30)"
first=$turn
second=$(say "Say that you are here.")
before=$(calls)
declare_bot claude-code claude-test-2
sleep 5
[ -n "$(kubectl -n bots delete pods --all --wait=false -o name)" ] ||
  { echo "change.sh: no process of the Bot to start again" >&2; exit 1; }
reply=$(answered "$first")
echo "change.sh: $reply"
grep -q 'ran: ' <<<"$reply"
# What finished the turn is the body, with the model it was made with.
seen | jq -e --argjson before "$before" \
  '.calls[$before:][0] | (.agent | startswith("claude-cli") | not) and .model == "claude-test-1"' >/dev/null
echo "change.sh: $(answered "$second")"
moved claude-code no_body_is_left
before=$(calls)
works
seen | jq -e --argjson before "$before" '.calls[$before:] | any(.model == "claude-test-2")' >/dev/null
echo "change.sh: the old body finished its turns, and the new engine has the new model"
