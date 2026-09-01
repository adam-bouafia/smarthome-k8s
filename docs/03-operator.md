# Building the operator

Everything up to this point deploys a smart home stack *onto* Kubernetes. This
part extends Kubernetes itself, so that the entire house becomes a single
object the cluster knows how to manage.

---

## What an operator is

Kubernetes ships with a set of resource types — Deployment, Service,
ConfigMap — and a controller for each. A controller is a program that runs a
loop forever, asking one question: *what did the user ask for, and what exists
right now?* When those differ, it acts to close the gap. That loop is called
**reconciliation**, and it's the single idea the whole system is built on. It's
why a deleted pod comes back: the Deployment object still says one should
exist, so the Deployment controller makes one.

An **operator** is that same pattern, applied to something Kubernetes doesn't
know about natively. You define a new resource type — a **CRD**, Custom
Resource Definition — and write your own controller for it.

The result is that this becomes a valid Kubernetes object:

```yaml
apiVersion: home.adam.dev/v1alpha1
kind: SmartHome
metadata:
  name: almere
spec:
  homeAssistant:
    version: "2026.8"
    timezone: Europe/Amsterdam
  zigbee:
    device: /dev/serial/by-id/usb-Itead_Sonoff-if00-port0
```

Apply that and your controller creates the Deployments, Services, PVCs and
ConfigMaps to match. Change `version` and it performs the upgrade. Delete the
`zigbee` block and it tears the bridge down. Delete a Deployment by hand and it
puts it back.

---

## Why build one

**The honest case against, first.** For four components, an operator is
over-engineering. A Helm chart does the same job in a fraction of the effort,
and good Home Assistant charts already exist and are actively maintained —
`pajikos/home-assistant-helm-chart` and `small-hack/home-assistant-chart` both
handle USB passthrough. If the goal were "get this deployed cleanly," the
correct answer would be to use one of those and stop reading here.

**The case for.** The goal isn't deployment. It's understanding how Kubernetes
works from the inside, and the only way to really get reconciliation is to
implement one. Writing a controller forces you to confront the things that make
distributed state management hard — what happens when your process dies
mid-operation, how you avoid infinite loops, how you tell "not done yet" from
"broken." No amount of applying other people's YAML teaches that.

There's a secondary benefit worth naming plainly: "I wrote a Kubernetes
operator" is a materially stronger signal on a CV than "I deployed containers,"
because it means you understand the API machinery rather than just the CLI.

**The third reason, which turns out to be the practical one:** an operator lets
you encode operational knowledge into the API so mistakes become impossible
rather than merely documented. Compare:

```go
// +kubebuilder:validation:Pattern=`^/dev/serial/by-id/.+`
Device string `json:"device"`
```

That single line means `/dev/ttyACM0` is rejected by the API server before the
object is ever stored. The gotcha list at the end of the build guide is a
document nobody reads twice. This is the same knowledge, enforced.

---

## What's in this directory

These files are **drop-ins for a kubebuilder scaffold, not a standalone Go
module.** They won't compile on their own — there's no `go.mod`, no `main.go`,
no generated deep-copy code. That's deliberate: kubebuilder generates a large
amount of boilerplate that would be noise in a repository, and the two files
here are the only ones where actual design decisions live.

```
operator/
├── api/v1alpha1/smarthome_types.go          → the API design
├── internal/controller/smarthome_controller.go → the reconcile loop
└── config/samples/home_v1alpha1_smarthome.yaml → an example resource
```

Scaffold the project, then copy these over the generated equivalents.

---

## Phase 1 — a controller that reacts to your own resource type

### Toolchain (Fedora)

```bash
sudo dnf install golang git make

curl -sLO "https://github.com/kubernetes-sigs/kubebuilder/releases/latest/download/kubebuilder_$(go env GOOS)_$(go env GOARCH)"
sudo install -m 755 kubebuilder_* /usr/local/bin/kubebuilder

go install sigs.k8s.io/kind@latest
export PATH=$PATH:$(go env GOPATH)/bin
```

`kind` needs a container runtime. Docker is the smooth path; podman works via
`KIND_EXPERIMENTAL_PROVIDER=podman` with occasional rough edges.

```bash
kind create cluster --name dev
kubectl get nodes
```

Develop against this throwaway cluster, never against the house. Deleting and
recreating it costs thirty seconds, which is the whole point.

### Scaffold

```bash
mkdir -p ~/dev/smarthome-operator && cd ~/dev/smarthome-operator

kubebuilder init --domain adam.dev --repo github.com/YOURNAME/smarthome-operator
kubebuilder create api --group home --version v1alpha1 --kind SmartHome
# answer y to both prompts
```

