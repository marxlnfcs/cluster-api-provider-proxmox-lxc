/*
Copyright 2023-2026 IONOS Cloud.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"maps"
	"time"

	"github.com/go-logr/logr"
	"github.com/pkg/errors"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"k8s.io/klog/v2"
	"k8s.io/utils/ptr"

	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util"
	"sigs.k8s.io/cluster-api/util/annotations"
	"sigs.k8s.io/cluster-api/util/conditions"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlutil "sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	infrav1 "github.com/ethalium/cluster-api-provider-proxmox-lxc/api/v1alpha1"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/internal/service/lxcservice"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/pkg/kubernetes/ipam"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/pkg/proxmox"
	"github.com/ethalium/cluster-api-provider-proxmox-lxc/pkg/scope"
)

// ProxmoxLxcMachineReconciler reconciles a ProxmoxLxcMachine object.
type ProxmoxLxcMachineReconciler struct {
	client.Client
	APIReader     client.Reader
	Scheme        *runtime.Scheme
	Recorder      record.EventRecorder
	ProxmoxClient proxmox.Client
}

// SetupWithManager sets up the controller with the Manager.
func (r *ProxmoxLxcMachineReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&infrav1.ProxmoxLxcMachine{}).
		Watches(
			&clusterv1.Machine{},
			handler.EnqueueRequestsFromMapFunc(util.MachineToInfrastructureMapFunc(infrav1.GroupVersion.WithKind(infrav1.ProxmoxLxcMachineKind))),
		).
		Complete(r)
}

// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=proxmoxlxcmachines,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=proxmoxlxcmachines/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=proxmoxlxcmachines/finalizers,verbs=update
// +kubebuilder:rbac:groups=cluster.x-k8s.io,resources=machines;machines/status,verbs=get;list;watch;patch
// +kubebuilder:rbac:groups="",resources=secrets;,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=events,verbs=get;list;watch;create;update;patch

// +kubebuilder:rbac:groups=ipam.cluster.x-k8s.io,resources=ipaddresses,verbs=get;list;watch
// +kubebuilder:rbac:groups=ipam.cluster.x-k8s.io,resources=ipaddressclaims,verbs=get;list;watch;create;update;delete

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.14.4/pkg/reconcile
func (r *ProxmoxLxcMachineReconciler) Reconcile(ctx context.Context, req ctrl.Request) (_ ctrl.Result, reterr error) {
	logger := log.FromContext(ctx)

	// Fetch the ProxmoxLxcMachine instance.
	proxmoxMachine := &infrav1.ProxmoxLxcMachine{}
	reader := r.APIReader
	if reader == nil {
		reader = r.Client
	}
	err := reader.Get(ctx, req.NamespacedName, proxmoxMachine)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	deleting := !proxmoxMachine.DeletionTimestamp.IsZero()
	if deleting && proxmoxMachine.Status.LXC == nil {
		// Objects from the former provider have no container ownership record.
		if ctrlutil.RemoveFinalizer(proxmoxMachine, infrav1.MachineFinalizer) {
			return ctrl.Result{}, r.Update(ctx, proxmoxMachine)
		}
		return ctrl.Result{}, nil
	}

	// Fetch the Machine.
	machine, err := util.GetOwnerMachine(ctx, r.Client, proxmoxMachine.ObjectMeta)
	if err != nil {
		return ctrl.Result{}, err
	}
	if machine == nil {
		if !deleting {
			return ctrl.Result{}, nil
		}
		// The owner Machine may already be gone during foreground deletion.
		machine = &clusterv1.Machine{ObjectMeta: metav1.ObjectMeta{
			Namespace: proxmoxMachine.Namespace,
			Labels:    proxmoxMachine.Labels,
		}}
	}

	logger = logger.WithValues("machine", klog.KObj(machine))

	// Fetch the Cluster.
	cluster, err := util.GetClusterFromMetadata(ctx, r.Client, machine.ObjectMeta)
	if err != nil {
		if deleting {
			return ctrl.Result{}, errors.Wrap(err, "could not resolve cluster credentials for LXC deletion")
		}
		logger.Info("Machine is missing cluster label or cluster does not exist")
		return ctrl.Result{RequeueAfter: infrav1.DefaultReconcilerRequeue}, nil
	}

	if annotations.IsPaused(cluster, proxmoxMachine) {
		logger.Info("ProxmoxLxcMachine or linked Cluster is marked as paused, not reconciling")
		return ctrl.Result{}, nil
	}

	logger = logger.WithValues("cluster", klog.KObj(cluster))

	infraCluster, err := r.getInfraCluster(ctx, &logger, cluster, proxmoxMachine)
	if err != nil {
		return ctrl.Result{}, errors.Errorf("error getting infra provider cluster or control plane object: %v", err)
	}
	if infraCluster == nil {
		logger.Info("ProxmoxLxcCluster is not ready yet")
		return ctrl.Result{RequeueAfter: infrav1.DefaultReconcilerRequeue}, nil
	}

	// Create the machine scope
	machineScope, err := scope.NewMachineScope(scope.MachineScopeParams{
		Client:            r.Client,
		APIReader:         reader,
		Cluster:           cluster,
		Machine:           machine,
		InfraCluster:      infraCluster,
		ProxmoxLxcMachine: proxmoxMachine,
		IPAMHelper:        ipam.NewHelper(r.Client, infraCluster.ProxmoxLxcCluster),
		Logger:            &logger,
	})
	if err != nil {
		logger.Error(err, "failed to create scope")
		return ctrl.Result{}, err
	}

	// Always close the scope when exiting this function, so we can persist any ProxmoxLxcMachine changes.
	defer func() {
		if err := machineScope.Close(); err != nil && reterr == nil {
			reterr = err
		}
	}()

	if !proxmoxMachine.ObjectMeta.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, machineScope)
	}

	return r.reconcileNormal(ctx, machineScope)
}

func (r *ProxmoxLxcMachineReconciler) reconcileDelete(ctx context.Context, machineScope *scope.MachineScope) (ctrl.Result, error) {
	pm := machineScope.ProxmoxLxcMachine
	setContainerCondition(pm, metav1.ConditionFalse, clusterv1.DeletingReason, "")
	removed, err := lxcservice.Delete(ctx, machineScope)
	if err != nil {
		setContainerCondition(pm, metav1.ConditionFalse, "ContainerDeletionFailed", err.Error())
		return ctrl.Result{}, err
	}
	if !removed {
		return ctrl.Result{RequeueAfter: infrav1.DefaultReconcilerRequeue}, nil
	}
	ctrlutil.RemoveFinalizer(pm, infrav1.MachineFinalizer)
	return ctrl.Result{}, nil
}

func (r *ProxmoxLxcMachineReconciler) reconcileNormal(ctx context.Context, machineScope *scope.MachineScope) (reconcile.Result, error) {
	pm := machineScope.ProxmoxLxcMachine
	wait := ctrl.Result{RequeueAfter: infrav1.DefaultReconcilerRequeue}
	if pm.Spec.LXC == nil {
		setContainerCondition(pm, metav1.ConditionFalse, "LXCConfigurationMissing", "Create a replacement machine with spec.lxc for LXC provisioning")
		return ctrl.Result{}, nil
	}
	if !ptr.Deref(machineScope.Cluster.Status.Initialization.InfrastructureProvisioned, false) {
		setContainerCondition(pm, metav1.ConditionFalse, clusterv1.WaitingForClusterInfrastructureReadyReason, "")
		return wait, nil
	}
	if !ptr.Deref(pm.Status.Initialization.Provisioned, false) && machineScope.Machine.Spec.Bootstrap.DataSecretName == nil {
		setContainerCondition(pm, metav1.ConditionFalse, clusterv1.WaitingForBootstrapDataReason, "")
		return wait, nil
	}
	if ctrlutil.AddFinalizer(pm, infrav1.MachineFinalizer) {
		return wait, nil
	}

	reader := r.APIReader
	if reader == nil {
		reader = r.Client
	}
	ready, err := lxcservice.Reconcile(ctx, machineScope, reader, lxcservice.SSHBootstrapper{})
	if err != nil {
		setContainerCondition(pm, metav1.ConditionFalse, "ContainerReconcileFailed", err.Error())
		return ctrl.Result{}, err
	}
	if !ready {
		setContainerCondition(pm, metav1.ConditionFalse, "WaitingForContainer", "Waiting for LXC provisioning, cloud-init, or network readiness")
		return wait, nil
	}

	labels := map[string]string{}
	maps.Copy(labels, pm.Labels)
	labels[infrav1.ProxmoxZoneLabel] = ptr.Deref(pm.Spec.Network.Zone, "default")
	pm.SetLabels(labels)
	machineScope.SetReady()
	setContainerCondition(pm, metav1.ConditionTrue, clusterv1.ProvisionedReason, "")
	return ctrl.Result{RequeueAfter: time.Minute}, nil
}

func setContainerCondition(pm *infrav1.ProxmoxLxcMachine, status metav1.ConditionStatus, reason, message string) {
	conditions.Set(pm, metav1.Condition{
		Type:    infrav1.ProxmoxLxcMachineContainerProvisionedCondition,
		Status:  status,
		Reason:  reason,
		Message: message,
	})
}

func (r *ProxmoxLxcMachineReconciler) getInfraCluster(ctx context.Context, logger *logr.Logger, cluster *clusterv1.Cluster, proxmoxMachine *infrav1.ProxmoxLxcMachine) (*scope.ClusterScope, error) {
	if cluster.Spec.InfrastructureRef.APIGroup != infrav1.GroupVersion.Group || cluster.Spec.InfrastructureRef.Kind != infrav1.ProxmoxLxcClusterKind {
		return nil, errors.New("owner Cluster does not reference a CAPLXC ProxmoxLxcCluster")
	}
	var clusterScope *scope.ClusterScope
	var err error

	proxmoxCluster := &infrav1.ProxmoxLxcCluster{}

	infraClusterName := client.ObjectKey{
		Namespace: proxmoxMachine.Namespace,
		Name:      cluster.Spec.InfrastructureRef.Name,
	}

	if err := r.Client.Get(ctx, infraClusterName, proxmoxCluster); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}

	// Create the cluster scope
	clusterScope, err = scope.NewClusterScope(scope.ClusterScopeParams{
		Client:            r.Client,
		Logger:            logger,
		Cluster:           cluster,
		ProxmoxLxcCluster: proxmoxCluster,
		ControllerName:    "proxmoxlxcmachine",
		ProxmoxClient:     r.ProxmoxClient,
		IPAMHelper:        ipam.NewHelper(r.Client, proxmoxCluster),
	})
	if err != nil {
		return nil, err
	}

	return clusterScope, nil
}
