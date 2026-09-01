#!/usr/bin/env bash
# Restore persistent volumes from an archive. Run on node-1.
#
#   ./restore.sh /mnt/backup/smarthome/pvc-2026-09-01.tar.gz
#
# An untested backup is a rumour. Run this deliberately at least once, on a
# day you can afford to fix things, before you need it.

set -euo pipefail

ARCHIVE="${1:?usage: restore.sh <archive.tar.gz>}"
SRC=/var/lib/rancher/k3s/storage

[[ -f "$ARCHIVE" ]] || { echo "no such archive: $ARCHIVE" >&2; exit 1; }

echo "This overwrites everything under $SRC."
read -rp "type yes to continue: " confirm
[[ "$confirm" == "yes" ]] || { echo "aborted"; exit 1; }

echo "scaling workloads down..."
kubectl -n smarthome scale deploy --all --replicas=0
sleep 5

tar xzf "$ARCHIVE" -C "$SRC"

echo "scaling back up..."
kubectl -n smarthome scale deploy --all --replicas=1

echo "restored. watch with: kubectl -n smarthome get pod -w"
