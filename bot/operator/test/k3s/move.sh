#!/usr/bin/env bash
# move.sh moves the Bot of chat.sh to adam and back, by its declaration alone. It fails unless the Bot answers
# and runs a command on each, and the model's key is in no place of the cluster but the brain, while the body
# runs (bot ADR 0153).
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=bot.sh
. "$here/bot.sh"
# shellcheck source=engines.sh
. "$here/engines.sh"

# A body whose Pod waits says why, and the declaration taken back works on the engine before. The body's
# Pod waits here for the Secret of its route, which is not made yet.
body_ready() {
  kubectl -n bots get bot bot-one -o json |
    jq -r '.status.conditions[]? | select(.type == "bot.garam.sh/BodyReady") | "\(.status) \(.message // "")"'
}
echo "move.sh: to adam, with no key"
declare_bot adam
said=
for _ in 1 2 3 4 5 6; do
  # A run counts as one after the process's last start only a minute on.
  sleep 70
  say "Say that you are here." >/dev/null
  end=$((SECONDS + 180))
  while [ "$SECONDS" -lt "$end" ]; do
    said=$(body_ready)
    if [ -n "$(bodies)" ] && [[ $said == "False "?* ]]; then
      break 2
    fi
    sleep 3
  done
done
[[ $said == "False "?* ]] || { echo "move.sh: the Bot's status does not say why its body waits: $said" >&2; exit 1; }
echo "move.sh: the body waits: ${said#False }"
kubectl -n garam-bodies get pods
echo "move.sh: the declaration is taken back"
moved claude-code no_body_is_left
works
grep -q claude-cli <<<"$called"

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
seen | jq -c --argjson before "$to_adam" \
  '[.calls[$before:][] | select(.agent | startswith("claude-cli") | not) | .tools] | first' |
  sed 's/^/move.sh: the tools of the first call on adam: /'
seen | jq -e --argjson before "$to_adam" \
  '[.calls[$before:][] | select(.agent | startswith("claude-cli") | not)] | length > 0 and all(.tools // [] | index("run"))' >/dev/null

echo "move.sh: where the key is"
"$here/keyscan.sh"

echo "move.sh: back to claude-code"
moved claude-code no_body_is_left
works
grep -q claude-cli <<<"$called"
echo "move.sh: the Bot moved to adam and back"
