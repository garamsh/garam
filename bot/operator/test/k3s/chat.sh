#!/usr/bin/env bash
# chat.sh declares one Bot on claude-code as garam does, and fails unless it answers a person's message and
# runs a command one asks of it, calling its model below the model's basePath with the key the egress
# gateway puts in.
set -euo pipefail

export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
cluster=$(cat /var/lib/k3s-test/cluster)

# The connector takes no credential issued before its key pins began, 30s after its first start, and the
# kubelet gives a Pod a new one only some 8 minutes on. So no Bot is declared that soon after an install.
sleep 45

jq -n --arg cluster "$cluster" '{cluster: $cluster, id: "decl-bot-one", object: {
    apiVersion: "bot.garam.sh/v1alpha1", kind: "Bot", metadata: {name: "bot-one", namespace: "bots"},
    spec: {
      persona: {role: "The k3s test"},
      agent: {harness: "claude-code", accounts: ["fake"], model: "claude-test-1", paidKeys: true},
      workspaces: [{name: "main", template: {lifetime: "Bot"}}]
    }}}' |
  kubectl -n peers exec -i deployment/garam -- sh -c \
    'cat >/tmp/bot.json && cluster-connection-reference --dir /data declare /tmp/bot.json' >/dev/null

fake=http://$(kubectl -n peers get pod -l app=fake -o jsonpath='{.items[0].status.podIP}'):8080
seen() { curl --fail --silent "$fake/seen"; }

# ask SECONDS TEXT says TEXT to the Bot and prints its reply, and fails where none comes in SECONDS.
ask() {
  local turn reply end=$((SECONDS + $1))
  turn=$(curl --fail --silent --data-binary "$2" "$fake/say")
  while [ "$SECONDS" -lt "$end" ]; do
    reply=$(seen | jq -c --arg id "$turn" '.turns[] | select(.id == $id) | .reply // empty')
    if [ -n "$reply" ]; then
      echo "$reply"
      return
    fi
    sleep 3
  done
  echo "chat.sh: no reply to $turn in $1s" >&2
  return 1
}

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
