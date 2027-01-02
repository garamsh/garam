#!/usr/bin/env bash
# body.sh holds a running body to what bot ADR 0153 says of it: which addresses its brain and its computer
# reach, that two conversations are apart, where the key is after the brain crashed and after the model refused it, and that a key of another
# name makes the body anew. It prints the most memory each container of the body has held. It runs after change.sh, as the last script, since it changes the chart's route.
# Run as root on the node.
#
#   body.sh <helm>
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
helm=${1:?usage: body.sh <helm>}
# shellcheck source=bot.sh
. "$here/bot.sh"
# shellcheck source=engines.sh
. "$here/engines.sh"

work=$(mktemp -d)
listener=
trap '[ -z "$listener" ] || kill "$listener"; rm -r "$work"' EXIT
fail() {
  echo "body.sh: $1" >&2
  exit 1
}

moved adam a_body_is_there
kubectl -n garam-bodies wait --for=condition=Ready pods --all --timeout=300s

body_pod() { kubectl -n garam-bodies get pods -o json | jq -c '.items[] | select(.metadata.deletionTimestamp == null)'; }
brain_id() {
  body_pod | jq -r '.status.containerStatuses[] | select(.name == "brain") | .containerID | sub("^containerd://"; "")'
}
# brain_pid prints one process of the brain, which is on the node since the body's Pod is no virtual machine.
brain_pid() {
  { grep -lF "$(brain_id)" /proc/[0-9]*/cgroup 2>/dev/null || true; } | sed -n '1s|^/proc/\([0-9]*\)/.*|\1|p'
}

# peaks prints, for each container of the body's Pod, the most memory its control group has held beside its
# limit, and fails where the kernel killed one of them for memory.
peaks() {
  local name id group killed
  while read -r name id; do
    group=$(find /sys/fs/cgroup -type d -name "*$id*" | head -n 1)
    [ -n "$group" ] || fail "the container $name has no control group"
    killed=$(awk '$1 == "oom_kill" { print $2 }' "$group/memory.events")
    echo "body.sh: $name held at most $(<"$group/memory.peak") bytes of $(<"$group/memory.max"), killed $killed times"
    [ "$killed" = 0 ] || fail "the container $name was killed for memory"
  done < <(body_pod | jq -r '.status.containerStatuses[] | "\(.name) \(.containerID | sub("^containerd://"; ""))"')
}
peaks

