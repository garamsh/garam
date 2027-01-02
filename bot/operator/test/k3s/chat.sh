#!/usr/bin/env bash
# chat.sh declares one Bot on claude-code as garam does, and fails unless it answers a person's message and
# runs a command one asks of it, calling its model below the model's basePath with the key the egress
# gateway puts in.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=bot.sh
. "$here/bot.sh"

# The connector takes no credential issued before its key pins began, 30s after its first start, and the
# kubelet gives a Pod a new one only some 8 minutes on. So no Bot is declared that soon after an install.
sleep 45
declare_bot claude-code

echo "chat.sh: a message"
reply=$(ask 600 "Say that you are here.")
echo "$reply"
grep -q 'fake: done' <<<"$reply"

echo "chat.sh: a command"
reply=$(ask 300 "run-command: uname -r")
echo "$reply"
grep -q 'ran: ' <<<"$reply"

seen | jq -e '.calls | length > 0 and all(.path == "/api/v1/messages" and .keyOk)' >/dev/null
echo "chat.sh: the Bot answered, ran a command, and its model was called below /api with the key"
