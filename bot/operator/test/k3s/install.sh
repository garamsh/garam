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

echo "install.sh: the node API's certificate, and the egress gateway let to it and to verify by the test's CA"
pki=/var/lib/k3s-test/pki
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 -subj /CN=mica-node \
  -addext "subjectAltName=IP:$address" -addext basicConstraints=critical,CA:FALSE \
  -CA "$pki/ca.crt" -CAkey "$pki/ca.key" -keyout "$pki/node.key" -out "$pki/node.crt" 2>/dev/null
kubectl -n mica-system create secret tls mica-node-api-tls --cert="$pki/node.crt" --key="$pki/node.key" >/dev/null
kubectl -n mica-gateway create configmap test-ca --from-file=ca.crt="$pki/ca.crt" >/dev/null
# The tool proxy's roots are the connector's to write, into its token broker's ConfigMap; the gateway
# refuses the proxy until they are there.
cas=$(jq -cn --arg node "$address:7443" '[
  {hosts: [$node, "fake.peers.svc:443"], configMap: "test-ca", key: "ca.crt"},
  {hosts: ["garam-tool-proxy.tool-proxy.svc:443"], configMap: "garam-token-broker", key: "tool-proxy-ca.crt"}]')
"$helm" upgrade mica /run/k3s-test-registry/mica-*.tgz --namespace mica-system --reuse-values --wait --timeout 5m \
  --set node.nodeAPI.tlsSecretName=mica-node-api-tls \
  --set "node.egressInternal={fake.peers.svc:443,garam-tool-proxy.tool-proxy.svc:443,$address:7443}" \
  --set-json "gateway.destinationCAs=$cas" >/dev/null
kubectl -n mica-system rollout status daemonset/mica-node --timeout=300s
kubectl -n mica-gateway rollout status daemonset/sluice --timeout=300s

echo "install.sh: the stand-ins"
key=$(openssl rand -hex 24)
echo "$key" >>/var/lib/k3s-test/keys
kubectl create namespace peers >/dev/null
for namespace in peers mica-gateway; do
  printf '%s' "$key" | kubectl -n "$namespace" create secret generic model-key --from-file=key=/dev/stdin >/dev/null
done
kubectl -n peers create secret tls fake-tls --cert="$pki/tls.crt" --key="$pki/tls.key" >/dev/null
sed -e "s|PEERS_IMAGE|$PEERS|" -e "s|FAKES_IMAGE|$FAKES|" "$here/peers.yaml" | kubectl apply -f - >/dev/null
kubectl -n peers rollout status deployment/garam --timeout=180s
kubectl -n peers rollout status deployment/fake --timeout=180s
kubectl apply -f "$here/model.yaml" >/dev/null
kubectl wait --for=condition=Ready modelprovider/fake --timeout=180s
fixture() { kubectl -n peers exec -i deployment/garam -- cluster-connection-reference --dir /data "$@"; }

echo "install.sh: the chart"
kubectl create namespace garam-system >/dev/null
kubectl create namespace bots >/dev/null
{
  kubectl -n peers exec deployment/garam -- cat /data/ca.pem
  cat "$pki/ca.crt"
} | kubectl -n garam-system create configmap garam-root --from-file=ca.crt=/dev/stdin >/dev/null
minted=$(fixture mint-token)
token=$(jq -r .registrationToken <<<"$minted")
cluster=$(jq -r .cluster <<<"$minted")
[ -n "$token" ] && [ "$token" != null ] || { echo "install.sh: the reference server minted no token" >&2; exit 1; }
echo "$token" >>/var/lib/k3s-test/keys
printf '%s' "$token" |
  kubectl -n garam-system create secret generic garam-connector-registration --from-file=token=/dev/stdin >/dev/null
kubectl -n garam-system create configmap node-roots --from-file=ca.crt="$pki/ca.crt" >/dev/null
"$helm" install garam "$here/../../deploy/charts/garam-connector" --namespace garam-system \
  --values "$here/values.yaml" --wait --timeout 5m \
  --set "apiServer.cidr=$address/32" \
  --set "workspaces.agentSandbox.toolProxyNodes.cidr=$address/32" \
  --set "images.manager=$MANAGER" --set "images.connector=$CONNECTOR" --set "images.toolProxy=$TOOL_PROXY" \
  --set "images.runtime=$RUNTIME" --set "images.workspaceHelper=$WORKSPACEFILE" \
  --set "images.agents.claude-code=$CLAUDE_CODE" \
  --set "images.agents.adam=$CLAUDE_CODE" \
  --set "images.adam=$ADAM" --set "images.bodyAdapter=$BODY_ADAPTER" \
  --set "workspaces.agentSandbox.nodeAPI.cidr=$address/32" \
  --set-json "connector.tokenBroker.senders=[{\"namespace\":\"mica-gateway\",\"serviceAccount\":\"sluice\",\"cidr\":\"$address/32\"}]" \
  --set "connector.tokenBroker.caNamespaces={mica-gateway}" \
  --set connector.garamMachine.url=https://fake.peers.svc:443 \
  --set connector.garamMachine.origin=https://fake.peers.svc:443
echo "$cluster" >/var/lib/k3s-test/cluster

echo "install.sh: the egress gateway asks the connector for the tokens"
broker() { kubectl -n mica-gateway get configmap garam-token-broker -o "jsonpath={.data.$1}"; }
"$helm" upgrade mica /run/k3s-test-registry/mica-*.tgz --namespace mica-system --reuse-values --wait --timeout 5m \
  --set "tokenBroker.address=$(broker token-broker)" --set "tokenBroker.audience=$(broker audience)" \
  --set tokenBroker.ca.configMap=garam-token-broker >/dev/null
kubectl -n mica-gateway rollout status daemonset/sluice --timeout=300s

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
