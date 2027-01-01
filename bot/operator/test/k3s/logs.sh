#!/usr/bin/env bash
# logs.sh prints what a failed run is read from. Each value the test gave the cluster as a key is a line
# of /var/lib/k3s-test/keys, and is printed as "***".
set +e
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml

mask() {
  awk -v keys=/var/lib/k3s-test/keys '
    BEGIN { while ((getline key < keys) > 0) if (key != "") secret[key] = 1 }
    {
      for (key in secret) while ((at = index($0, key)) > 0) $0 = substr($0, 1, at - 1) "***" substr($0, at + length(key))
      print
    }'
}

{
  kubectl get nodes,pods,sandboxes -A -o wide
  kubectl describe node | tail -60
  kubectl get events -A --sort-by=.lastTimestamp | tail -150
  for ns in mica-system mica-gateway peers garam-system tool-proxy sandboxes workspaces bots garam-bodies; do
    kubectl -n "$ns" describe pods
    for pod in $(kubectl -n "$ns" get pods -o name); do
      kubectl -n "$ns" logs "$pod" --all-containers --prefix --tail=300
    done
  done
  kubectl -n bots get bots -o yaml
  kubectl get modelprovider -o yaml
  curl -s "http://$(kubectl -n peers get pod -l app=fake -o jsonpath='{.items[0].status.podIP}'):8080/seen"
  journalctl -u k3s --no-pager | grep -i 'mica\|error\|fail' | tail -100
  tail -100 /var/lib/rancher/k3s/agent/containerd/containerd.log
  dmesg -T | grep -v 'veth\|cni0' | tail -100
  df -h
  free -m
} 2>&1 | mask
