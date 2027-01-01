#!/usr/bin/env bash
# smoke.sh runs one Pod as a MICA microVM, from an image of the test's registry.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=versions.env
. "$here/versions.env"
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml

docker pull -q "$SMOKE_IMAGE" >/dev/null
docker tag "$SMOKE_IMAGE" registry.test:5443/test/smoke:1
docker push -q registry.test:5443/test/smoke:1 >/dev/null
image=$(docker image inspect -f '{{range .RepoDigests}}{{println .}}{{end}}' registry.test:5443/test/smoke:1 |
  grep '^registry.test:5443/test/smoke@')
kubectl run smoke --image="$image" --restart=Never \
  --overrides='{"spec":{"runtimeClassName":"mica-computer","automountServiceAccountToken":false}}' \
  --command -- sh -c 'uname -r'
kubectl wait --for=jsonpath='{.status.phase}'=Succeeded pod/smoke --timeout=240s
echo "smoke.sh: the microVM ran kernel $(kubectl logs smoke), the node runs $(uname -r)"
kubectl delete pod smoke
