# Hardware

## Do I need to buy anything?

Not to start. Phases 0 through 4 of the build guide use only the two PCs.
Cluster, broker, and Home Assistant all run with no smart home hardware
whatsoever, and that's most of the project.

Home Assistant is genuinely useful with zero devices. It discovers things
already on the network on its own — printers, TVs, Chromecasts, sometimes the
router. The companion phone app turns a phone into a presence sensor. And there
are dozens of pure-software integrations: Dutch energy prices, KNMI weather
warnings, NS train times, calendars, and system monitoring of the two PCs
themselves. Real automations can be built against all of that before a single
physical device exists.

Buy hardware once you know what you actually want to automate. Buying first is
how people end up with a drawer of smart plugs wired into nothing.

---

## What Zigbee is

A wireless protocol for smart home devices — a third radio standard alongside
Wi-Fi and Bluetooth, designed for things that are small, cheap, and often
battery-powered. Door and motion sensors, buttons, temperature sensors, plugs,
bulbs. IKEA, Aqara, Philips Hue and Sonoff all sell Zigbee devices.

Two properties make it the usual choice:

- **Battery life.** Sensors run one to three years on a coin cell. Wi-Fi cannot
  do this.
- **Mesh.** Every mains-powered device (a plug, a bulb) also relays for its
  neighbours, so coverage improves as you add devices rather than degrading.

## Why a coordinator dongle is needed

A PC has a Wi-Fi radio and a Bluetooth radio. It has no Zigbee radio — no
computer does. So speaking Zigbee at all requires a USB stick that *is* the
radio.

That stick is the entire reason `Zigbee2MQTT` is pinned to one machine in this
architecture. It's also why the operator's `zigbee.device` field exists.

---

## The Wi-Fi alternative

Zigbee can be skipped entirely by using Wi-Fi devices. Shelly relays are the
usual recommendation — they work fully locally with no vendor cloud account and
speak MQTT natively, so they connect straight to the broker with nothing in
between. Zigbee2MQTT and the dongle simply wouldn't exist in the stack.

The trade:

| | Zigbee | Wi-Fi |
|---|---|---|
| Extra hardware | coordinator dongle | none |
| Battery sensors | 1–3 years | weeks, effectively unusable |
| Network impact | own radio band | one DHCP lease per device |
| Cloud dependency | none by design | common unless reflashed |
| Range | mesh, improves with density | depends on the AP |

A handful of smart plugs and lights: Wi-Fi is fine. A scatter of cheap battery
sensors around the flat: Zigbee is why people put up with the dongle.

---

## What to buy, when the time comes

The long-standing safe pick for Zigbee2MQTT is the **Sonoff Zigbee 3.0 USB
Dongle Plus, "P" variant** (ZBDongle-P), built on the Texas Instruments CC2652P
chip. It has been the community default for years, which matters mostly because
every guide and forum thread will match the hardware. Roughly €25–30.

The "E" variant uses a Silicon Labs chip and also works; the newer MG24-based
models add a Thread path for Matter later. Those are decisions to make with real
devices in mind, not up front.

Two things worth knowing before ordering:

- **Buy a short USB extension cable with it.** Plugging the dongle directly
  into the machine, next to SSDs and USB 3.0 ports, is the most common cause of
  dropped devices and poor range. USB 3.0 emits interference right in the
  2.4 GHz band Zigbee uses. A one-metre extension is the single most effective
  fix, and many dongles ship with one.
- **Avoid old CC2531 sticks.** They're cheap and still sold, and they're
  underpowered for a modern network.

An Ethernet or PoE coordinator (the SMLIGHT SLZB series, for example) is the
other option: it puts the radio anywhere on the LAN rather than inside a
machine, which often improves reliability more than changing the dongle model,
at the cost of a network dependency. It also decouples the radio from node-1
entirely, which would remove the hardware pinning constraint from the
architecture.

---

## Node hardware

For node-1, the always-on machine:

- **4 GB RAM is the floor, 8 GB is comfortable.** The control plane plus a
  broker plus Home Assistant is not heavy, but it isn't nothing.
- **Find the BIOS power-restore setting** — usually "Restore on AC Power Loss"
  or "After Power Failure" — and set it to power on. After a power cut the
  house should come back by itself.
- **Wired ethernet, near the router.** Wi-Fi nodes lose their heartbeat to the
  control plane during interference, get marked unhealthy, and have their
  workloads evicted. This happens within days, not theoretically.
- **Headless after setup.** No monitor, no keyboard.
