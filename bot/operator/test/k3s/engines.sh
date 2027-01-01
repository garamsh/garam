# shellcheck shell=bash
# engines.sh is what the scripts that change the Bot's engine share. Source it after bot.sh.
# shellcheck source=versions.env
. "$(dirname "${BASH_SOURCE[0]}")/versions.env"

bodies() { kubectl -n garam-bodies get pods -o name; }
a_body_is_there() { [ -n "$(bodies)" ]; }
no_body_is_left() { [ -z "$(bodies)" ]; }

# moved HARNESS TEST [MODEL] declares the Bot on HARNESS and asks it until TEST holds: the engine changes between two
# runs, and the turns before may still end on the engine before.
moved() {
  local turn end
  declare_bot "$1" "${3:-}"
  for _ in 1 2 3 4 5 6; do
    # A run counts as one after the process's last start only a minute on.
    sleep 70
    turn=$(say "Say that you are here.")
    end=$((SECONDS + 600))
    until [ -n "$(replied "$turn")" ]; do
      [ "$SECONDS" -lt "$end" ] || { echo "engines.sh: no reply to $turn in 600s" >&2; return 1; }
      # The key is put in once the body is there, as the chart's README has it.
      if [ -n "$(bodies)" ] && ! kubectl -n garam-bodies get secret model-key >/dev/null 2>&1; then
        head -n 1 /var/lib/k3s-test/keys | tr -d '\n' |
          kubectl -n garam-bodies create secret generic model-key --from-file=key=/dev/stdin >/dev/null
        echo "engines.sh: put the model's key in"
      fi
      sleep 3
    done
    echo "engines.sh: $(replied "$turn")"
    if "$2"; then
      return
    fi
  done
  echo "engines.sh: the Bot is not on $1 after six runs" >&2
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
  echo "engines.sh: $reply"
  grep -q 'ran: ' <<<"$reply"
  seen | jq -e --argjson before "$before" \
    '.calls[$before:] | length > 0 and all(.path == "/api/v1/messages" and .keyOk)' >/dev/null
  called=$(seen | jq -r --argjson before "$before" '[.calls[$before:][].agent] | unique | join(", ")')
  echo "engines.sh: the model was called by: $called"
}
