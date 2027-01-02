#!/usr/bin/env bash
# digest.sh prints the digest the node's registry holds <repository>:<tag> by. Docker's own record names the
# digest of a released index it pushed one platform of, which the registry does not hold.
#
#   digest.sh <repository> <tag>
set -euo pipefail

curl --fail --silent --show-error --head \
  --header 'Accept: application/vnd.oci.image.index.v1+json' \
  --header 'Accept: application/vnd.oci.image.manifest.v1+json' \
  --header 'Accept: application/vnd.docker.distribution.manifest.list.v2+json' \
  --header 'Accept: application/vnd.docker.distribution.manifest.v2+json' \
  "https://registry.test:5443/v2/${1:?}/manifests/${2:?}" |
  awk 'tolower($1) == "docker-content-digest:" { sub(/\r$/, "", $2); print $2; found = 1 } END { exit !found }'