pid=$(brain_pid)
[ -n "$pid" ] || fail "the brain has no process"
body_ip=$(body_pod | jq -r .status.podIP)
fake_ip=${fake#http://}
fake_ip=${fake_ip%:*}

echo "body.sh: what the brain reaches"
# through ADDRESS prints the status the brain's gateway socket answers a tunnel to ADDRESS with.
through() {
  timeout 30 python3 - "/proc/$pid/root/run/sandbox/gateway/gateway.sock" "$1" <<'PY'
import socket, sys
door = socket.socket(socket.AF_UNIX)
door.settimeout(20)
door.connect(sys.argv[1])
door.sendall(f"CONNECT {sys.argv[2]} HTTP/1.1\r\nHost: {sys.argv[2]}\r\n\r\n".encode())
line = door.makefile("rb").readline().split()
print(line[1].decode() if len(line) > 1 else "closed")
PY
}
status=$(through fake.peers.svc:443)
echo "body.sh: a tunnel to the model's address: $status"
[ "$status" = 200 ] || fail "the brain is not let to the model's address"
for address in fake.peers.svc:8080 "$fake_ip:443" kubernetes.default.svc:443; do
  status=$(through "$address") || status=none
  echo "body.sh: a tunnel to $address: $status"
  [ "$status" != 200 ] || fail "the brain is let to $address"
done
# Nor by the network of the body's Pod. The node reaches the fake there, so the refusal is the brain's.
curl --silent --fail --max-time 10 "http://$fake_ip:8080/seen" >/dev/null || fail "the node does not reach the fake"
if nsenter -t "$pid" -n curl --silent --max-time 10 "http://$fake_ip:8080/seen" >/dev/null; then
  fail "the brain's network reaches the fake"
fi

echo "body.sh: what the computer reaches of the body"
echo reached >"$work/index.html"
nsenter -t "$pid" -n python3 -I -m http.server 8999 --directory "$work" >/dev/null 2>&1 &
listener=$!
sleep 2
[ "$(nsenter -t "$pid" -n curl --silent --max-time 10 http://127.0.0.1:8999/)" = reached ] ||
  fail "nothing listens at the body's address"
computer=$(kubectl -n sandboxes get pods -o name)
[ "$(wc -w <<<"$computer")" -eq 1 ] || fail "not one computer runs: $computer"
# asks [HOST PORT] has the computer, whose image has node and no curl, ask for the body's address, through
# the proxy at HOST and PORT where given. It prints the status answered, or why there is none.
asks() {
  kubectl -n sandboxes exec "$computer" -- node -e '
    const http = require("http");
    const [url, host, port] = process.argv.slice(1);
    const say = (what) => { console.log(what); process.exit(0); };
    const asked = host ? { host, port, path: url } : url;
    const request = http.request(asked, (answer) => say(answer.statusCode));
    request.setTimeout(10000, () => say("timeout"));
    request.on("error", (error) => say(error.code));
    request.end();
  ' "http://$body_ip:8999/" "$@"
}
# The proxy answers the computer, which shows that the refusals are not a computer with no network.
status=$(asks 10.77.255.1 3128)
echo "body.sh: the computer asks the gateway for the body's address: $status"
[[ $status =~ ^[45][0-9][0-9]$ ]] || fail "the gateway does not refuse the computer the body's address"
status=$(asks)
echo "body.sh: the computer asks the body's address with no proxy: $status"
[[ -n $status && ! $status =~ ^[0-9]+$ ]] || fail "the computer reaches the body's address with no proxy"
kill "$listener"
listener=

echo "body.sh: two conversations in turn"
# folder_of CONVERSATION is that conversation's folder in the body's volume (bot ADR 0160 decision 5).
volume=$(find /var/lib/rancher/k3s/storage -maxdepth 1 -name '*garam-bodies*')
[ "$(wc -w <<<"$volume")" -eq 1 ] || fail "not one volume of a body: $volume"
folder_of() { echo "$volume/conversations/$(printf %s "$1" | sha256sum | cut -d' ' -f1)"; }
first=conversation-of-the-tester second=another-conversation
containers=$(body_pod | jq -c '[.status.containerStatuses[] | .containerID] | sort')
for turn in "$first ochre-lantern" "$second violet-anchor" "$first grey-harbour"; do
  read -r conversation word <<<"$turn"
  began=$SECONDS
  reply=$(ask 600 "The word is $word." "$conversation")
  echo "body.sh: $conversation answered after $((SECONDS - began))s: $reply"
  grep -q 'fake: done' <<<"$reply" || fail "the body does not answer in $conversation"
  [ "$(<"$volume/hold/current")" = "conversations/$(basename "$(folder_of "$conversation")")" ] ||
    fail "the folder of $conversation is not the open one"
  grep -rqF "$word" "$(folder_of "$conversation")" || fail "the folder of $conversation does not hold its word"
done
if grep -rqF -e ochre-lantern -e grey-harbour "$(folder_of "$second")" ||
  grep -rqF violet-anchor "$(folder_of "$first")"; then
  fail "a conversation's folder holds the word of the other"
fi
[ "$(body_pod | jq -c '[.status.containerStatuses[] | .containerID] | sort')" = "$containers" ] ||
  fail "a container of the body ended between two conversations"
pid=$(brain_pid)

echo "body.sh: the brain crashes"
before=$(brain_id)
kill -9 "$pid"
end=$((SECONDS + 300))
until [ "$(brain_id)" != "$before" ] && [ -n "$(brain_pid)" ]; do
  [ "$SECONDS" -lt "$end" ] || fail "the brain did not start again"
  sleep 3
done
kubectl -n garam-bodies wait --for=condition=Ready pods --all --timeout=300s
"$here/keyscan.sh"

echo "body.sh: the model refuses the key"
calls=$(seen | jq '.calls | length')
curl --fail --silent --request POST "$fake/refuse"
reply=$(ask 600 "Say that you are here.")
echo "body.sh: $reply"
curl --fail --silent --request DELETE "$fake/refuse"
seen | jq -e --argjson before "$calls" '.calls | length > $before' >/dev/null
"$here/keyscan.sh"
peaks

echo "body.sh: a key of another name"
head -n 1 /var/lib/k3s-test/keys | tr -d '\n' |
  kubectl -n garam-bodies create secret generic model-key-2 --from-file=key=/dev/stdin >/dev/null
old=$(body_pod | jq -r .metadata.uid)
routes=$("$helm" get values garam --namespace garam-system --output json |
  jq -c '.workspaces.agentSandbox.bodies.routes | map(.secret = "model-key-2")')
"$helm" upgrade garam "$here/../../deploy/charts/garam-connector" --namespace garam-system --reuse-values \
  --set-json "workspaces.agentSandbox.bodies.routes=$routes" --wait --timeout 5m >/dev/null
anew() {
  body_pod | jq -e --arg old "$old" \
    '.metadata.uid != $old and any(.spec.volumes[]; .secret.secretName == "model-key-2")' >/dev/null
}
end=$((SECONDS + 900))
until anew; do
  [ "$SECONDS" -lt "$end" ] || fail "the body was not made anew with the key of another name in 900s"
  # A body is made anew when no way is open, and a way opens with a turn.
  say "Say that you are here." >/dev/null
  sleep 70
done
kubectl -n garam-bodies wait --for=condition=Ready pods --all --timeout=300s
"$here/keyscan.sh"
echo "body.sh: the body was made anew, with the key in its brain alone"

reply=$(ask 600 "Say that you are still here.")
echo "body.sh: $reply"
grep -q 'fake: done' <<<"$reply" || fail "the body made anew does not answer"
peaks
