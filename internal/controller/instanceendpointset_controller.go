package controller

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	workloadv1alpha1 "github.com/rezzell/workload-endpoint-controller/api/v1alpha1"
)

const (
	managedByLabelKey       = "app.kubernetes.io/managed-by"
	managedByLabelValue     = "workload-endpoint-controller"
	instanceSetNameLabelKey = "workload.rezzell.com/instance-endpoint-set"
	indexLabelKey           = "workload.rezzell.com/index"
	conditionReady          = "Ready"
	conditionDegraded       = "Degraded"
	conditionReconcileError = "ReconcileError"
)

var (
	routeGVK     = schema.GroupVersionKind{Group: "route.openshift.io", Version: "v1", Kind: "Route"}
	routeListGVK = schema.GroupVersionKind{Group: "route.openshift.io", Version: "v1", Kind: "RouteList"}
)

type InstanceEndpointSetReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=workload.rezzell.com,resources=instanceendpointsets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=workload.rezzell.com,resources=instanceendpointsets/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=workload.rezzell.com,resources=instanceendpointsets/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=services;endpoints,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=route.openshift.io,resources=routes,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps,resources=statefulsets;daemonsets,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=pods;nodes,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch
// +kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=coordination.k8s.io,resources=leases,verbs=get;list;watch;create;update;patch;delete

type endpointPlan struct {
	Index     int32
	Host      string
	SvcName   string
	RouteName string
	PodName   string
	PodIP     string
	Ready     bool
	Phase     string
}

func (r *InstanceEndpointSetReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	ies := &workloadv1alpha1.InstanceEndpointSet{}
	if err := r.Get(ctx, req.NamespacedName, ies); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	workloadNS := ies.Spec.WorkloadRef.Namespace
	if workloadNS == "" {
		workloadNS = ies.Namespace
	}
	if workloadNS != ies.Namespace {
		return r.failStatus(ctx, ies, fmt.Errorf("workloadRef.namespace must match resource namespace in v1"))
	}

	if err := r.validateSpec(ctx, ies, workloadNS); err != nil {
		return r.failStatus(ctx, ies, err)
	}

	plans, err := r.buildEndpointPlans(ctx, ies, workloadNS)
	if err != nil {
		return r.failStatus(ctx, ies, err)
	}

	var readyCount int32
	for _, plan := range plans {
		if err := r.ensureService(ctx, ies, workloadNS, plan); err != nil {
			return r.failStatus(ctx, ies, err)
		}
		if ies.Spec.WorkloadRef.Kind == workloadv1alpha1.WorkloadKindDaemonSet {
			if err := r.ensureEndpoints(ctx, ies, workloadNS, plan); err != nil {
				return r.failStatus(ctx, ies, err)
			}
		}
		if err := r.ensureRoute(ctx, ies, workloadNS, plan); err != nil {
			return r.failStatus(ctx, ies, err)
		}
		if plan.Ready {
			readyCount++
		}
	}

	if ies.Spec.Cleanup.DeleteStale {
		if err := r.cleanupStale(ctx, ies, workloadNS, plans); err != nil {
			return r.failStatus(ctx, ies, err)
		}
	}

	statusEndpoints := make([]workloadv1alpha1.EndpointStatus, 0, len(plans))
	for _, p := range plans {
		statusEndpoints = append(statusEndpoints, workloadv1alpha1.EndpointStatus{
			Index:       p.Index,
			Host:        p.Host,
			ServiceName: p.SvcName,
			RouteName:   p.RouteName,
			Phase:       p.Phase,
		})
	}

	ies.Status.ObservedGeneration = ies.Generation
	ies.Status.DesiredInstances = int32(len(plans))
	ies.Status.ReadyInstances = readyCount
	ies.Status.Endpoints = statusEndpoints
	ies.Status.Conditions = upsertCondition(ies.Status.Conditions, metav1.Condition{
		Type:               conditionReady,
		Status:             metav1.ConditionTrue,
		Reason:             "Reconciled",
		Message:            "Instance endpoints reconciled",
		LastTransitionTime: metav1.Now(),
	})
	ies.Status.Conditions = upsertCondition(ies.Status.Conditions, metav1.Condition{
		Type:               conditionDegraded,
		Status:             boolToCondition(readyCount < int32(len(plans))),
		Reason:             "BackendAvailability",
		Message:            fmt.Sprintf("ready backends: %d/%d", readyCount, len(plans)),
		LastTransitionTime: metav1.Now(),
	})
	ies.Status.Conditions = upsertCondition(ies.Status.Conditions, metav1.Condition{
		Type:               conditionReconcileError,
		Status:             metav1.ConditionFalse,
		Reason:             "None",
		Message:            "no reconcile error",
		LastTransitionTime: metav1.Now(),
	})
	if err := r.Status().Update(ctx, ies); err != nil {
		return ctrl.Result{}, err
	}

	logger.Info("reconciled instance endpoints", "count", len(plans), "ready", readyCount)
	return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
}

