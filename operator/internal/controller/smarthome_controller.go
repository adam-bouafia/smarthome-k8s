/*
Drop this in over the generated file at:

    internal/controller/smarthome_controller.go

Keep the generated package clause and boilerplate header. Fix the import path
on the homev1alpha1 line to match your module.
*/

package controller

import (
	"context"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	homev1alpha1 "github.com/YOURNAME/smarthome-operator/api/v1alpha1"
)

// SmartHomeReconciler reconciles a SmartHome object.
type SmartHomeReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// These markers generate the RBAC rules the controller needs. `make manifests`
// turns them into config/rbac/role.yaml. Forget them and the controller runs
// fine locally with your admin credentials, then fails with Forbidden the
// moment you deploy it into the cluster — a confusing gap between `make run`
// and `make deploy` that catches almost everyone once.

// +kubebuilder:rbac:groups=home.adam.dev,resources=smarthomes,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=home.adam.dev,resources=smarthomes/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=home.adam.dev,resources=smarthomes/finalizers,verbs=update
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=services;configmaps;persistentvolumeclaims,verbs=get;list;watch;create;update;patch;delete

// Reconcile is called whenever something might have changed.
//
// Three properties to internalise before writing any logic in here:
//
//  1. It is level-triggered, not edge-triggered. You are not told what changed
//     or why you were called. You get a name, you look at the world, you make
//     the world match the spec. Never write logic that assumes it is running
//     "because the user just did X".
//
//  2. It must be idempotent. It will be called repeatedly with nothing
//     changed — on resyncs, on unrelated events, on controller restart.
//     Running it a hundred times must have the same effect as running it once.
//
//  3. It can be interrupted anywhere. The process can die between any two
//     lines. So never leave the world in a state only valid mid-function:
//     create resources in an order where a half-finished pass is still a
//     coherent world, and rely on the next call to finish the job.
func (r *SmartHomeReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	// Fetch the object. NotFound means it was deleted; the resources we
	// created are cleaned up by the garbage collector via owner references,
	// so there is nothing to do and nothing to report.
	//
	// Returning an error here would be wrong: errors get requeued with
	// backoff, and requeueing a deleted object retries forever.
	var home homev1alpha1.SmartHome
	if err := r.Get(ctx, req.NamespacedName, &home); err != nil {
		if apierrors.IsNotFound(err) {
			logger.Info("SmartHome is gone, nothing to do")
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	logger.Info("reconciling",
		"name", home.Name,
		"generation", home.Generation,
		"observedGeneration", home.Status.ObservedGeneration,
		"haVersion", home.Spec.HomeAssistant.Version,
		"zigbee", home.Spec.Zigbee != nil,
	)

	// PHASE 2 goes here. Each of these is "build the object I want, then
	// create-or-update it", and each sets an owner reference so deleting the
	// SmartHome deletes everything it created:
	//
	//   if err := r.reconcileBroker(ctx, &home); err != nil { ... }
	//   if err := r.reconcileHomeAssistant(ctx, &home); err != nil { ... }
	//   if err := r.reconcileZigbee(ctx, &home); err != nil { ... }
	//
	// Note the third one has to handle the absent case: if Spec.Zigbee is nil
	// and a bridge exists, delete it. A reconciler that only ever creates is
	// half a reconciler.

	if err := r.setReady(ctx, &home, true, "Reconciled", "all components reconciled"); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

// setReady updates the Ready condition and observedGeneration.
//
// Status is a subresource, so this writes only .status and cannot accidentally
// clobber the user's spec. That separation is why the CRD was generated with
// the status subresource enabled — without it, a status write is a full object
// write and races with whoever is editing the spec.
func (r *SmartHomeReconciler) setReady(ctx context.Context, home *homev1alpha1.SmartHome, ready bool, reason, msg string) error {
	status := metav1.ConditionFalse
	if ready {
		status = metav1.ConditionTrue
	}

	cond := metav1.Condition{
		Type:               "Ready",
		Status:             status,
		Reason:             reason,
		Message:            msg,
		ObservedGeneration: home.Generation,
	}

	// SetStatusCondition only bumps LastTransitionTime when Status actually
	// changes, so an unchanged condition is not rewritten. That matters: a
	// status write triggers a watch event, which triggers another reconcile.
	// Write status unconditionally on every pass and you build yourself an
	// infinite loop that looks like a busy controller.
	meta := &home.Status.Conditions
	setStatusCondition(meta, cond)
	home.Status.ObservedGeneration = home.Generation

	if err := r.Status().Update(ctx, home); err != nil {
		return fmt.Errorf("updating status: %w", err)
	}
	return nil
}

// setStatusCondition is apimachinery's meta.SetStatusCondition. Import
// "k8s.io/apimachinery/pkg/api/meta" and call meta.SetStatusCondition instead
// of keeping this shim — it is here only to keep the import list obvious.
func setStatusCondition(conditions *[]metav1.Condition, newCond metav1.Condition) {
	for i := range *conditions {
		if (*conditions)[i].Type != newCond.Type {
			continue
		}
		if (*conditions)[i].Status != newCond.Status {
			newCond.LastTransitionTime = metav1.Now()
		} else {
			newCond.LastTransitionTime = (*conditions)[i].LastTransitionTime
		}
		(*conditions)[i] = newCond
		return
	}
	newCond.LastTransitionTime = metav1.Now()
	*conditions = append(*conditions, newCond)
}

// SetupWithManager wires the controller into the manager.
func (r *SmartHomeReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&homev1alpha1.SmartHome{}).
		// PHASE 2: add Owns() for each type you create. Owns() means "watch
		// these, and when one changes, reconcile the SmartHome that owns it."
		// This is what makes the system self-healing: someone deletes your
		// Deployment by hand, the watch fires, you reconcile, you recreate it.
		//
		//   Owns(&appsv1.Deployment{}).
		//   Owns(&corev1.Service{}).
		//   Owns(&corev1.PersistentVolumeClaim{}).
		Complete(r)
}
