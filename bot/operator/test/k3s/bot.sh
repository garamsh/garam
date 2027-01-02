# shellcheck shell=bash
# bot.sh is what the scripts that talk to the one Bot share. Source it.
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
cluster=$(cat /var/lib/k3s-test/cluster)

# declare_bot HARNESS [MODEL] declares the test's Bot on that engine, as garam does.
declare_bot() {
  jq -n --arg cluster "$cluster" --arg harness "$1" --arg model "${2:-claude-test-1}" '{cluster: $cluster, id: "decl-bot-one", object: {
      apiVersion: "bot.garam.sh/v1alpha1", kind: "Bot", metadata: {name: "bot-one", namespace: "bots"},
      spec: {
        persona: {role: "The k3s test"},
        agent: {harness: $harness, accounts: ["fake"], model: $model, paidKeys: true},
        workspaces: [{name: "main", template: {lifetime: "Bot"}}]
      }}}' |
    kubectl -n peers exec -i deployment/garam -- sh -c \
      'cat >/tmp/bot.json && cluster-connection-reference --dir /data declare /tmp/bot.json' >/dev/null
}

fake=http://$(kubectl -n peers get pod -l app=fake -o jsonpath='{.items[0].status.podIP}'):8080
seen() { curl --fail --silent "$fake/seen"; }

# say TEXT [CONVERSATION] says TEXT to the Bot, in the tester's conversation unless another is given, and
# prints the turn's id.
say() { curl --fail --silent --data-binary "$1" "$fake/say${2:+?conversation=$2}"; }

# replied ID prints the reply to that turn, and nothing while there is none.
replied() { seen | jq -c --arg id "$1" '.turns[] | select(.id == $id) | .reply // empty'; }

# ask SECONDS TEXT [CONVERSATION] says TEXT to the Bot and prints its reply, and fails where none comes in SECONDS.
ask() {
  local turn reply end=$((SECONDS + $1))
  turn=$(say "$2" "${3:-}")
  while [ "$SECONDS" -lt "$end" ]; do
    reply=$(replied "$turn")
    if [ -n "$reply" ]; then
      echo "$reply"
      return
    fi
    sleep 3
  done
  echo "bot.sh: no reply to $turn in $1s" >&2
  return 1
}