func (r *InstanceEndpointSetReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&workloadv1alpha1.InstanceEndpointSet{}).
		Owns(&corev1.Service{}).
		Owns(&corev1.Endpoints{}).
		Complete(r)
}

func (r *InstanceEndpointSetReconciler) validateSpec(ctx context.Context, ies *workloadv1alpha1.InstanceEndpointSet, workloadNS string) error {
	if ies.Spec.RouteTemplate.BaseHost == "" {
		return fmt.Errorf("routeTemplate.baseHost is required")
	}
	if ies.Spec.Strategy.Mode == workloadv1alpha1.StrategyModeStaticCount && (ies.Spec.Strategy.Count == nil || *ies.Spec.Strategy.Count <= 0) {
		return fmt.Errorf("strategy.count must be > 0 for StaticCount")
	}
	if ies.Spec.WorkloadRef.Kind == workloadv1alpha1.WorkloadKindStatefulSet && ies.Spec.Strategy.Mode == workloadv1alpha1.StrategyModeFollowNodes {
		return fmt.Errorf("StatefulSet workloads do not support FollowNodes strategy")
	}
	return nil
}

func (r *InstanceEndpointSetReconciler) buildEndpointPlans(ctx context.Context, ies *workloadv1alpha1.InstanceEndpointSet, ns string) ([]endpointPlan, error) {
	servicePrefix := ies.Spec.ServiceTemplate.NamePrefix
	if servicePrefix == "" {
		servicePrefix = "instance-web-"
	}
	routePrefix := ies.Spec.RouteTemplate.NamePrefix
	if routePrefix == "" {
		routePrefix = "instance-web-"
	}

	switch ies.Spec.WorkloadRef.Kind {
	case workloadv1alpha1.WorkloadKindStatefulSet:
		return r.buildStatefulSetPlans(ctx, ies, ns, servicePrefix, routePrefix)
	case workloadv1alpha1.WorkloadKindDaemonSet:
		return r.buildDaemonSetPlans(ctx, ies, ns, servicePrefix, routePrefix)
	default:
		return nil, fmt.Errorf("unsupported workload kind %q", ies.Spec.WorkloadRef.Kind)
	}
}

func (r *InstanceEndpointSetReconciler) buildStatefulSetPlans(ctx context.Context, ies *workloadv1alpha1.InstanceEndpointSet, ns, svcPrefix, routePrefix string) ([]endpointPlan, error) {
	count := int32(0)
	if ies.Spec.Strategy.Count != nil {
		count = *ies.Spec.Strategy.Count
	}
	plans := make([]endpointPlan, 0, count)
	for i := int32(0); i < count; i++ {
		podName := fmt.Sprintf("%s-%d", ies.Spec.WorkloadRef.Name, i)
		host := fmt.Sprintf("%d.%s", i, ies.Spec.RouteTemplate.BaseHost)
		p := endpointPlan{
			Index:     i,
			Host:      host,
			SvcName:   fmt.Sprintf("%s%d", svcPrefix, i),
			RouteName: fmt.Sprintf("%s%d", routePrefix, i),
			PodName:   podName,
			Phase:     "BackendMissing",
		}
		pod := &corev1.Pod{}
		err := r.Get(ctx, types.NamespacedName{Namespace: ns, Name: podName}, pod)
		if err == nil {
			p.PodIP = pod.Status.PodIP
			p.Ready = isPodReady(pod)
			if p.Ready {
				p.Phase = "Ready"
			}
		} else if !errors.IsNotFound(err) {
			return nil, err
		}
		plans = append(plans, p)
	}
	return plans, nil
}

