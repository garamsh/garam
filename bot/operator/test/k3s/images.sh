#!/usr/bin/env bash
# images.sh builds every image of the commit under test and the stand-ins, pushes them to the node's own
# registry, and writes each by digest to <out>, a file of NAME=<repository>:<tag>@sha256:<digest> lines.
# Nothing of garam's is pulled from a registry. It also makes the test's CA, which the fake chat and model
# are certified by, and lays it on the released egress gateway and on Adam.
#
#   images.sh <out>
set -euo pipefail

bot=$(cd "$(dirname "$0")/../../.." && pwd)
out=${1:?usage: images.sh <out>}
: >"$out"
# One manifest for each image, with no attestation beside it.
export BUILDX_NO_DEFAULT_ATTESTATIONS=1
here=$bot/operator/test/k3s
# shellcheck source=versions.env
. "$here/versions.env"

pki=/var/lib/k3s-test/pki
mkdir -p "$pki"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 -subj /CN=k3s-test-ca \
  -addext basicConstraints=critical,CA:TRUE -keyout "$pki/ca.key" -out "$pki/ca.crt" 2>/dev/null
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 -subj /CN=fake.peers.svc \
  -addext subjectAltName=DNS:fake.peers.svc -addext basicConstraints=critical,CA:FALSE \
  -CA "$pki/ca.crt" -CAkey "$pki/ca.key" -keyout "$pki/tls.key" -out "$pki/tls.crt" 2>/dev/null

# push NAME REF pushes REF and writes it under NAME by the digest the registry took.
push() {
  local digest path=${2#*/}
  docker push --quiet "$2" >/dev/null
  digest=$("$here/digest.sh" "${path%:*}" "${path##*:}")
  printf '%s=%s@%s\n' "$(echo "$1" | tr 'a-z-' 'A-Z_')" "$2" "$digest" | tee -a "$out"
}

# build NAME DOCKERFILE [CONTEXT] builds the image NAME, from bot/ unless CONTEXT is given, and pushes it.
build() {
  local ref=registry.test:5443/$1:k3s
  docker build --quiet --file "$bot/$2" --tag "$ref" "${3:-$bot}" >/dev/null
  push "$1" "$ref"
}

# trust NAME TAG RELEASED pushes RELEASED, an image by digest, with the test's CA added to its system roots,
# and fails where anything else differs: the layers are the released ones and one more.
trust() {
  local dir ref=registry.test:5443/$1:$2 container layers='{{range .RootFS.Layers}}{{println .}}{{end}}'
  dir=$(mktemp -d)
  docker pull --quiet "$3" >/dev/null
  container=$(docker create "$3")
  docker cp --follow-link "$container:/etc/ssl/certs/ca-certificates.crt" "$dir/roots.crt"
  docker rm "$container" >/dev/null
  cat "$pki/ca.crt" >>"$dir/roots.crt"
  chmod 0644 "$dir/roots.crt"
  printf 'FROM %s\nCOPY roots.crt /etc/ssl/certs/ca-certificates.crt\n' "$3" >"$dir/Dockerfile"
  docker build --quiet --tag "$ref" "$dir" >/dev/null
  diff <(docker inspect --format "$layers" "$3" | sed '/^$/d') \
    <(docker inspect --format "$layers" "$ref" | sed '/^$/d' | head -n -1)
  echo "images.sh: $1 is $3 and one layer, its CA file"
  push "$1" "$ref"
  rm -r "$dir"
}

build manager operator/Dockerfile
build connector operator/build/connector.Dockerfile
build tool-proxy operator/build/tool-proxy.Dockerfile
build runtime build/runtime.Dockerfile
build workspacefile build/workspacefile.Dockerfile
build claude-code build/claude-code.Dockerfile
build body-adapter build/body-adapter.Dockerfile
build peers operator/test/e2e/connector/peers.Dockerfile
build fakes operator/test/k3s/fakes/Dockerfile "$here/fakes"
trust sluice "$SLUICE_RELEASE" "$SLUICE_IMAGE"
# The brain of a body ends its TLS at the model's API, which the test's CA certifies.
trust adam "$ADAM_RELEASE" "$ADAM_IMAGE"
