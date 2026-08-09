package core

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// This file holds the read-only "just list it" resources.

type ServiceInfo struct {
	Name       string `json:"name"`
	Namespace  string `json:"namespace"`
	Type       string `json:"type"`       // ClusterIP | NodePort | LoadBalancer | ExternalName
	ClusterIP  string `json:"clusterIP"`  // "" / "None" (headless) shown as-is
	ExternalIP string `json:"externalIP"` // LB ingress / external IPs / "<pending>" / ""
	Ports      string `json:"ports"`      // "80/TCP, 443:30443/TCP"
	Age        string `json:"age"`
	Context    string `json:"context"`
	Cluster    string `json:"cluster"`
}

// Services lists Services in the given namespace ("" = all namespaces).
func (s *Service) Services(ctx context.Context, namespace string) ([]ServiceInfo, error) {
	return listMapped(func(cont string) ([]corev1.Service, string, error) {
		list, err := s.clientset.CoreV1().Services(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(svc corev1.Service) ServiceInfo {
		return ServiceInfo{
			Name:       svc.Name,
			Namespace:  svc.Namespace,
			Type:       string(svc.Spec.Type),
			ClusterIP:  svc.Spec.ClusterIP,
			ExternalIP: externalIP(svc),
			Ports:      servicePorts(svc),
			Age:        formatAge(svc.CreationTimestamp.Time),
		}
	})
}

// externalIP renders the EXTERNAL-IP column the way kubectl does.
func externalIP(svc corev1.Service) string {
	var ips []string
	for _, ing := range svc.Status.LoadBalancer.Ingress {
		if ing.IP != "" {
			ips = append(ips, ing.IP)
		} else if ing.Hostname != "" {
			ips = append(ips, ing.Hostname)
		}
	}
	ips = append(ips, svc.Spec.ExternalIPs...)
	if len(ips) > 0 {
		return strings.Join(ips, ", ")
	}
	if svc.Spec.Type == corev1.ServiceTypeLoadBalancer {
		return "<pending>"
	}
	if svc.Spec.Type == corev1.ServiceTypeExternalName {
		return svc.Spec.ExternalName
	}
	return ""
}

// servicePorts renders the PORT(S) column.
func servicePorts(svc corev1.Service) string {
	parts := make([]string, 0, len(svc.Spec.Ports))
	for _, p := range svc.Spec.Ports {
		if p.NodePort != 0 {
			parts = append(parts, fmt.Sprintf("%d:%d/%s", p.Port, p.NodePort, p.Protocol))
		} else {
			parts = append(parts, fmt.Sprintf("%d/%s", p.Port, p.Protocol))
		}
	}
	return strings.Join(parts, ", ")
}

type ConfigMapInfo struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Keys      int    `json:"keys"` // number of data + binaryData entries (kubectl's DATA column)
	Age       string `json:"age"`
	Context   string `json:"context"`
	Cluster   string `json:"cluster"`
}

// ConfigMaps lists ConfigMaps in the given namespace ("" = all namespaces).
func (s *Service) ConfigMaps(ctx context.Context, namespace string) ([]ConfigMapInfo, error) {
	return listMapped(func(cont string) ([]corev1.ConfigMap, string, error) {
		list, err := s.clientset.CoreV1().ConfigMaps(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(cm corev1.ConfigMap) ConfigMapInfo {
		return ConfigMapInfo{
			Name:      cm.Name,
			Namespace: cm.Namespace,
			Keys:      len(cm.Data) + len(cm.BinaryData),
			Age:       formatAge(cm.CreationTimestamp.Time),
		}
	})
}

type StatefulSetInfo struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	UID       string `json:"uid"`
	Ready     string `json:"ready"` // readyReplicas/desired, e.g. "2/3"
	Replicas  int32  `json:"replicas"`
	Age       string `json:"age"`
	Image     string `json:"image"` // first container image (quick reference)
	Context   string `json:"context"`
	Cluster   string `json:"cluster"`
}

// StatefulSets lists StatefulSets in the given namespace ("" = all namespaces).
func (s *Service) StatefulSets(ctx context.Context, namespace string) ([]StatefulSetInfo, error) {
	return listMapped(func(cont string) ([]appsv1.StatefulSet, string, error) {
		list, err := s.clientset.AppsV1().StatefulSets(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(st appsv1.StatefulSet) StatefulSetInfo {
		var desired int32
		if st.Spec.Replicas != nil {
			desired = *st.Spec.Replicas
		}
		image := ""
		if len(st.Spec.Template.Spec.Containers) > 0 {
			image = st.Spec.Template.Spec.Containers[0].Image
		}
		return StatefulSetInfo{
			Name:      st.Name,
			Namespace: st.Namespace,
			UID:       string(st.UID),
			Ready:     fmt.Sprintf("%d/%d", st.Status.ReadyReplicas, desired),
			Replicas:  desired,
			Age:       formatAge(st.CreationTimestamp.Time),
			Image:     image,
		}
	})
}

// ScaleStatefulSet sets a StatefulSet's desired replica count (0 = "stop").
func (s *Service) ScaleStatefulSet(ctx context.Context, namespace, name, uid string, replicas int32) error {
	if replicas < 0 {
		return fmt.Errorf("replica count must be 0 or greater, got %d", replicas)
	}
	scale, err := s.clientset.AppsV1().StatefulSets(namespace).GetScale(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if err = ensureUID("statefulset", name, uid, string(scale.UID)); err != nil {
		return err
	}
	scale.Spec.Replicas = replicas
	_, err = s.clientset.AppsV1().StatefulSets(namespace).UpdateScale(ctx, name, scale, metav1.UpdateOptions{})
	return err
}

func (s *Service) RestartStatefulSet(ctx context.Context, namespace, name, uid string) error {
	if uid != "" {
		st, err := s.clientset.AppsV1().StatefulSets(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		if err = ensureUID("statefulset", name, uid, string(st.UID)); err != nil {
			return err
		}
	}
	patch := fmt.Sprintf(
		`{"spec":{"template":{"metadata":{"annotations":{"kubectl.kubernetes.io/restartedAt":%q}}}}}`,
		time.Now().Format(time.RFC3339),
	)
	_, err := s.clientset.AppsV1().StatefulSets(namespace).Patch(
		ctx, name, types.StrategicMergePatchType, []byte(patch), metav1.PatchOptions{},
	)
	return err
}

func (s *Service) DeleteStatefulSet(ctx context.Context, namespace, name, uid string) error {
	return s.clientset.AppsV1().StatefulSets(namespace).Delete(ctx, name, deleteOptionsForUID(uid))
}

type DaemonSetInfo struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	UID       string `json:"uid"`
	Desired   int32  `json:"desired"`   // desiredNumberScheduled
	Current   int32  `json:"current"`   // currentNumberScheduled
	Ready     int32  `json:"ready"`     // numberReady
	UpToDate  int32  `json:"upToDate"`  // updatedNumberScheduled
	Available int32  `json:"available"` // numberAvailable
	Age       string `json:"age"`
	Image     string `json:"image"` // first container image (quick reference)
	Context   string `json:"context"`
	Cluster   string `json:"cluster"`
}

// DaemonSets lists DaemonSets in the given namespace ("" = all namespaces).
func (s *Service) DaemonSets(ctx context.Context, namespace string) ([]DaemonSetInfo, error) {
	return listMapped(func(cont string) ([]appsv1.DaemonSet, string, error) {
		list, err := s.clientset.AppsV1().DaemonSets(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(ds appsv1.DaemonSet) DaemonSetInfo {
		image := ""
		if len(ds.Spec.Template.Spec.Containers) > 0 {
			image = ds.Spec.Template.Spec.Containers[0].Image
		}
		return DaemonSetInfo{
			Name:      ds.Name,
			Namespace: ds.Namespace,
			UID:       string(ds.UID),
			Desired:   ds.Status.DesiredNumberScheduled,
			Current:   ds.Status.CurrentNumberScheduled,
			Ready:     ds.Status.NumberReady,
			UpToDate:  ds.Status.UpdatedNumberScheduled,
			Available: ds.Status.NumberAvailable,
			Age:       formatAge(ds.CreationTimestamp.Time),
			Image:     image,
		}
	})
}

func (s *Service) RestartDaemonSet(ctx context.Context, namespace, name, uid string) error {
	if uid != "" {
		ds, err := s.clientset.AppsV1().DaemonSets(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		if err = ensureUID("daemonset", name, uid, string(ds.UID)); err != nil {
			return err
		}
	}
	patch := fmt.Sprintf(
		`{"spec":{"template":{"metadata":{"annotations":{"kubectl.kubernetes.io/restartedAt":%q}}}}}`,
		time.Now().Format(time.RFC3339),
	)
	_, err := s.clientset.AppsV1().DaemonSets(namespace).Patch(
		ctx, name, types.StrategicMergePatchType, []byte(patch), metav1.PatchOptions{},
	)
	return err
}

// SecretInfo is the UI-agnostic view of a Secret row.
type SecretInfo struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Age       string `json:"age"`
	Context   string `json:"context"`
	Cluster   string `json:"cluster"`
}

// Secrets lists Secrets in the given namespace using the Kubernetes metadata API.
func (s *Service) Secrets(ctx context.Context, namespace string) ([]SecretInfo, error) {
	if s.metadataClient == nil {
		return nil, errors.New("metadata client unavailable; refusing to list Secrets via the value-returning endpoint")
	}
	return listMapped(func(cont string) ([]metav1.PartialObjectMetadata, string, error) {
		list, err := s.metadataClient.Resource(secretsGVR).Namespace(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(sec metav1.PartialObjectMetadata) SecretInfo {
		return SecretInfo{
			Name:      sec.Name,
			Namespace: sec.Namespace,
			Age:       formatAge(sec.CreationTimestamp.Time),
		}
	})
}

type NodeInfo struct {
	Name             string `json:"name"`
	UID              string `json:"uid"`
	Unschedulable    bool   `json:"unschedulable"`
	Status           string `json:"status"`   // Ready | NotReady (+",SchedulingDisabled")
	Pressure         string `json:"pressure"` // active pressure conditions, e.g. "MemoryPressure,DiskPressure"; "" when none
	Roles            string `json:"roles"`    // "control-plane" / "<none>"
	Age              string `json:"age"`
	Version          string `json:"version"` // kubelet version
	InternalIP       string `json:"internalIP"`
	OSImage          string `json:"osImage"`
	KernelVersion    string `json:"kernelVersion"`
	ContainerRuntime string `json:"containerRuntime"`
	Context          string `json:"context"`
	Cluster          string `json:"cluster"`
}

func (s *Service) Nodes(ctx context.Context) ([]NodeInfo, error) {
	return listMapped(func(cont string) ([]corev1.Node, string, error) {
		list, err := s.clientset.CoreV1().Nodes().List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(n corev1.Node) NodeInfo {
		return NodeInfo{
			Name:             n.Name,
			UID:              string(n.UID),
			Unschedulable:    n.Spec.Unschedulable,
			Status:           nodeStatus(n),
			Pressure:         nodePressure(n),
			Roles:            nodeRoles(n),
			Age:              formatAge(n.CreationTimestamp.Time),
			Version:          n.Status.NodeInfo.KubeletVersion,
			InternalIP:       nodeInternalIP(n),
			OSImage:          n.Status.NodeInfo.OSImage,
			KernelVersion:    n.Status.NodeInfo.KernelVersion,
			ContainerRuntime: n.Status.NodeInfo.ContainerRuntimeVersion,
		}
	})
}

func (s *Service) SetNodeUnschedulable(ctx context.Context, name, uid string, unschedulable bool) error {
	node, err := s.clientset.CoreV1().Nodes().Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if err = ensureUID("node", name, uid, string(node.UID)); err != nil {
		return err
	}
	if node.Spec.Unschedulable == unschedulable {
		return nil
	}
	node = node.DeepCopy()
	node.Spec.Unschedulable = unschedulable
	_, err = s.clientset.CoreV1().Nodes().Update(ctx, node, metav1.UpdateOptions{})
	return err
}

// nodeStatus renders the STATUS column like kubectl.
func nodeStatus(node corev1.Node) string {
	// kubectl renders this column as a comma-joined list of tokens.
	parts := []string{string(NodeStatusUnknown)}
	for _, c := range node.Status.Conditions {
		if c.Type == corev1.NodeReady {
			if c.Status == corev1.ConditionTrue {
				parts[0] = string(NodeStatusReady)
			} else {
				parts[0] = string(NodeStatusNotReady)
			}
			break
		}
	}
	if node.Spec.Unschedulable {
		parts = append(parts, string(NodeStatusSchedulingDisabled))
	}
	return strings.Join(parts, ",")
}

// nodePressureTypes is the fixed render order for pressure conditions, so the
// column doesn't reshuffle between refreshes.
var nodePressureTypes = []corev1.NodeConditionType{
	corev1.NodeMemoryPressure,
	corev1.NodeDiskPressure,
	corev1.NodePIDPressure,
	corev1.NodeNetworkUnavailable,
}

// nodePressure lists the pressure conditions currently True on the node,
// e.g. "MemoryPressure,DiskPressure". Empty when the node reports no pressure.
func nodePressure(node corev1.Node) string {
	var active []string
	for _, t := range nodePressureTypes {
		for _, c := range node.Status.Conditions {
			if c.Type == t && c.Status == corev1.ConditionTrue {
				active = append(active, string(t))
				break
			}
		}
	}
	return strings.Join(active, ",")
}

const nodeRoleLabelPrefix = "node-role.kubernetes.io/"

// nodeRoles renders the ROLES column from the node-role.kubernetes.io/<role> labels.
func nodeRoles(node corev1.Node) string {
	var roles []string
	for k, v := range node.Labels {
		switch {
		case strings.HasPrefix(k, nodeRoleLabelPrefix):
			if role := strings.TrimPrefix(k, nodeRoleLabelPrefix); role != "" {
				roles = append(roles, role)
			}
		case k == "kubernetes.io/role" && v != "":
			roles = append(roles, v)
		}
	}
	sort.Strings(roles)
	if len(roles) == 0 {
		return "<none>"
	}
	return strings.Join(roles, ",")
}

func nodeInternalIP(node corev1.Node) string {
	for _, a := range node.Status.Addresses {
		if a.Type == corev1.NodeInternalIP {
			return a.Address
		}
	}
	return ""
}

// EndpointInfo is one backing address of a Service.
type EndpointInfo struct {
	Address  string `json:"address"`  // endpoint IP
	Ready    bool   `json:"ready"`    // ready vs not-ready subset
	Hostname string `json:"hostname"` // optional
	NodeName string `json:"nodeName"` // optional node the endpoint is on
	Target   string `json:"target"`   // target object as "Kind/name", e.g. "Pod/web-abc"
	Ports    string `json:"ports"`    // "http:8080/TCP, 9090/TCP"
}

func (s *Service) ServiceEndpoints(ctx context.Context, namespace, name string) ([]EndpointInfo, error) {
	// Bound the read like the table lists do: maxListItems EndpointSlices covers
	// any realistic Service (a slice holds ~100 endpoints) while keeping a
	// pathological fan-out from materializing without limit.
	slices, err := s.clientset.DiscoveryV1().EndpointSlices(namespace).List(ctx, metav1.ListOptions{
		LabelSelector: discoveryv1.LabelServiceName + "=" + name,
		Limit:         maxListItems,
	})
	if err != nil {
		return nil, err
	}
	out := make([]EndpointInfo, 0)
	for _, slice := range slices.Items {
		ports := endpointPorts(slice.Ports)
		for _, ep := range slice.Endpoints {
			// A nil Ready condition means "unknown".
			ready := ep.Conditions.Ready == nil || *ep.Conditions.Ready
			for _, addr := range ep.Addresses {
				out = append(out, endpointRow(ep, addr, ready, ports))
			}
		}
	}
	return out, nil
}

func endpointRow(ep discoveryv1.Endpoint, address string, ready bool, ports string) EndpointInfo {
	target := ""
	if ep.TargetRef != nil {
		target = ep.TargetRef.Kind + "/" + ep.TargetRef.Name
	}
	hostname := ""
	if ep.Hostname != nil {
		hostname = *ep.Hostname
	}
	nodeName := ""
	if ep.NodeName != nil {
		nodeName = *ep.NodeName
	}
	return EndpointInfo{
		Address:  address,
		Ready:    ready,
		Hostname: hostname,
		NodeName: nodeName,
		Target:   target,
		Ports:    ports,
	}
}

type PVCInfo struct {
	Name         string `json:"name"`
	Namespace    string `json:"namespace"`
	UID          string `json:"uid"`
	Status       string `json:"status"`      // Bound | Pending | Lost
	Volume       string `json:"volume"`      // bound PV name, "" while Pending
	Capacity     string `json:"capacity"`    // granted storage, e.g. "10Gi"
	AccessModes  string `json:"accessModes"` // "RWO", "RWX", ... comma-joined
	StorageClass string `json:"storageClass"`
	Age          string `json:"age"`
	Context      string `json:"context"`
	Cluster      string `json:"cluster"`
}

// PersistentVolumeClaims lists PVCs in the given namespace ("" = all namespaces).
func (s *Service) PersistentVolumeClaims(ctx context.Context, namespace string) ([]PVCInfo, error) {
	return listMapped(func(cont string) ([]corev1.PersistentVolumeClaim, string, error) {
		list, err := s.clientset.CoreV1().PersistentVolumeClaims(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(pvc corev1.PersistentVolumeClaim) PVCInfo {
		capacity := ""
		if storage, ok := pvc.Status.Capacity[corev1.ResourceStorage]; ok {
			capacity = storage.String()
		}
		storageClass := ""
		if pvc.Spec.StorageClassName != nil {
			storageClass = *pvc.Spec.StorageClassName
		}
		return PVCInfo{
			Name:         pvc.Name,
			Namespace:    pvc.Namespace,
			UID:          string(pvc.UID),
			Status:       string(pvc.Status.Phase),
			Volume:       pvc.Spec.VolumeName,
			Capacity:     capacity,
			AccessModes:  accessModes(pvc.Spec.AccessModes),
			StorageClass: storageClass,
			Age:          formatAge(pvc.CreationTimestamp.Time),
		}
	})
}

// accessModes renders access modes in kubectl's abbreviated form, comma-joined.
func accessModes(modes []corev1.PersistentVolumeAccessMode) string {
	parts := make([]string, 0, len(modes))
	for _, m := range modes {
		switch m {
		case corev1.ReadWriteOnce:
			parts = append(parts, "RWO")
		case corev1.ReadOnlyMany:
			parts = append(parts, "ROX")
		case corev1.ReadWriteMany:
			parts = append(parts, "RWX")
		case corev1.ReadWriteOncePod:
			parts = append(parts, "RWOP")
		default:
			parts = append(parts, string(m))
		}
	}
	return strings.Join(parts, ",")
}

type IngressInfo struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	UID       string `json:"uid"`
	Class     string `json:"class"`   // spec.ingressClassName / legacy annotation, "<none>"
	Hosts     string `json:"hosts"`   // rule hosts comma-joined, "*" when none declared
	Address   string `json:"address"` // load-balancer ingress IPs/hostnames
	Ports     string `json:"ports"`   // "80" or "80, 443" when TLS is configured
	Age       string `json:"age"`
	Context   string `json:"context"`
	Cluster   string `json:"cluster"`
}

// Ingresses lists Ingresses in the given namespace ("" = all namespaces).
func (s *Service) Ingresses(ctx context.Context, namespace string) ([]IngressInfo, error) {
	return listMapped(func(cont string) ([]networkingv1.Ingress, string, error) {
		list, err := s.clientset.NetworkingV1().Ingresses(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(ing networkingv1.Ingress) IngressInfo {
		return IngressInfo{
			Name:      ing.Name,
			Namespace: ing.Namespace,
			UID:       string(ing.UID),
			Class:     ingressClass(ing),
			Hosts:     ingressHosts(ing),
			Address:   ingressAddress(ing),
			Ports:     ingressPorts(ing),
			Age:       formatAge(ing.CreationTimestamp.Time),
		}
	})
}

// ingressClass renders the CLASS column.
func ingressClass(ing networkingv1.Ingress) string {
	if ing.Spec.IngressClassName != nil && *ing.Spec.IngressClassName != "" {
		return *ing.Spec.IngressClassName
	}
	if c := ing.Annotations["kubernetes.io/ingress.class"]; c != "" {
		return c
	}
	return "<none>"
}

// ingressHosts renders the HOSTS column.
func ingressHosts(ing networkingv1.Ingress) string {
	var hosts []string
	for _, r := range ing.Spec.Rules {
		h := r.Host
		if h == "" {
			h = "*"
		}
		hosts = append(hosts, h)
	}
	if len(hosts) == 0 {
		return "*"
	}
	return strings.Join(hosts, ",")
}

// ingressAddress renders the ADDRESS column from the load-balancer status.
func ingressAddress(ing networkingv1.Ingress) string {
	var addrs []string
	for _, lb := range ing.Status.LoadBalancer.Ingress {
		if lb.IP != "" {
			addrs = append(addrs, lb.IP)
		} else if lb.Hostname != "" {
			addrs = append(addrs, lb.Hostname)
		}
	}
	return strings.Join(addrs, ",")
}

// ingressPorts renders the PORTS column the way kubectl does.
func ingressPorts(ing networkingv1.Ingress) string {
	if len(ing.Spec.TLS) > 0 {
		return "80, 443"
	}
	return "80"
}

type HPAInfo struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	UID       string `json:"uid"`
	Reference string `json:"reference"` // scale target as "Kind/name"
	Targets   string `json:"targets"`   // "cpu: 63%/80%" per metric, "<none>" without metrics
	MinPods   int32  `json:"minPods"`
	MaxPods   int32  `json:"maxPods"`
	Replicas  int32  `json:"replicas"` // current
	Age       string `json:"age"`
	Context   string `json:"context"`
	Cluster   string `json:"cluster"`
}

func (s *Service) HorizontalPodAutoscalers(ctx context.Context, namespace string) ([]HPAInfo, error) {
	return listMapped(func(cont string) ([]autoscalingv2.HorizontalPodAutoscaler, string, error) {
		list, err := s.clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(hpa autoscalingv2.HorizontalPodAutoscaler) HPAInfo {
		minPods := int32(1)
		if hpa.Spec.MinReplicas != nil {
			minPods = *hpa.Spec.MinReplicas
		}
		return HPAInfo{
			Name:      hpa.Name,
			Namespace: hpa.Namespace,
			UID:       string(hpa.UID),
			Reference: hpa.Spec.ScaleTargetRef.Kind + "/" + hpa.Spec.ScaleTargetRef.Name,
			Targets:   hpaTargets(hpa),
			MinPods:   minPods,
			MaxPods:   hpa.Spec.MaxReplicas,
			Replicas:  hpa.Status.CurrentReplicas,
			Age:       formatAge(hpa.CreationTimestamp.Time),
		}
	})
}

// hpaTargets renders the TARGETS column: "name: current/target" per spec metric.
func hpaTargets(hpa autoscalingv2.HorizontalPodAutoscaler) string {
	if len(hpa.Spec.Metrics) == 0 {
		return "<none>"
	}
	parts := make([]string, 0, len(hpa.Spec.Metrics))
	for _, m := range hpa.Spec.Metrics {
		if m.Type != autoscalingv2.ResourceMetricSourceType || m.Resource == nil {
			parts = append(parts, strings.ToLower(string(m.Type)))
			continue
		}
		target := metricValue(m.Resource.Target.AverageUtilization, m.Resource.Target.AverageValue)
		current := "<unknown>"
		for _, c := range hpa.Status.CurrentMetrics {
			if c.Type == autoscalingv2.ResourceMetricSourceType && c.Resource != nil && c.Resource.Name == m.Resource.Name {
				current = metricValue(c.Resource.Current.AverageUtilization, c.Resource.Current.AverageValue)
				break
			}
		}
		parts = append(parts, fmt.Sprintf("%s: %s/%s", m.Resource.Name, current, target))
	}
	return strings.Join(parts, ", ")
}

// metricValue renders one side of a TARGETS entry.
func metricValue(utilization *int32, value *resource.Quantity) string {
	if utilization != nil {
		return fmt.Sprintf("%d%%", *utilization)
	}
	if value != nil {
		return value.String()
	}
	return "<unknown>"
}

// endpointPorts renders a slice's ports as "name:port/proto", joined.
func endpointPorts(ports []discoveryv1.EndpointPort) string {
	parts := make([]string, 0, len(ports))
	for _, p := range ports {
		s := ""
		if p.Name != nil && *p.Name != "" {
			s = *p.Name + ":"
		}
		var port int32
		if p.Port != nil {
			port = *p.Port
		}
		proto := corev1.ProtocolTCP
		if p.Protocol != nil {
			proto = *p.Protocol
		}
		s += fmt.Sprintf("%d/%s", port, proto)
		parts = append(parts, s)
	}
	return strings.Join(parts, ", ")
}