func (r *InstanceEndpointSetReconciler) buildDaemonSetPlans(ctx context.Context, ies *workloadv1alpha1.InstanceEndpointSet, ns, svcPrefix, routePrefix string) ([]endpointPlan, error) {
	ds := &appsv1.DaemonSet{}
	if err := r.Get(ctx, types.NamespacedName{Namespace: ns, Name: ies.Spec.WorkloadRef.Name}, ds); err != nil {
		return nil, err
	}

	selector, err := metav1.LabelSelectorAsSelector(ds.Spec.Selector)
	if err != nil {
		return nil, err
	}
	podList := &corev1.PodList{}
	if err := r.List(ctx, podList, &client.ListOptions{Namespace: ns, LabelSelector: selector}); err != nil {
		return nil, err
	}
	pods := make([]corev1.Pod, 0, len(podList.Items))
	for _, p := range podList.Items {
		if p.DeletionTimestamp == nil {
			pods = append(pods, p)
		}
	}
	sort.Slice(pods, func(i, j int) bool { return pods[i].Name < pods[j].Name })

	var desired int32
	switch ies.Spec.Strategy.Mode {
	case workloadv1alpha1.StrategyModeFollowNodes:
		nodes, err := r.listEligibleNodes(ctx, ies.Spec.Strategy.NodeSelector)
		if err != nil {
			return nil, err
		}
		desired = int32(len(nodes))
	case workloadv1alpha1.StrategyModeStaticCount:
		if ies.Spec.Strategy.Count == nil {
			return nil, fmt.Errorf("strategy.count required for StaticCount")
		}
		desired = minInt32(*ies.Spec.Strategy.Count, int32(len(pods)))
	default:
		return nil, fmt.Errorf("unsupported strategy mode %q", ies.Spec.Strategy.Mode)
	}

	plans := make([]endpointPlan, 0, desired)
	for i := int32(0); i < desired; i++ {
		host := fmt.Sprintf("%d.%s", i, ies.Spec.RouteTemplate.BaseHost)
		p := endpointPlan{
			Index:     i,
			Host:      host,
			SvcName:   fmt.Sprintf("%s%d", svcPrefix, i),
			RouteName: fmt.Sprintf("%s%d", routePrefix, i),
			Phase:     "BackendMissing",
		}
		if int(i) < len(pods) {
			pod := pods[i]
			p.PodName = pod.Name
			p.PodIP = pod.Status.PodIP
			p.Ready = isPodReady(&pod)
			if p.Ready {
				p.Phase = "Ready"
			}
		}
		plans = append(plans, p)
	}
	return plans, nil
}

func (r *InstanceEndpointSetReconciler) ensureService(ctx context.Context, ies *workloadv1alpha1.InstanceEndpointSet, ns string, plan endpointPlan) error {
	port := ies.Spec.ServiceTemplate.Port
	if port == 0 {
		port = 7396
	}
	targetPort := ies.Spec.ServiceTemplate.TargetPort
	if targetPort == 0 {
		targetPort = 7396
	}

	svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: plan.SvcName, Namespace: ns}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
		svc.Labels = managedLabels(ies, plan.Index)
		if ies.Spec.WorkloadRef.Kind == workloadv1alpha1.WorkloadKindStatefulSet {
			svc.Spec.Selector = map[string]string{"statefulset.kubernetes.io/pod-name": plan.PodName}
		} else {
			svc.Spec.Selector = nil
		}
		svc.Spec.Ports = []corev1.ServicePort{{
			Name:       "web",
			Port:       port,
			TargetPort: intstr.FromInt32(targetPort),
			Protocol:   corev1.ProtocolTCP,
		}}
		if ns == ies.Namespace {
			_ = controllerutil.SetControllerReference(ies, svc, r.Scheme)
		}
		return nil
	})
	return err
}

