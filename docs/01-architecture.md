# Architecture and design

Building a self-hosted home automation system on a two-machine Kubernetes
cluster. This document explains what it is, why you'd build it this way, how
the pieces actually work, and then walks the build phase by phase.

---

# Part I — What and why

## What you're building

A system that controls physical devices in your home — lights, plugs, sensors,
switches — with no cloud service in the middle. Everything runs on hardware you
own, on your own network. If your internet goes down, your lights still work.

It's made of four kinds of component:

- **A radio bridge** that talks the physical protocol your devices speak
  (Zigbee, over a USB dongle).
- **A message bus** that every component publishes to and subscribes from.
- **An automation engine** that holds the state of everything and decides what
  should happen when.
- **An observability layer** so you can see what the system is doing.

And underneath all of it, **Kubernetes** as the thing that runs, restarts,
places, and connects those components.

## Why build it at all

Three honest reasons, in order of how much they actually matter:

**1. You learn infrastructure by operating it, not by reading about it.**
There is a large gap between "I can write a Deployment manifest" and "I run a
cluster." The gap is filled by things that only happen over time — a pod that
won't schedule, a volume that pinned itself to the wrong node, a disk that
filled up, an upgrade that broke an integration. A lab cluster you spin up and
tear down never generates those, because nothing in it has been running long
enough to rot. A cluster that controls your living room does.

**2. Your house becomes a git repository.** Every service, every setting, every
automation is a text file. The disk dies, you reinstall, you run one command,
and the house comes back exactly as it was. That's a materially different
disaster story from "I hope I remember what I installed and how I configured
it."

**3. No cloud dependency.** Devices work when the internet doesn't. Nobody's
servers decide whether your lights turn on, nobody deprecates your thermostat,
and sensor data about when you're home stays in your house.

## Why not just use Home Assistant OS

You should know the easy answer exists. Home Assistant OS is an appliance
image: flash it to a machine, boot it, done. It handles updates, add-ons, and
backups itself. For most people wanting home automation, it's straightforwardly
the correct choice, and it would take you an afternoon instead of several
weekends.

What you'd be giving up by choosing it: the infrastructure. HAOS is a black box
by design — that's the feature. You don't learn Kubernetes by using an
appliance, and you don't get a declaratively rebuildable system, because the
appliance's state lives inside the appliance.

So the trade is real. You are choosing the harder path deliberately, and the
thing you're buying with that effort is understanding plus reproducibility.
That's a good trade. It just isn't the trade of "this is the best way to
automate a house."

## Why Kubernetes rather than Docker Compose

`docker compose` would run this entire stack. Forty lines of YAML, one command,
working tonight. This is the fair comparison and it deserves a straight answer.

What Kubernetes adds that Compose doesn't:

- **Two machines instead of one.** Compose runs on a single host. The moment
  you want workloads spread across both PCs — and later a Raspberry Pi — you
  need a scheduler. This is the honest structural difference.
- **Reconciliation.** Compose starts containers. Kubernetes runs a continuous
  loop asking "what did you ask for, and what exists right now?" and closes the
  gap. A container that dies at 03:00 comes back without you.
- **Declarative placement.** "This workload must run on the machine with the
  radio" is a field in a file, not a note in your head about which host you
  ran `docker compose up` on.
- **Room to grow.** Adding a third node is joining a node, not rebuilding.

What it costs you, stated plainly:

- **More moving parts between you and your lights.** The house now has a
  control plane that can fail. That's a genuine new failure mode.
- **USB devices are clumsier.** Compose has `devices:`. Kubernetes has a
  `hostPath` volume plus a node selector plus a privileged container. Real
  friction, no way around it.
- **One component needs `hostNetwork`**, which partly undermines the very
  networking model you're paying the complexity cost for.

Neither list cancels the other. Build it because you want to run a cluster, not
because it's the lightest way to switch a lamp.

---

# Part II — How it works

## The message bus is the spine

Every component publishes messages to named topics, and subscribes to the
topics it cares about. Nothing talks directly to anything else. The protocol is
MQTT and the broker in the middle is Mosquitto.

This looks like an extra hop, and it is. What you get for it: components become
replaceable. Swap Home Assistant for something else and the devices don't
notice, because they were never talking to Home Assistant — they were talking
to a topic.

## One event, end to end

You press a Zigbee button on the wall. What happens:

1. The USB radio in node-1 receives the Zigbee frame.
2. **Zigbee2MQTT** decodes it and publishes to `zigbee2mqtt/hall-button`.
3. **Mosquitto** fans that message out to every subscriber.
4. **Home Assistant** is subscribed. It updates its internal state and finds
   an automation that matches.
5. Home Assistant publishes `{"state":"ON"}` to `zigbee2mqtt/hall-lamp/set`.
6. Zigbee2MQTT is subscribed to that topic, translates it back into a Zigbee
   command, and sends it over the radio.
7. The lamp turns on.

