# smarthome-k8s

**Read online:** [adam-bouafia.github.io/smarthome-k8s](https://adam-bouafia.github.io/smarthome-k8s/)

A self-hosted home automation system on a two-machine Kubernetes cluster, plus
a custom Kubernetes operator that manages it as a single resource.

No cloud services, no vendor accounts. Everything runs on hardware I own, on my
own network. If the internet goes down, the lights still work.

---

## Two tracks

**Track 1 — run the stack.** Plain manifests in `manifests/`, applied with
`kubectl`. This is the working system.

**Track 2 — build the operator.** A custom resource type and controller in
`operator/`, so the whole house becomes one Kubernetes object. This is the
learning project, and it's optional — track 1 works without it.

Do track 1 first. An operator automates operational knowledge; building it
before you've operated the thing means encoding guesses instead of facts.

---

## The stack

| Component | Role |
|---|---|
| **k3s** | Two-node Kubernetes cluster |
| **Mosquitto** | MQTT broker — the message bus everything talks through |
| **Home Assistant** | State, automations, web UI |
| **Zigbee2MQTT** | Bridges a Zigbee USB radio onto MQTT |
| **kube-prometheus-stack** | Metrics and dashboards |

Nothing talks directly to anything else. Devices publish to topics, consumers
subscribe. Any component can be replaced without the others noticing.

## The hardware

| | node-1 | node-2 |
|---|---|---|
| OS | Rocky Linux, headless | Fedora |
| Cluster role | server (control plane) | agent |
| Expectation | always on, never touched | daily driver, rebooted freely |
| Runs | Mosquitto, Home Assistant, Zigbee2MQTT | Prometheus, Grafana |
| Holds | all persistent volumes, the USB radio | nothing critical |

Both wired, both on DHCP reservations. The roles are not interchangeable —
node-1's entire job is to be boring.

---

## Layout

```
manifests/   applied in numeric order
scripts/     host prep, backup, restore, diagnostics
operator/    custom resource type and controller (drop-ins, see below)
docs/        why, how, and the phase-by-phase build
```

## Deploy

```bash
kubectl apply -f manifests/00-namespace.yaml
kubectl apply -f manifests/10-mosquitto-config.yaml
kubectl apply -f manifests/11-mosquitto.yaml
kubectl apply -f manifests/20-homeassistant.yaml
# 30-zigbee2mqtt.yaml needs a USB coordinator — see docs/04-hardware.md
```

Full rebuild from bare metal: install Rocky, install k3s, restore the volume
archive with `scripts/restore.sh`, then `kubectl apply -f manifests/`.

## Scripts

| | |
|---|---|
| `host-prep.sh` | Hostname and firewall rules. Run on both machines. |
| `backup.sh` | Archive every persistent volume. Run on node-1. |
| `restore.sh` | Restore from an archive. Run it once deliberately before you need it. |
| `diagnose.sh` | Cluster state snapshot, in the order worth reading it. |

---

## Docs

| | |
|---|---|
| [`01-architecture.md`](docs/01-architecture.md) | What this is, why it's built this way, how the pieces interact, and the honest trade-offs against Home Assistant OS and Docker Compose |
| [`02-build-guide.md`](docs/02-build-guide.md) | Seven phases from bare metal, with checkpoints and failure tables |
| [`03-operator.md`](docs/03-operator.md) | The custom controller: what an operator is, why build one, and phase 1 end to end |
| [`04-hardware.md`](docs/04-hardware.md) | What a Zigbee coordinator is, whether it's needed, and the Wi-Fi alternative |

---

## A note on the operator sources

The files under `operator/` are **drop-ins for a kubebuilder scaffold, not a
standalone Go module.** There's no `go.mod`, no `main.go`, no generated
deep-copy code, and they will not compile on their own. kubebuilder produces a
large amount of boilerplate that would only be noise here; these two files are
where the actual design decisions live.

See [`docs/03-operator.md`](docs/03-operator.md) for how to scaffold the
project and drop them in.

---

## Notes

- Broker auth is currently anonymous. Fine on a trusted LAN, nothing else.
  Adding passwords means adding a Secret — use Sealed Secrets or SOPS rather
  than committing one.
- Image tags should be pinned per-component once each is stable. `:latest`
  turns an unrelated reboot into an unplanned upgrade.
- Known gotchas are collected at the end of `02-build-guide.md`. Most of them
  cost someone an evening at some point.
# smarthome-k8s