Now copy `api/v1alpha1/smarthome_types.go` and
`internal/controller/smarthome_controller.go` from this directory over the
generated files, keeping the generated package clause and license header, and
fixing the import path in the controller to match your module.

### Generate and install

```bash
make manifests generate
```

`generate` writes the deep-copy methods every Kubernetes object needs.
`manifests` turns your Go structs and their markers into a CRD at
`config/crd/bases/`. Open that file once — watching your types come out the
other side as an OpenAPI schema is where the whole scheme clicks.

```bash
make install
kubectl get crd smarthomes.home.adam.dev
kubectl explain smarthome.spec.zigbee
```

**Checkpoint:** `kubectl explain` describes *your* type, with your own field
documentation, on a cluster that had never heard of it a minute ago. You have
extended the Kubernetes API.

### Run it

```bash
make run                          # terminal 1
```

That runs the controller as an ordinary local process against whatever cluster
your kubeconfig points at — not deployed inside it. Edit, Ctrl-C, `make run`,
see the result in seconds.

```bash
kubectl apply -f config/samples/home_v1alpha1_smarthome.yaml    # terminal 2
kubectl get smarthome
kubectl get smarthome almere -o yaml | grep -A10 status
```

**Checkpoint:** terminal 1 logs a reconcile with your object's name and
generation, `kubectl get smarthome` prints your custom columns, and the status
block contains a `Ready` condition your own code wrote.

Then delete the object and watch the deletion path log. Edit `version` and
watch it reconcile again.

---

## Two design decisions in the API worth understanding

**`Zigbee` is a pointer, the other components aren't.**

```go
Zigbee *ZigbeeSpec `json:"zigbee,omitempty"`
```

This is how "no bridge wanted" stays distinguishable from "bridge wanted, all
defaults." With a value type both decode to the zero value, and the controller
can never know when to tear the bridge down. A reconciler that only ever
creates is half a reconciler.

**Status is a subresource.** The `+kubebuilder:subresource:status` marker means
writes to `.status` go through a separate endpoint and cannot touch `.spec`.
Without it, every status update is a full object write that races with whoever
is editing the spec.

---

## The three properties that make this hard

The reconcile function is currently nine lines of logic surrounded by longer
comments, because the difficulty here isn't syntax.

**1. It is level-triggered, not edge-triggered.** You are never told what
changed or why you were called. You get a name; you look at the world; you make
the world match the spec. Any logic assuming "I'm running because the user just
did X" is broken.

**2. It must be idempotent.** It will be called repeatedly with nothing
changed — on periodic resyncs, on unrelated events, on every controller
restart. A hundred calls must have the same effect as one.

**3. It can be interrupted anywhere.** The process can die between any two
lines. So never leave the world in a state that is only valid mid-function.
Create resources in an order where a half-finished pass is still coherent, and
rely on the next call to finish the job.

Everything in phase 2 is an application of those three.

### The loop trap

Writing status triggers a watch event, which triggers another reconcile, which
writes status. Do that unconditionally and you have built an infinite loop that
looks like a healthy busy controller. The defence is to only write when
something actually changed — which is what `meta.SetStatusCondition` does by
leaving `LastTransitionTime` alone when the status is unchanged.

---

## Phase 2 — the real reconcile

Not yet written. What it adds:

- `reconcileBroker`, `reconcileHomeAssistant`, `reconcileZigbee` — each builds
  the object it wants and creates-or-updates it, using
  `controllerutil.CreateOrUpdate`.
- **Owner references** on everything created. Two effects: deleting the
  SmartHome garbage-collects all of it, and `Owns()` in `SetupWithManager`
  makes changes to a child trigger a reconcile of the parent. That second one
  is what makes it self-healing — delete a Deployment by hand and it comes
  straight back.
- **The absent case.** If `Spec.Zigbee` is nil and a bridge exists, delete it.
- **Real conditions.** One per component under an aggregate `Ready`, so
  `kubectl describe` tells you which part is unhappy.

### Phase 3 and beyond, if it stays interesting

- Envtest-based unit tests — the standard way controllers are tested, running
  a real API server without a real cluster.
- A finalizer, so deletion can back up the Zigbee network key before the
  volume disappears. Finalizers are also the classic way to wedge an object in
  `Terminating` forever, so understand them before adding one.
- Package the operator as a Helm chart and you have your own distribution.

---

## Read before writing more

- The kubebuilder book, `book.kubebuilder.io` — the tutorial chapter is the
  best single explanation of this pattern that exists.
- `sigs.k8s.io/controller-runtime` godoc, particularly `controllerutil`.
- The API conventions document in `kubernetes/community` for how status and
  conditions are meant to behave. Following it means your resource feels like a
  native one instead of something bolted on.