Note that steps 2 and 6 are the same component doing opposite jobs, and that
nothing in the chain knows about anything except topics. That is the whole
design in one paragraph.

## How Kubernetes keeps it alive

Kubernetes doesn't "start" your containers so much as continuously insist they
exist. You write down the state you want. Controllers compare that against
reality on a loop and act when they differ.

The practical consequence: `kubectl delete pod` is not destructive. Delete the
Mosquitto pod and a new one appears seconds later, because the Deployment
object still says one should exist. This is worth doing on purpose once — it
converts "self-healing" from a marketing word into something you've watched
happen.

## Why some workloads can't move, and why the reasons differ

Three of your components are stuck on node-1, and understanding *which* reason
applies to which is the difference between fixing a scheduling problem in one
minute or one evening.

- **Zigbee2MQTT is pinned by hardware.** The radio is physically plugged into
  one machine. A container on the other node cannot reach it — there's no
  Kubernetes feature that makes remote `/dev` access work, and this is the most
  common thing people expect a cluster to solve and are surprised by.
- **Mosquitto and Home Assistant are pinned by storage.** They keep data. In
  this cluster, a persistent volume is a directory on one node's disk. Once the
  volume exists on node-1, the pod using it must run on node-1.
- **Home Assistant is additionally pinned by networking.** It discovers devices
  using mDNS and SSDP, which are multicast protocols that don't cross the
  container network boundary. It has to sit directly on the node's network
  stack.

Everything else — dashboards, metrics, Wi-Fi device management — has no such
constraint and can run anywhere.

---

# Part III — The lab

## Your two machines

You have a Fedora desktop and a Windows PC. They will not have symmetric roles,
and picking the wrong one for each job is the main way this project becomes
annoying.

| | **node-1** — the Windows PC | **node-2** — utopia |
|---|---|---|
| Current OS | Windows | Fedora |
| Becomes | Rocky Linux, headless | stays Fedora, unchanged |
| Cluster role | server (control plane) | agent |
| Expectation | always on, never touched | rebooted, suspended, tinkered with |
| Runs | Mosquitto, Home Assistant, Zigbee2MQTT | Prometheus, Grafana, ESPHome |
| Holds | all persistent data, the USB radio | nothing you'd miss |

The reasoning is simply that node-1's job is to be boring. It sits in a corner,
stays powered, and you don't log into it. Your Fedora desktop is the opposite of
that — you reboot it for kernel updates, you suspend it, you change things. Put
the house's brain on the machine you interact with and the first kernel update
takes the lights down.

## What to install on the Windows PC

**Wipe Windows and install Rocky Linux 10** (9 is equally fine).

Why Rocky specifically:

- **The tooling is the tooling you already know.** `dnf`, `firewalld`, SELinux,
  systemd — all identical in behaviour to your Fedora desktop. Every command in
  this guide works the same on both machines, and everything you've learned
  about Fedora transfers directly.
- **Long support.** Rocky follows the RHEL lifecycle, measured in years. Fedora
  Server would mean upgrading your house's brain roughly every six months.
  Boring is the requirement here.
- **You've run it before**, in your KVM lab, so it isn't a new unknown.

Alternatives, if you want them: Debian stable is an excellent server OS but
brings a different firewall and no SELinux, so half the commands below would
need translating. Ubuntu Server LTS is fine and popular. Fedora Server works but
the release cadence fights the goal.

**Don't dual-boot it.** Keeping Windows on a partition sounds like a safe
hedge, but an always-on machine that's sometimes booted into Windows isn't
always-on, and that's the entire property you selected this machine for. If you
need Windows for something, that's an argument for a third machine, not a
partition.

## Before you wipe it

- **Back up anything on that machine you want.** This is a destructive install.
- **Check the RAM.** 4 GB is the floor, 8 GB makes this comfortable. Home
  Assistant plus a broker plus the k3s control plane is not heavy, but it isn't
  nothing.
- **Find the BIOS setting for power restore** — usually "Restore on AC Power
  Loss" or "After Power Failure," set to "Power On." After a power cut you want
  the house to come back by itself rather than waiting for you to press a
  button.
- **Decide where it lives.** Near the router, on ethernet. It'll be headless
  after setup — no monitor, no keyboard.

## Network

- **Both machines on wired ethernet.** Wi-Fi nodes drop their heartbeat to the
  control plane during any interference, get marked unhealthy, and have their
  workloads evicted. This is not a theoretical concern; it happens within days.
- **DHCP reservations for both** on the Ziggo router at `192.168.178.1`. A node
  whose IP changes is a node that leaves the cluster.
- This guide uses `192.168.178.20` for node-1 and `192.168.178.21` for node-2.
  Substitute your own.

## One rule about this cluster

It's the production system for your house. When you want to deliberately break
things to see what happens — and you should, that's how you learn the failure
modes — do it on the specific workload you're studying, at a time you can fix
it, not on the control plane at midnight. Keep a VM cluster around for the
genuinely destructive experiments.

---

