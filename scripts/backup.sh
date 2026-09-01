#!/usr/bin/env bash
# Archive every persistent volume. Run on node-1.
#
# The manifests live in git and need no backup - that is the point of writing
# them down. What this protects is the Home Assistant database and the Zigbee
# network key. The network key cannot be regenerated: lose it and every device
# must be physically re-paired by hand.

set -euo pipefail

DEST="${BACKUP_DEST:-/mnt/backup/smarthome}"
SRC=/var/lib/rancher/k3s/storage
STAMP=$(date +%F)
KEEP_DAYS=30

mkdir -p "$DEST"
tar czf "$DEST/pvc-$STAMP.tar.gz" -C "$SRC" .
find "$DEST" -name 'pvc-*.tar.gz' -mtime "+$KEEP_DAYS" -delete

echo "wrote $DEST/pvc-$STAMP.tar.gz"
ls -lh "$DEST"
