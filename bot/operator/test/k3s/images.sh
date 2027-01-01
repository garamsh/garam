#!/usr/bin/env bash
# images.sh builds every image of the commit under test and the stand-ins, pushes them to the node's own
# registry, and writes each by digest to <out>, a file of NAME=<repository>:<tag>@sha256:<digest> lines.
# Nothing of garam's is pulled from a registry.
#
#   images.sh <out>
set -euo pipefail

bot=$(cd "$(dirname "$0")/../../.." && pwd)
out=${1:?usage: images.sh <out>}
: >"$out"

# build NAME DOCKERFILE builds the image NAME from bot/ and pushes it.
build() {
  local ref=registry.test:5443/$1:k3s pinned
  docker build --quiet --file "$bot/$2" --tag "$ref" "$bot" >/dev/null
  docker push --quiet "$ref" >/dev/null
  pinned=$(docker inspect --format '{{index .RepoDigests 0}}' "$ref")
  printf '%s=%s@%s\n' "$(echo "$1" | tr 'a-z-' 'A-Z_')" "$ref" "${pinned#*@}" | tee -a "$out"
}

build manager operator/Dockerfile
build connector operator/build/connector.Dockerfile
build tool-proxy operator/build/tool-proxy.Dockerfile
build runtime build/runtime.Dockerfile
build workspacefile build/workspacefile.Dockerfile
build claude-code build/claude-code.Dockerfile
build body-adapter build/body-adapter.Dockerfile
build peers operator/test/e2e/connector/peers.Dockerfile
