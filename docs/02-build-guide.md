# Build guide

Seven phases. Do them in order and stop at each checkpoint. Phases 0–3 need no
smart home hardware at all, so you can start today whether or not the Zigbee
dongle has arrived.

## Phase 0 — install Rocky on node-1

1. Download the Rocky Linux 10 minimal ISO and write it to a USB stick with
   Ventoy, same as you've done before.
2. Install with **Minimal Install**. No desktop — this machine is headless.
3. Set a hostname of `node-1` during install.
4. Enable the SSH server (it's on by default in minimal) and create your user.
5. After first boot, copy your key over from utopia so you never type a
   password again:

```bash
ssh-copy-id adam@192.168.178.20
```

6. Update and reboot:

```bash
sudo dnf update -y && sudo reboot
```

**Checkpoint:** you can `ssh node-1` from utopia with no password, and the
machine survives a reboot without you touching it. Unplug the monitor now.

## Phase 1 — prepare both hosts

### Hostnames

```bash
sudo hostnamectl set-hostname node-1     # on the Rocky box
sudo hostnamectl set-hostname utopia     # on Fedora
```

### Firewall

Identical commands on both, because both are RHEL-family. On **node-1**:

```bash
sudo firewall-cmd --permanent --add-port=6443/tcp      # kubernetes API
sudo firewall-cmd --permanent --add-port=10250/tcp     # kubelet
sudo firewall-cmd --permanent --add-port=8472/udp      # container network
sudo firewall-cmd --permanent --zone=trusted --add-source=10.42.0.0/16
sudo firewall-cmd --permanent --zone=trusted --add-source=10.43.0.0/16
sudo firewall-cmd --reload
```

On **utopia**, the same minus the `6443` line.

The two `--zone=trusted` lines are the ones everyone skips, and skipping them
produces the most confusing failure in this whole project: pods start perfectly,
report healthy, and cannot reach each other. `10.42.0.0/16` is the address range
containers get, `10.43.0.0/16` is the range internal service addresses get.
Without these rules the firewall silently drops traffic between them and the
symptom presents as a DNS problem.

### SELinux

Leave it enforcing on both. The installer handles the policy packages. If it
warns about SELinux, install what it asks for rather than setting permissive —
turning SELinux off doesn't fix problems, it relocates them somewhere harder to
see.

**Checkpoint:** each machine can ping the other's reserved IP, and those IPs
survive a router reboot.

## Phase 2 — build the cluster

We're using **k3s**: a single-binary Kubernetes distribution that bundles an
ingress controller, a bare-metal load balancer, and a storage provisioner. Full
Kubernetes API, far less to assemble.

### Server, on node-1

```bash
curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="--write-kubeconfig-mode 644" sh -
```

That flag makes the cluster credentials readable without `sudo`. Convenient
here, wrong on a shared machine — worth knowing which one you're on.

Get the token that lets the other machine join:

```bash
sudo cat /var/lib/rancher/k3s/server/node-token
```

### Agent, on utopia

```bash
curl -sfL https://get.k3s.io | \
  K3S_URL=https://192.168.178.20:6443 \
  K3S_TOKEN='<paste-the-token>' \
  sh -
```

### Control the cluster from your desktop

```bash
mkdir -p ~/.kube
scp adam@192.168.178.20:/etc/rancher/k3s/k3s.yaml ~/.kube/config
sed -i 's/127.0.0.1/192.168.178.20/' ~/.kube/config
```

The `sed` is mandatory. The generated file points at `127.0.0.1`, which is
correct on the server and meaningless anywhere else. Skip it and `kubectl`
hangs with no useful error.

### Label node-1

```bash
kubectl label node node-1 role=always-on
kubectl label node node-1 radio=zigbee
```

Labels are how you attach meaning to a machine. Nothing uses these until phase
5, but adding them now means the manifests later express intent ("run where the
radio is") rather than naming a specific host.

**Checkpoint:**

```bash
kubectl get nodes -o wide
```

```
NAME     STATUS   ROLES                  AGE   VERSION        INTERNAL-IP
node-1   Ready    control-plane,master   2m    v1.3x.x+k3s1   192.168.178.20
utopia   Ready    <none>                 1m    v1.3x.x+k3s1   192.168.178.21
```

Also look at:

```bash
kubectl get storageclass
```

You want `local-path` marked default, with a binding mode of
`WaitForFirstConsumer`. That means storage isn't created until something
actually needs it, so the disk lands wherever the workload lands. Remember
this — it's what silently pins your stateful workloads to one machine later.

**If it doesn't work:**

| Symptom | Cause |
|---|---|
| utopia never appears | Wrong token, or 6443 closed on node-1 |
| Both Ready, but pods can't talk | The `--zone=trusted` rules are missing |
| `kubectl` hangs | kubeconfig still says `127.0.0.1` |
| A node flips Ready / NotReady | It's on Wi-Fi, or its IP moved |

## Phase 3 — the message broker

First real workload, and deliberately the simplest one that stores data. If
storage is going to misbehave, find out here rather than while debugging
something complicated.

### `00-namespace.yaml`

```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: smarthome
```

A namespace is just a folder for grouping related objects. It keeps
`kubectl get pods -n smarthome` from listing every system component too.

### `10-mosquitto-config.yaml`

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: mosquitto-config
  namespace: smarthome
data:
  mosquitto.conf: |
    listener 1883
    allow_anonymous true
    persistence true
    persistence_location /mosquitto/data/
    log_dest stdout
```

A ConfigMap holds configuration separately from the container image, so you can
change settings without rebuilding anything.

Mosquitto 2.x listens only on localhost and rejects unauthenticated clients
unless told otherwise, which is why an out-of-the-box broker appears completely
broken. `allow_anonymous true` is acceptable on a trusted home network and
nowhere else — add passwords once the stack works end to end.

### `11-mosquitto.yaml`

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: mosquitto-data
  namespace: smarthome
spec:
  accessModes: ["ReadWriteOnce"]
  resources:
    requests:
      storage: 1Gi
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: mosquitto
  namespace: smarthome
spec:
  replicas: 1
  strategy:
    type: Recreate
  selector:
    matchLabels:
      app: mosquitto
  template:
    metadata:
      labels:
        app: mosquitto
    spec:
      nodeSelector:
        role: always-on
      containers:
        - name: mosquitto
          image: eclipse-mosquitto:2
          ports:
            - containerPort: 1883
              name: mqtt
          volumeMounts:
            - name: config
              mountPath: /mosquitto/config/mosquitto.conf
              subPath: mosquitto.conf
            - name: data
              mountPath: /mosquitto/data
      volumes:
        - name: config
          configMap:
            name: mosquitto-config
        - name: data
          persistentVolumeClaim:
            claimName: mosquitto-data
---
apiVersion: v1
kind: Service
metadata:
  name: mosquitto
  namespace: smarthome
spec:
  type: LoadBalancer
  selector:
    app: mosquitto
  ports:
    - port: 1883
      targetPort: 1883
```

Four choices in there are deliberate:

- **`strategy: Recreate`.** By default Kubernetes starts the replacement
  container before stopping the old one, which is right for web servers and
  fatally wrong here. The storage can only be attached to one machine at a
  time, so the new container waits forever for a disk the old one still holds,
  and the old one never exits because the new one never becomes ready. Every
  single-copy workload that stores data needs this line. It is the most common
  self-inflicted deadlock in home clusters.
- **`subPath`.** Without it, mounting the config file would replace the entire
  `/mosquitto/config` directory. `subPath` projects one file into place instead.
- **`nodeSelector: role: always-on`.** Explicit rather than implicit. The
  storage would pin it to node-1 anyway, but stating the intent means you can
  read the manifest and know why.
- **`type: LoadBalancer`.** k3s claims port 1883 on the machines themselves, so
  real devices on your network can reach the broker at `192.168.178.20:1883`.
  The default would only be reachable from inside the cluster.

### Apply and verify

```bash
kubectl apply -f 00-namespace.yaml -f 10-mosquitto-config.yaml -f 11-mosquitto.yaml
kubectl -n smarthome get pod,pvc,svc
```

Pod `Running`, claim `Bound`, service showing an external address.

### Prove it actually works

```bash
sudo dnf install mosquitto

# terminal 1 — subscribe
mosquitto_sub -h 192.168.178.20 -t 'test/#' -v
# terminal 2 — publish
mosquitto_pub -h 192.168.178.20 -t 'test/hello' -m 'it works'
```

The subscriber must print the message. Do not continue until it does.
Everything downstream assumes a working broker, and diagnosing Home Assistant
on top of a broken broker is genuinely miserable.

### Watch it heal itself

```bash
kubectl -n smarthome delete pod -l app=mosquitto
kubectl -n smarthome get pod -w
```

A new pod appears within seconds, because the Deployment still declares that
one should exist. Re-run the pub/sub test — it still works, and any retained
data survived because it lives in the volume rather than the container. This
takes thirty seconds and converts two abstract concepts into things you've
watched happen.

## Phase 4 — Home Assistant

### `20-homeassistant.yaml`

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: hass-config
  namespace: smarthome
spec:
  accessModes: ["ReadWriteOnce"]
  resources:
    requests:
      storage: 10Gi
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: homeassistant
  namespace: smarthome
spec:
  replicas: 1
  strategy:
    type: Recreate
  selector:
    matchLabels:
      app: homeassistant
  template:
    metadata:
      labels:
        app: homeassistant
    spec:
      nodeSelector:
        role: always-on
      hostNetwork: true
      dnsPolicy: ClusterFirstWithHostNet
      containers:
        - name: homeassistant
          image: ghcr.io/home-assistant/home-assistant:stable
          env:
            - name: TZ
              value: Europe/Amsterdam
          volumeMounts:
            - name: config
              mountPath: /config
      volumes:
        - name: config
          persistentVolumeClaim:
            claimName: hass-config
```

**`hostNetwork: true`** puts the container directly on node-1's network instead
of behind the cluster's internal network. Home Assistant needs this to discover
devices — those discovery protocols are multicast, and multicast doesn't cross
the container network boundary. It's a deliberate hole in the abstraction, made
because the alternative is device discovery that silently finds nothing.

**`dnsPolicy: ClusterFirstWithHostNet` is the consequence of that**, and
forgetting it costs people entire evenings. A container on the host network
uses the *host's* DNS by default, which knows nothing about internal service
names. Home Assistant would start perfectly and then fail to find the broker,
with an error that points at MQTT and a cause that lives in DNS.

There's no Service here — with `hostNetwork` the container binds the machine's
port directly, so Home Assistant is at `http://192.168.178.20:8123`.

### Connect it to the broker

In the UI: **Settings → Devices & Services → Add Integration → MQTT**

```
Broker:  mosquitto.smarthome.svc.cluster.local
Port:    1883
```

That hostname resolving is itself the proof that the DNS policy took effect. If
it fails but `192.168.178.20` works, you know exactly which line to look at.

**Checkpoint:** UI reachable, MQTT integration connected, and a
`mosquitto_pub` message visible under **Developer Tools → MQTT → Listen**.

## Phase 5 — the Zigbee bridge

This phase needs the USB dongle. Plug it into node-1, then:

```bash
ls -l /dev/serial/by-id/
```

You'll see something like
`usb-Itead_Sonoff_Zigbee_3.0_USB_Dongle_Plus_...-if00-port0`.

**Use that path, never `/dev/ttyACM0`.** The numbered device names are assigned
in the order the kernel finds hardware, so they change across reboots. The
`by-id` path is derived from the device itself and is stable. Pin to `ttyACM0`
and one day your Zigbee bridge opens something else entirely.

### `30-zigbee2mqtt.yaml`

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: z2m-data
  namespace: smarthome
spec:
  accessModes: ["ReadWriteOnce"]
  resources:
    requests:
      storage: 1Gi
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: zigbee2mqtt
  namespace: smarthome
spec:
  replicas: 1
  strategy:
    type: Recreate
  selector:
    matchLabels:
      app: zigbee2mqtt
  template:
    metadata:
      labels:
        app: zigbee2mqtt
    spec:
      nodeSelector:
        radio: zigbee
      containers:
        - name: zigbee2mqtt
          image: koenkk/zigbee2mqtt:latest
          securityContext:
            privileged: true
          env:
            - name: TZ
              value: Europe/Amsterdam
            - name: ZIGBEE2MQTT_CONFIG_MQTT_SERVER
              value: mqtt://mosquitto.smarthome.svc.cluster.local:1883
            - name: ZIGBEE2MQTT_CONFIG_SERIAL_PORT
              value: /dev/serial/by-id/CHANGE-ME
          ports:
            - containerPort: 8080
          volumeMounts:
            - name: data
              mountPath: /app/data
            - name: udev
              mountPath: /run/udev
              readOnly: true
            - name: radio
              mountPath: /dev/serial/by-id/CHANGE-ME
      volumes:
        - name: data
          persistentVolumeClaim:
            claimName: z2m-data
        - name: udev
          hostPath:
            path: /run/udev
            type: Directory
        - name: radio
          hostPath:
            path: /dev/serial/by-id/CHANGE-ME
            type: CharDevice
---
apiVersion: v1
kind: Service
metadata:
  name: zigbee2mqtt
  namespace: smarthome
spec:
  type: LoadBalancer
  selector:
    app: zigbee2mqtt
  ports:
    - port: 8080
      targetPort: 8080
```

Replace all three `CHANGE-ME` values with your actual `by-id` path.

Two caveats you should understand rather than skip:

- **`privileged: true` is a blunt instrument.** It's the reliable way to let a
  container open a host serial device, and it also removes most of the isolation
  the container would otherwise have. The tidier approach — matching the host's
  device group ownership — is fiddlier and varies between distributions. Start
  here, tighten later if you want. The point is that you're making this
  trade knowingly rather than not noticing you made it.
- **Zigbee2MQTT's configuration keys move between major versions.** The
  `ZIGBEE2MQTT_CONFIG_*` variables map onto its config file, and that file has
  been reorganised more than once. Check the current names in their
  documentation before adding more, and replace `:latest` with a specific
  version tag once it works — otherwise an unrelated reboot becomes an
  unplanned upgrade.

### Checkpoint

```bash
kubectl -n smarthome logs -f deploy/zigbee2mqtt
```

Look for the coordinator starting and reporting its firmware version. Then the
web interface at `192.168.178.20:8080`, and — because Home Assistant discovers
devices through MQTT automatically — devices appearing in Home Assistant on
their own, with no configuration on that side.

### See the pinning work

```bash
kubectl label node node-1 radio-                    # remove the label
kubectl -n smarthome delete pod -l app=zigbee2mqtt
kubectl -n smarthome describe pod -l app=zigbee2mqtt
```

The pod sits in `Pending` and the events at the bottom say no node matched the
selector. Seeing that message on purpose, once, when you know exactly why, makes
it instantly recognisable the day it happens by accident. Then put the label
back.

## Phase 6 — seeing what's happening

Don't hand-write monitoring. Install the community bundle:

```bash
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update
helm install monitoring prometheus-community/kube-prometheus-stack \
  --namespace monitoring --create-namespace \
  --set grafana.service.type=LoadBalancer
```

That gives you metrics collection, dashboards, and alerting, with the standard
cluster and machine dashboards preloaded. It's heavy for two nodes — if the
memory use bothers you, cut the alerting component and shorten how long metrics
are kept.

These are the workloads that belong on utopia. They're safe to lose: if they're
down you've lost visibility, not lights.

Home Assistant can also write long-term sensor history to InfluxDB through its
InfluxDB integration, which is a natural next addition — and given you've
already worked with Influx, the piece of this project you can make genuinely
good rather than merely working.

## Phase 7 — backup, and an actual restore

All persistent data lives in one directory on node-1:

```bash
sudo ls /var/lib/rancher/k3s/storage/
```

`backup.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail
DEST=/mnt/backup/smarthome
STAMP=$(date +%F)
mkdir -p "$DEST"
sudo tar czf "$DEST/pvc-$STAMP.tar.gz" -C /var/lib/rancher/k3s/storage .
find "$DEST" -name 'pvc-*.tar.gz' -mtime +30 -delete
```

Your manifests are in git, so they need no backup — that's the entire point of
writing everything down. What you're protecting is the Home Assistant database
and, more importantly, the Zigbee network key. That key cannot be regenerated:
lose it and every device in the house must be physically re-paired by hand.

**Then restore it.** Delete a volume, restore from the archive, confirm Home
Assistant comes back with its history intact. An untested backup is a rumour,
and finding out it was a rumour is not a thing you want to do on the day the
disk dies.

---

# Part V — Reference

## Repository layout

```
smarthome-k8s/
├── README.md
├── docs/
│   └── install-notes.md
├── manifests/
│   ├── 00-namespace.yaml
│   ├── 10-mosquitto-config.yaml
│   ├── 11-mosquitto.yaml
│   ├── 20-homeassistant.yaml
│   └── 30-zigbee2mqtt.yaml
└── scripts/
    └── backup.sh
```

Full rebuild from bare metal is then: install Rocky, install k3s, restore the
volume archive, and:

```bash
kubectl apply -f manifests/
```

The numeric prefixes give you apply ordering for free. Keep secrets out of git
— once you add broker passwords, use Sealed Secrets or SOPS rather than
committing them in plain text.

## When something breaks

Always in this order:

```bash
kubectl -n smarthome get pod                    # what state is it in?
kubectl -n smarthome describe pod <name>        # the events at the bottom
kubectl -n smarthome logs <name> --previous     # why the last one died
```

| State | What it means | Where to look |
|---|---|---|
| `Pending` | Never got placed on a machine | `describe` events — no matching node, or storage unavailable |
| `ContainerCreating`, stuck | Can't attach storage or a device | `describe` — missing hostPath, wrong device type |
| `CrashLoopBackOff` | Starts, then dies, repeatedly | `logs --previous` — bad config or an unreachable dependency |
| `Running` but not working | Application-level problem | `logs -f`, then test the network path by hand |
| `Terminating` forever | Something holding it open | `describe`, then the system journal on that machine |

Cluster-wide:

```bash
kubectl get nodes
kubectl get events -A --sort-by=.lastTimestamp | tail -30
sudo journalctl -u k3s -f          # node-1
sudo journalctl -u k3s-agent -f    # utopia
```

That events command is the highest-value and most underused thing in this list.
It shows you what the cluster has been doing recently, across everything, in
order.

## Gotchas, collected

1. The default update strategy deadlocks single-copy workloads that use
   storage. Always `strategy: Recreate`.
2. `hostNetwork` without `dnsPolicy: ClusterFirstWithHostNet` breaks internal
   name resolution, and the symptom points somewhere else entirely.
3. `/dev/ttyACM0` is not stable across reboots. Use `/dev/serial/by-id/`.
4. Mosquitto 2.x needs an explicit `listener` and `allow_anonymous` or it
   appears completely dead.
5. Missing firewall rules for `10.42.0.0/16` and `10.43.0.0/16` produce pods
   that start fine and cannot talk to each other.
6. Wi-Fi nodes flap and get their workloads evicted. Use ethernet.
7. `WaitForFirstConsumer` storage silently pins a workload to one machine.
8. `:latest` image tags turn an unrelated reboot into an unplanned upgrade. Pin
   versions once each component works.
9. An always-on machine that dual-boots into Windows is not an always-on
   machine.
