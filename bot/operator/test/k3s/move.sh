#!/usr/bin/env bash
# move.sh moves the Bot of chat.sh to adam and back, by its declaration alone. It fails unless the Bot answers
# and runs a command on each, and the model's key is in no place of the cluster but the brain, while the body
# runs (bot ADR 0153).
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=bot.sh
. "$here/bot.sh"

bodies() { kubectl -n garam-bodies get pods -o name; }
a_body_is_there() { [ -n "$(bodies)" ]; }
no_body_is_left() { [ -z "$(bodies)" ]; }

# moved HARNESS TEST declares the Bot on HARNESS and asks it until TEST holds: the engine changes between two
# runs, and the turns before may still end on the engine before.
moved() {
  local turn end
  declare_bot "$1"
  for _ in 1 2 3 4 5 6; do
    # A run counts as one after the process's last start only a minute on.
    sleep 70
    turn=$(say "Say that you are here.")
    end=$((SECONDS + 600))
    until [ -n "$(replied "$turn")" ]; do
      [ "$SECONDS" -lt "$end" ] || { echo "move.sh: no reply to $turn in 600s" >&2; return 1; }
      # The key is put in once the body is there, as the chart's README has it.
      if [ -n "$(bodies)" ] && ! kubectl -n garam-bodies get secret model-key >/dev/null 2>&1; then
        head -n 1 /var/lib/k3s-test/keys | tr -d '\n' |
          kubectl -n garam-bodies create secret generic model-key --from-file=key=/dev/stdin >/dev/null
        echo "move.sh: put the model's key in"
      fi
      sleep 3
    done
    echo "move.sh: $(replied "$turn")"
    if "$2"; then
      return
    fi
  done
  echo "move.sh: the Bot is not on $1 after six runs" >&2
  return 1
}

# works fails unless the Bot answers a message and runs a command, and prints which programs called the model
# for it.
works() {
  local before reply
  before=$(seen | jq '.calls | length')
  reply=$(ask 600 "Say that you are here.")
  grep -q 'fake: done' <<<"$reply"
  reply=$(ask 300 "run-command: uname -r")
  echo "move.sh: $reply"
  grep -q 'ran: ' <<<"$reply"
  seen | jq -e --argjson before "$before" \
    '.calls[$before:] | length > 0 and all(.path == "/api/v1/messages" and .keyOk)' >/dev/null
  called=$(seen | jq -r --argjson before "$before" '[.calls[$before:][].agent] | unique | join(", ")')
  echo "move.sh: the model was called by: $called"
}

echo "move.sh: to adam"
to_adam=$(seen | jq '.calls | length')
moved adam a_body_is_there
kubectl -n garam-bodies wait --for=condition=Ready pods --all --timeout=300s
works
if grep -q claude-cli <<<"$called"; then
  echo "move.sh: Claude Code still calls the model" >&2
  exit 1
fi
# The body's first turn too has the computer's tools: the adapter waits for the computer to join.
seen | jq -e --argjson before "$to_adam" \
  '[.calls[$before:][] | select(.agent | startswith("claude-cli") | not)] | all(.tools // [] | index("run"))' >/dev/null

echo "move.sh: where the key is"
"$here/keyscan.sh"

echo "move.sh: back to claude-code"
moved claude-code no_body_is_left
works
grep -q claude-cli <<<"$called"
echo "move.sh: the Bot moved to adam and back, and answered and ran a command on both"
