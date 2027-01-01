#!/usr/bin/env bash
# node.sh makes this machine a k3s node that runs MICA, with a registry on it for the images the test
# builds. It changes the whole machine and takes nothing back, so it runs only on one that is thrown
# away afterwards, as root.
#
#   node.sh <downloads of fetch.sh> <checkout of garamsh/mica at MICA_COMMIT> <helm>
#
# The steps follow garamsh/mica's docs/operations/kubernetes-node.md and e2e/kubernetes.
set -euo pipefail

if [ "${K3S_TEST_DISPOSABLE_MACHINE:-}" != 1 ]; then
  echo "node.sh: this installs a Kubernetes node and takes nothing back; set K3S_TEST_DISPOSABLE_MACHINE=1 on a machine that is thrown away" >&2
  exit 1
fi
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=versions.env
. "$here/versions.env"
downloads=${1:?usage: node.sh <downloads> <mica checkout> <helm>}
mica=${2:?}
helm=${3:?}
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
node=$(hostname | tr '[:upper:]' '[:lower:]')
registry=registry.test:5443

echo "node.sh: Docker on containerd's image store"
# registry.garam.sh answers its root 200 with a Basic challenge, which Docker's own store takes to ask for
# a login. containerd's store pulls as containerd does, with none.
mkdir -p /etc/docker
[ -s /etc/docker/daemon.json ] || echo '{}' >/etc/docker/daemon.json
jq '.features["containerd-snapshotter"] = true' /etc/docker/daemon.json >/etc/docker/daemon.json.new
mv /etc/docker/daemon.json.new /etc/docker/daemon.json
systemctl restart docker

echo "node.sh: the registry"
run=/run/k3s-test-registry
mkdir -p "$run" /var/lib/k3s-test/registry
tar -xzf "$downloads/registry.tar.gz" -C /usr/local/bin --no-same-owner registry
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 -subj /CN=registry.test \
  -addext subjectAltName=DNS:registry.test -keyout "$run/tls.key" -out "$run/tls.crt" 2>/dev/null
install -m 0644 "$run/tls.crt" /usr/local/share/ca-certificates/k3s-test-registry.crt
update-ca-certificates >/dev/null
install -D -m 0644 "$run/tls.crt" "/etc/docker/certs.d/$registry/ca.crt"
echo '127.0.0.1 registry.test' >>/etc/hosts
cat >"$run/config.yml" <<EOF
version: 0.1
storage:
  filesystem:
    rootdirectory: /var/lib/k3s-test/registry
http:
  addr: 127.0.0.1:5443
  tls:
    certificate: $run/tls.crt
    key: $run/tls.key
EOF
systemd-run --quiet --unit=k3s-test-registry --setenv=OTEL_TRACES_EXPORTER=none \
  /usr/local/bin/registry serve "$run/config.yml"
curl --fail --silent --show-error --retry 30 --retry-delay 1 --retry-connrefused "https://$registry/v2/" >/dev/null

# start_k3s starts k3s and returns once the node is Ready. k3s has died while starting, so it is
# started again, three times in all.
start_k3s() {
  local start
  for start in 1 2 3; do
    if systemctl restart k3s &&
      timeout 180 sh -c "until kubectl wait --for=condition=Ready node/$node --timeout=10s; do sleep 1; done" >/dev/null 2>&1; then
      return
    fi
    echo "node.sh: k3s did not come up (start $start of 3)"
    journalctl -u k3s --no-pager -n 40
  done
  return 1
}

echo "node.sh: k3s"
install -m 0755 "$downloads/k3s" /usr/local/bin/k3s
install -D -m 0644 "$downloads/k3s-airgap-images-amd64.tar.zst" /var/lib/rancher/k3s/agent/images/k3s-airgap-images-amd64.tar.zst
INSTALL_K3S_SKIP_DOWNLOAD=true INSTALL_K3S_SKIP_START=true INSTALL_K3S_SYMLINK=force "$downloads/install.sh" server \
  --write-kubeconfig-mode 0644 --disable traefik,servicelb,metrics-server,local-storage
start_k3s

echo "node.sh: MICA's containerd shim"
(cd "$mica/shim" && CGO_ENABLED=0 go build -trimpath -buildvcs=false \
  -ldflags="-X github.com/garamsh/mica/lib/release.version=$MICA_VERSION" \
  -o /usr/bin/containerd-shim-mica-v2 ./cmd/containerd-shim-mica-v2)
for f in mica-light.json mica-computer.json; do
  install -D -m 0644 "$mica/packaging/talos/rootfs/usr/local/share/mica/shim/$f" "/usr/share/mica-node/shim/$f"
done
install -D -m 0644 "$mica/packaging/containerd/k3s-config-v3.toml.tmpl" \
  /var/lib/rancher/k3s/agent/etc/containerd/config-v3.toml.tmpl
start_k3s
printf 'tun\nvhost_vsock\nnf_tables\n' >/etc/modules-load.d/mica.conf
modprobe -a tun vhost_vsock nf_tables
kubectl label node "$node" mica.garam.sh/node=true

echo "node.sh: MICA's state directory, an ext4 with fs-verity"
mkdir -p /var/lib/mica
truncate -s 40G /var/lib/k3s-test/state.img
mkfs.ext4 -q -O verity /var/lib/k3s-test/state.img
# Direct I/O, or a suspended VM's writes are cached twice and the kernel kills the VM (mica#1416).
dev=$(losetup --find --show --direct-io=on /var/lib/k3s-test/state.img)
[ "$(losetup --noheadings --output DIO "$dev" | tr -d ' ')" = 1 ]
mount "$dev" /var/lib/mica
cp /usr/local/share/ca-certificates/k3s-test-registry.crt /var/lib/mica/registry-ca.crt

echo "node.sh: MICA $MICA_VERSION"
"$helm" pull "$MICA_CHART" --version "$MICA_CHART_VERSION" --destination "$run" 2>&1 | tee "$run/pull.log"
grep -qF "Digest: $MICA_CHART_DIGEST" "$run/pull.log" ||
  { echo "node.sh: the chart has not the pinned digest" >&2; exit 1; }
"$helm" install mica "$run"/mica-*.tgz --namespace mica-system --create-namespace \
  --values "$here/mica-values.yaml" \
  --set "node.image.repository=$MICA_NODE_REPOSITORY" --set "node.image.tag=$MICA_NODE_TAG" \
  --set "controller.image.repository=$MICA_CONTROLLER_REPOSITORY" --set "controller.image.tag=$MICA_CONTROLLER_TAG"
kubectl -n mica-system rollout status daemonset/mica-node --timeout=300s
kubectl -n mica-system wait --for=condition=Available deployment --all --timeout=300s
timeout 180 sh -c "until kubectl wait --for=condition=mica.garam.sh/NodeReady node/$node --timeout=60s; do sleep 1; done"
echo "node.sh: the node runs MICA"
