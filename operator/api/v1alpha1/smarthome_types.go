/*
Drop this in over the generated file at:

    api/v1alpha1/smarthome_types.go

Keep the generated package clause and the boilerplate header that kubebuilder
put at the top of the original file. Replace everything from the first type
declaration down, then run `make manifests generate`.
*/

package v1alpha1

import (
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// BrokerSpec configures the MQTT broker.
type BrokerSpec struct {
	// Image is the broker container image.
	// +kubebuilder:default="eclipse-mosquitto:2"
	// +optional
	Image string `json:"image,omitempty"`

	// Storage is the size of the broker's persistent volume.
	// +kubebuilder:default="1Gi"
	// +optional
	Storage resource.Quantity `json:"storage,omitempty"`

	// AllowAnonymous permits unauthenticated clients. Acceptable on a trusted
	// LAN and nowhere else.
	// +kubebuilder:default=true
	// +optional
	AllowAnonymous bool `json:"allowAnonymous,omitempty"`
}

// HomeAssistantSpec configures the automation engine.
type HomeAssistantSpec struct {
	// Version is the Home Assistant image tag. Change this and the controller
	// performs the upgrade.
	// +kubebuilder:default="stable"
	// +optional
	Version string `json:"version,omitempty"`

	// Timezone is passed to the container as TZ.
	// +kubebuilder:default="UTC"
	// +optional
	Timezone string `json:"timezone,omitempty"`

	// Storage is the size of the config and database volume.
	// +kubebuilder:default="10Gi"
	// +optional
	Storage resource.Quantity `json:"storage,omitempty"`
}

// ZigbeeSpec configures the Zigbee bridge. Omit the whole block to run without
// one — the controller will tear down the bridge if it was previously enabled.
type ZigbeeSpec struct {
	// Device is the serial path of the USB coordinator on the host.
	//
	// The pattern rejects /dev/ttyACM0 and friends at admission time. Those
	// names are assigned in kernel enumeration order and change across
	// reboots; /dev/serial/by-id/ paths are derived from the device itself and
	// are stable. This is operational knowledge encoded into the API, so the
	// mistake becomes impossible rather than merely documented.
	// +kubebuilder:validation:Pattern=`^/dev/serial/by-id/.+`
	Device string `json:"device"`

	// Image is the bridge container image.
	// +kubebuilder:default="koenkk/zigbee2mqtt:latest"
	// +optional
	Image string `json:"image,omitempty"`

	// Storage is the size of the bridge's persistent volume. It holds the
	// Zigbee network key, which cannot be regenerated — lose it and every
	// device must be physically re-paired.
	// +kubebuilder:default="1Gi"
	// +optional
	Storage resource.Quantity `json:"storage,omitempty"`
}

// PlacementSpec pins workloads that cannot move.
type PlacementSpec struct {
	// NodeSelector is applied to every stateful workload: the broker, Home
	// Assistant, and the Zigbee bridge. All three are stuck on one machine,
	// for three different reasons — storage locality, host networking, and
	// physical hardware respectively.
	// +optional
	NodeSelector map[string]string `json:"nodeSelector,omitempty"`
}

// SmartHomeSpec is the desired state of a whole smart home stack.
type SmartHomeSpec struct {
	// +optional
	Broker BrokerSpec `json:"broker,omitempty"`

	// +optional
	HomeAssistant HomeAssistantSpec `json:"homeAssistant,omitempty"`

	// Zigbee is a pointer so that "absent" and "present with defaults" are
	// distinguishable. With a value type they would both decode to the zero
	// value and the controller could not tell "no bridge wanted" from "bridge
	// wanted, all defaults".
	// +optional
	Zigbee *ZigbeeSpec `json:"zigbee,omitempty"`

	// +optional
	Placement PlacementSpec `json:"placement,omitempty"`
}

// SmartHomeStatus is the observed state.
type SmartHomeStatus struct {
	// ObservedGeneration is the .metadata.generation this status was computed
	// from. Compare it against the current generation to know whether the
	// status describes the spec the user is currently looking at, or a stale
	// one. Without this, a slow reconcile looks identical to a finished one.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Conditions carries the standard condition types. Use Ready for overall
	// health and one condition per component beneath it.
	// +optional
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=sh
// +kubebuilder:printcolumn:name="HA Version",type=string,JSONPath=`.spec.homeAssistant.version`
// +kubebuilder:printcolumn:name="Zigbee",type=string,JSONPath=`.spec.zigbee.device`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// SmartHome is one complete home automation stack.
type SmartHome struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   SmartHomeSpec   `json:"spec,omitempty"`
	Status SmartHomeStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// SmartHomeList contains a list of SmartHome.
type SmartHomeList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []SmartHome `json:"items"`
}

func init() {
	SchemeBuilder.Register(&SmartHome{}, &SmartHomeList{})
}
