#!/usr/bin/env bash
# Firewall and hostname preparation for a k3s node.
# Run on both machines. Both are RHEL-family (Rocky / Fedora) so the commands
# are identical.
#
#   sudo ./host-prep.sh server node-1
#   sudo ./host-prep.sh agent  utopia

set -euo pipefail

ROLE="${1:?usage: host-prep.sh <server|agent> <hostname>}"
NAME="${2:?usage: host-prep.sh <server|agent> <hostname>}"

hostnamectl set-hostname "$NAME"

if [[ "$ROLE" == "server" ]]; then
  firewall-cmd --permanent --add-port=6443/tcp    # kubernetes API
fi

firewall-cmd --permanent --add-port=10250/tcp     # kubelet
firewall-cmd --permanent --add-port=8472/udp      # container network (vxlan)

# These two are the ones everyone skips. Without them pods start and report
# healthy but cannot reach each other, and the symptom looks like broken DNS.
# 10.42.0.0/16 is the pod address range, 10.43.0.0/16 the service range.
firewall-cmd --permanent --zone=trusted --add-source=10.42.0.0/16
firewall-cmd --permanent --zone=trusted --add-source=10.43.0.0/16

firewall-cmd --reload

echo "done. active zones:"
firewall-cmd --get-active-zones
