#!/usr/bin/env bash
# fetch.sh downloads the pinned k3s and registry into a directory, checking each file's SHA-256.
#
#   fetch.sh <dir>
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=versions.env
. "$here/versions.env"
mkdir -p "${1:?usage: fetch.sh <dir>}"
out=$(cd "$1" && pwd)

# download <url> <sha256> <file>
download() {
  curl --fail --silent --show-error --location --connect-timeout 30 --retry 7 --retry-all-errors \
    --output "$out/$3" "$1"
  echo "$2  $out/$3" | sha256sum --check --status ||
    { echo "fetch.sh: $3 has not the pinned SHA-256" >&2; exit 1; }
}

assets=https://github.com/k3s-io/k3s/releases/download/${K3S_VERSION/+/%2B}
download "$assets/k3s" "$K3S_SHA256" k3s
download "$assets/k3s-airgap-images-amd64.tar.zst" "$K3S_IMAGES_SHA256" k3s-airgap-images-amd64.tar.zst
download "https://raw.githubusercontent.com/k3s-io/k3s/$K3S_COMMIT/install.sh" "$K3S_INSTALL_SHA256" install.sh
download "https://github.com/distribution/distribution/releases/download/v$REGISTRY_VERSION/registry_${REGISTRY_VERSION}_linux_amd64.tar.gz" \
  "$REGISTRY_SHA256" registry.tar.gz
chmod 0755 "$out/k3s" "$out/install.sh"
