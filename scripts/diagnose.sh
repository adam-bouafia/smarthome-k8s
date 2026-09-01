#!/usr/bin/env bash
# Snapshot of cluster state, in the order worth reading it.

set -uo pipefail
NS="${1:-smarthome}"

echo "=== nodes ==="
kubectl get nodes -o wide

echo
echo "=== workloads in $NS ==="
kubectl -n "$NS" get pod,pvc,svc

echo
echo "=== not running ==="
kubectl -n "$NS" get pod --field-selector=status.phase!=Running 2>/dev/null

echo
echo "=== recent events, all namespaces ==="
# The highest-value and most underused command here: what the cluster has
# actually been doing lately, across everything, in order.
kubectl get events -A --sort-by=.lastTimestamp | tail -30