func (r *InstanceEndpointSetReconciler) ensureEndpoints(ctx context.Context, ies *workloadv1alpha1.InstanceEndpointSet, ns string, plan endpointPlan) error {
	targetPort := ies.Spec.ServiceTemplate.TargetPort
	if targetPort == 0 {
		targetPort = 7396
	}
	eps := &corev1.Endpoints{ObjectMeta: metav1.ObjectMeta{Name: plan.SvcName, Namespace: ns}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, eps, func() error {
		eps.Labels = managedLabels(ies, plan.Index)
		subset := corev1.EndpointSubset{
			Ports: []corev1.EndpointPort{{
				Name:     "web",
				Port:     targetPort,
				Protocol: corev1.ProtocolTCP,
			}},
		}
		if plan.PodIP != "" {
			subset.Addresses = []corev1.EndpointAddress{{IP: plan.PodIP}}
		}
		eps.Subsets = []corev1.EndpointSubset{subset}
		if ns == ies.Namespace {
			_ = controllerutil.SetControllerReference(ies, eps, r.Scheme)
		}
		return nil
	})
	return err
}

func (r *InstanceEndpointSetReconciler) ensureRoute(ctx context.Context, ies *workloadv1alpha1.InstanceEndpointSet, ns string, plan endpointPlan) error {
	routeList := &unstructured.UnstructuredList{}
	routeList.SetGroupVersionKind(routeListGVK)
	if err := r.List(ctx, routeList, client.InNamespace(ns)); err != nil {
		return err
	}
	for _, rt := range routeList.Items {
		host, _, _ := unstructured.NestedString(rt.Object, "spec", "host")
		labels := rt.GetLabels()
		if host == plan.Host && rt.GetName() != plan.RouteName && labels[managedByLabelKey] != managedByLabelValue {
			return fmt.Errorf("host collision for %q with existing route %q", plan.Host, rt.GetName())
		}
	}

	termination := "edge"
	if ies.Spec.RouteTemplate.TLSTermination != "" {
		termination = string(ies.Spec.RouteTemplate.TLSTermination)
	}
	insecurePolicy := "Redirect"
	if ies.Spec.RouteTemplate.InsecurePolicy != "" {
		insecurePolicy = string(ies.Spec.RouteTemplate.InsecurePolicy)
	}

	route := &unstructured.Unstructured{}
	route.SetGroupVersionKind(routeGVK)
	route.SetName(plan.RouteName)
	route.SetNamespace(ns)
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, route, func() error {
		route.SetLabels(managedLabels(ies, plan.Index))
		spec := map[string]any{
			"host": plan.Host,
			"to": map[string]any{
				"kind":   "Service",
				"name":   plan.SvcName,
				"weight": int64(100),
			},
			"port": map[string]any{
				"targetPort": "web",
			},
			"tls": map[string]any{
				"termination":                   termination,
				"insecureEdgeTerminationPolicy": insecurePolicy,
			},
			"wildcardPolicy": "None",
		}
		if err := unstructured.SetNestedMap(route.Object, spec, "spec"); err != nil {
			return err
		}
		if ns == ies.Namespace {
			_ = controllerutil.SetControllerReference(ies, route, r.Scheme)
		}
		return nil
	})
	return err
}

