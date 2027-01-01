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

# journal prints the end of each table of the body's core, which says why the body is not idle. What it
# holds is what this test made up.
journal() {
  local container process copy
  container=$(kubectl -n garam-bodies get pods -o json |
    jq -r '.items[0].status.containerStatuses[] | select(.name == "core") | .containerID | sub("^containerd://"; "")')
  process=$({ grep -lF "$container" /proc/[0-9]*/cgroup 2>/dev/null || true; } | sed -n '1s|^/proc/\([0-9]*\)/.*|\1|p')
  copy=$(mktemp -d)
  find "/proc/$process/root/" -xdev -name 'journal.db*' -exec cp {} "$copy/" \; 2>/dev/null || true
  if [ ! -e "$copy/journal.db" ]; then
    # The state is a volume, which is another file system.
    find "/proc/$process/root/" -name 'journal.db*' -exec cp {} "$copy/" \; 2>/dev/null || true
  fi
  python3 -I - "$copy/journal.db" <<'PY' | { grep -vF -f /var/lib/k3s-test/keys || true; }
import sqlite3, sys

db = sqlite3.connect(sys.argv[1])
for (table,) in db.execute("SELECT name FROM sqlite_master WHERE type = 'table'").fetchall():
    columns = [row[1] for row in db.execute(f'PRAGMA table_info("{table}")')]
    count = db.execute(f'SELECT count(*) FROM "{table}"').fetchone()[0]
    print(f"== {table} ({count}): {', '.join(columns)}")
    rows = db.execute(f'SELECT * FROM "{table}" ORDER BY rowid DESC LIMIT 12').fetchall()
    for row in reversed(rows):
        cells = [c.decode("utf-8", "replace") if isinstance(c, bytes) else str(c) for c in row]
        print(" | ".join(repr(c)[:700] for c in cells))
PY
  rm -r "$copy"
  echo "== the computer's processes and what it keeps of its commands"
  kubectl -n sandboxes exec "$(kubectl -n sandboxes get pods -o name | head -n 1)" -- sh -c '
    for p in /proc/[0-9]*; do printf "%s %s: " "${p#/proc/}" "$(sed -n "s/^State:.//p" "$p/status")"
      tr "\0\n" "  " <"$p/cmdline" | cut -c1-200; echo; done 2>/dev/null
    for d in "$HOME"/.adam/commands/* /workspace/.adam/commands/*; do
      [ -d "$d" ] || continue; ls -la "$d"
      for f in status pgid supervisor; do [ -e "$d/$f" ] && { printf "%s: " "$f"; cat "$d/$f"; }; done
    done
    find / -xdev -type d -name commands -path "*adam*" 2>/dev/null' || true
  echo "== the core's other files"
  find "/proc/$process/root/" -name '*.db' 2>/dev/null | head
}

echo "left.sh: to adam"
moved adam a_body_is_there
kubectl -n garam-bodies wait --for=condition=Ready pods --all --timeout=300s

# Adam waits 120s for a command and then leaves it running. This one runs for 300s.
echo "left.sh: a command that outlasts the wait"
turn=$(say "run-command: for i in \$(seq 150); do sleep 2; done")
reply=$(within 600 "$turn") || { echo "left.sh: no reply to $turn" >&2; journal; exit 1; }
echo "left.sh: $reply"
grep -q 'still running' <<<"$reply"

echo "left.sh: the next message"
next=$(say "Say that you are here.")
begun=$SECONDS
reply=$(within 240 "$next") ||
  { echo "left.sh: no reply to $next in 240s, so the turn before was not ended behind" >&2; journal; exit 1; }
echo "left.sh: $reply (after $((SECONDS - begun))s)"
grep -q 'fake: done' <<<"$reply"
if grep -qa 'seq 150' /proc/[0-9]*/cmdline 2>/dev/null; then
  echo "left.sh: the command of the turn before still runs" >&2
  exit 1
fi
echo "left.sh: the command ended with its turn, and the next message was answered"
moved claude-code no_body_is_left
