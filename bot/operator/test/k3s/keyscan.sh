#!/usr/bin/env bash
# keyscan.sh fails where the model's key is anywhere but the Secrets made for it, the fake model, and the
# brain of the body: in an object of the API, a log, a process's environment or command line, a file of a
# body's other containers or of its volumes (bot ADR 0153). It never prints the key, and gives it to no
# command line. Run as root on the node.
set -euo pipefail

export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
work=$(mktemp -d)
trap 'rm -r "$work"' EXIT
# install.sh writes the model's key first.
head -n 1 /var/lib/k3s-test/keys >"$work/key"
has() { grep -qFf "$work/key" "$@"; }
found=0
report() {
  echo "keyscan.sh: the model's key is in $1" >&2
  found=1
}

kubectl get pods,configmaps,events,bots,egresspolicies,sandboxes,statefulsets,deployments -A -o yaml >"$work/objects"
if has "$work/objects"; then report "an object of the API"; fi

kubectl get pods -A -o json >"$work/pods"
while read -r namespace pod; do
  kubectl -n "$namespace" logs "$pod" --all-containers >"$work/log" 2>&1 || true
  if has "$work/log"; then report "the log of $namespace/$pod"; fi
  kubectl -n "$namespace" logs "$pod" --all-containers --previous >"$work/log" 2>/dev/null || true
  if has "$work/log"; then report "the log before a restart of $namespace/$pod"; fi
done < <(jq -r '.items[] | "\(.metadata.namespace) \(.metadata.name)"' "$work/pods")
journalctl --no-pager >"$work/log"
if has "$work/log"; then report "the node's journal"; fi

# The containers that hold the key: the brain, and the fake model, which the test gives it.
id() {
  jq -r --arg ns "$1" --arg name "$2" \
    '.items[] | select(.metadata.namespace == $ns) | .status.containerStatuses[]? | select(.name == $name)
      | .containerID | sub("^containerd://"; "")' "$work/pods"
}
brain=$(id garam-bodies brain)
fake=$(id peers fake)
[ -n "$brain" ] && [ -n "$fake" ] || { echo "keyscan.sh: no brain or no fake runs" >&2; exit 1; }
for process in /proc/[0-9]*; do
  if grep -qF -e "$brain" -e "$fake" "$process/cgroup" 2>/dev/null; then
    continue
  fi
  if has "$process/environ" 2>/dev/null || has "$process/cmdline" 2>/dev/null; then
    report "the environment or command line of $(cat "$process/comm")"
  fi
done

# pid prints one process of the container with that id. A process that ends during the search makes grep
# fail though it found one, and the caller checks for an empty answer.
pid() {
  { grep -lF "$1" /proc/[0-9]*/cgroup 2>/dev/null || true; } | sed -n '1s|^/proc/\([0-9]*\)/.*|\1|p'
}
files() { grep -rqFf "$work/key" --exclude-dir=proc --exclude-dir=sys --exclude-dir=dev "$@" 2>/dev/null; }
# The brain's files hold it, which shows that the search reaches a container's files.
files "/proc/$(pid "$brain")/root/" || { echo "keyscan.sh: the search found no key in the brain's files" >&2; exit 1; }
while read -r name container; do
  process=$(pid "$container")
  [ -n "$process" ] || { echo "keyscan.sh: $name has no process to look in" >&2; exit 1; }
  echo "keyscan.sh: looking in the files of $name"
  if files "/proc/$process/root/"; then report "a file of the container $name"; fi
done < <(jq -r '.items[] | select(.metadata.namespace == "garam-bodies") | .status.containerStatuses[]?
  | select(.name != "brain") | "\(.name) \(.containerID | sub("^containerd://"; ""))"' "$work/pods")
# The volumes of the bodies, but for the Secret's, which the brain alone mounts.
while read -r uid; do
  if files --exclude-dir=kubernetes.io~secret "/var/lib/kubelet/pods/$uid/volumes"; then
    report "a volume of the body's Pod"
  fi
done < <(jq -r '.items[] | select(.metadata.namespace == "garam-bodies") | .metadata.uid' "$work/pods")
for claim in /var/lib/rancher/k3s/storage/*garam-bodies*; do
  if [ -e "$claim" ] && files "$claim"; then report "a body's volume claim"; fi
done

[ "$found" -eq 0 ] || exit 1
echo "keyscan.sh: the key is in the brain alone"
