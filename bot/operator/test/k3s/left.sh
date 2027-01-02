#!/usr/bin/env bash
# left.sh fails unless a command that Adam left running ends with its turn, and the next message still
# reaches the model (bot ADR 0153 decision 12). Run as root on the node, with the Bot on claude-code.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=bot.sh
. "$here/bot.sh"
# shellcheck source=engines.sh
. "$here/engines.sh"

# within SECONDS ID prints the reply to the turn ID once there is one.
within() {
  local end=$((SECONDS + $1))
  until [ -n "$(replied "$2")" ]; do
    [ "$SECONDS" -lt "$end" ] || return 1
    sleep 3
  done
  replied "$2"
}

echo "left.sh: to adam"
moved adam a_body_is_there
kubectl -n garam-bodies wait --for=condition=Ready pods --all --timeout=300s

# Adam waits 120s for a command and then leaves it running. This one runs for 300s.
echo "left.sh: a command that outlasts the wait"
turn=$(say "run-command: for i in \$(seq 150); do sleep 2; done")
reply=$(within 600 "$turn") || { echo "left.sh: no reply to $turn" >&2; exit 1; }
echo "left.sh: $reply"
grep -q 'still running' <<<"$reply"

echo "left.sh: the next message"
next=$(say "Say that you are here.")
begun=$SECONDS
reply=$(within 240 "$next") ||
  { echo "left.sh: no reply to $next in 240s, so the turn before was not ended behind" >&2; exit 1; }
echo "left.sh: $reply (after $((SECONDS - begun))s)"
grep -q 'fake: done' <<<"$reply"
if grep -qa 'seq 150' /proc/[0-9]*/cmdline 2>/dev/null; then
  echo "left.sh: the command of the turn before still runs" >&2
  exit 1
fi
echo "left.sh: the command ended with its turn, and the next message was answered"
moved claude-code no_body_is_left
