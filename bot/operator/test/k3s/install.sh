#!/usr/bin/env bash
# install.sh installs the garam-connector chart of the commit under test on the node node.sh made, with the
# reference server in garam's place, and returns once the connector has reported its cluster to it.
#
#   install.sh <images of images.sh> <helm>
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
images=${1:?usage: install.sh <images> <helm>}
helm=${2:?}
# shellcheck disable=SC1090
. "$images"
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
address=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')

echo "install.sh: the reference server"
sed "s|PEERS_IMAGE|$PEERS|" "$here/peers.yaml" | kubectl apply -f - >/dev/null
kubectl -n peers rollout status deployment/garam --timeout=180s
fixture() { kubectl -n peers exec -i deployment/garam -- cluster-connection-reference --dir /data "$@"; }

echo "install.sh: the chart"
kubectl create namespace garam-system >/dev/null
kubectl create namespace bots >/dev/null
kubectl -n peers exec deployment/garam -- cat /data/ca.pem |
  kubectl -n garam-system create configmap garam-root --from-file=ca.crt=/dev/stdin >/dev/null
minted=$(fixture mint-token)
token=$(jq -r .registrationToken <<<"$minted")
cluster=$(jq -r .cluster <<<"$minted")
[ -n "$token" ] && [ "$token" != null ] || { echo "install.sh: the reference server minted no token" >&2; exit 1; }
echo "$token" >>/var/lib/k3s-test/keys
printf '%s' "$token" |
  kubectl -n garam-system create secret generic garam-connector-registration --from-file=token=/dev/stdin >/dev/null
"$helm" install garam "$here/../../deploy/charts/garam-connector" --namespace garam-system \
  --values "$here/values.yaml" --wait --timeout 5m \
  --set "apiServer.cidr=$address/32" \
  --set "workspaces.agentSandbox.toolProxyNodes.cidr=$address/32" \
  --set "images.manager=$MANAGER" --set "images.connector=$CONNECTOR" --set "images.toolProxy=$TOOL_PROXY" \
  --set "images.runtime=$RUNTIME" --set "images.workspaceHelper=$WORKSPACEFILE" \
  --set "images.agents.claude-code=$CLAUDE_CODE"

echo "install.sh: the connector's report"
for _ in $(seq 60); do
  if report=$(fixture latest-report "$cluster") && jq -e .report <<<"$report" >/dev/null; then
    echo "install.sh: the connector reported its cluster"
    exit 0
  fi
  sleep 3
done
echo "install.sh: the connector reported nothing in 180s" >&2
exit 1