func (r *InstanceEndpointSetReconciler) cleanupStale(ctx context.Context, ies *workloadv1alpha1.InstanceEndpointSet, ns string, desired []endpointPlan) error {
	keep := map[string]struct{}{}
	for _, d := range desired {
		keep[d.SvcName] = struct{}{}
		keep[d.RouteName] = struct{}{}
	}

	svcList := &corev1.ServiceList{}
	if err := r.List(ctx, svcList, client.InNamespace(ns), client.MatchingLabels(map[string]string{
		managedByLabelKey:       managedByLabelValue,
		instanceSetNameLabelKey: ies.Name,
	})); err != nil {
		return err
	}
	for _, s := range svcList.Items {
		if _, ok := keep[s.Name]; !ok {
			if err := r.Delete(ctx, &s); client.IgnoreNotFound(err) != nil {
				return err
			}
		}
	}

	epsList := &corev1.EndpointsList{}
	if err := r.List(ctx, epsList, client.InNamespace(ns), client.MatchingLabels(map[string]string{
		managedByLabelKey:       managedByLabelValue,
		instanceSetNameLabelKey: ies.Name,
	})); err != nil {
		return err
	}
	for _, e := range epsList.Items {
		if _, ok := keep[e.Name]; !ok {
			if err := r.Delete(ctx, &e); client.IgnoreNotFound(err) != nil {
				return err
			}
		}
	}

	routeList := &unstructured.UnstructuredList{}
	routeList.SetGroupVersionKind(routeListGVK)
	if err := r.List(ctx, routeList, client.InNamespace(ns), client.MatchingLabels(map[string]string{
		managedByLabelKey:       managedByLabelValue,
		instanceSetNameLabelKey: ies.Name,
	})); err != nil {
		return err
	}
	for _, rt := range routeList.Items {
		if _, ok := keep[rt.GetName()]; !ok {
			if err := r.Delete(ctx, &rt); client.IgnoreNotFound(err) != nil {
				return err
			}
		}
	}
	return nil
}

func (r *InstanceEndpointSetReconciler) listEligibleNodes(ctx context.Context, nodeSelector map[string]string) ([]corev1.Node, error) {
	nodeList := &corev1.NodeList{}
	var opts []client.ListOption
	if len(nodeSelector) > 0 {
		opts = append(opts, client.MatchingLabels(nodeSelector))
	}
	if err := r.List(ctx, nodeList, opts...); err != nil {
		return nil, err
	}
	nodes := make([]corev1.Node, 0, len(nodeList.Items))
	for _, n := range nodeList.Items {
		if n.Spec.Unschedulable {
			continue
		}
		nodes = append(nodes, n)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Name < nodes[j].Name })
	return nodes, nil
}

func (r *InstanceEndpointSetReconciler) failStatus(ctx context.Context, ies *workloadv1alpha1.InstanceEndpointSet, err error) (ctrl.Result, error) {
	ies.Status.ObservedGeneration = ies.Generation
	ies.Status.Conditions = upsertCondition(ies.Status.Conditions, metav1.Condition{
		Type:               conditionReconcileError,
		Status:             metav1.ConditionTrue,
		Reason:             "Error",
		Message:            err.Error(),
		LastTransitionTime: metav1.Now(),
	})
	_ = r.Status().Update(ctx, ies)
	return ctrl.Result{RequeueAfter: 20 * time.Second}, err
}

func managedLabels(ies *workloadv1alpha1.InstanceEndpointSet, index int32) map[string]string {
	return map[string]string{
		managedByLabelKey:       managedByLabelValue,
		instanceSetNameLabelKey: ies.Name,
		indexLabelKey:           strconv.Itoa(int(index)),
	}
}

func isPodReady(p *corev1.Pod) bool {
	if p == nil || p.DeletionTimestamp != nil {
		return false
	}
	if p.Status.PodIP == "" {
		return false
	}
	for _, cond := range p.Status.Conditions {
		if cond.Type == corev1.PodReady && cond.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

func upsertCondition(conds []metav1.Condition, cond metav1.Condition) []metav1.Condition {
	out := make([]metav1.Condition, 0, len(conds))
	found := false
	for _, c := range conds {
		if c.Type == cond.Type {
			found = true
			out = append(out, cond)
			continue
		}
		out = append(out, c)
	}
	if !found {
		out = append(out, cond)
	}
	sort.Slice(out, func(i, j int) bool { return strings.Compare(out[i].Type, out[j].Type) < 0 })
	return out
}

func boolToCondition(v bool) metav1.ConditionStatus {
	if v {
		return metav1.ConditionTrue
	}
	return metav1.ConditionFalse
}

func minInt32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

func int32Ptr(v int32) *int32 {
	return &v
}
