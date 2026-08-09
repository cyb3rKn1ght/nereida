package core

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	utilnet "k8s.io/apimachinery/pkg/util/net"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/metadata"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/transport"
	metricsclient "k8s.io/metrics/pkg/client/clientset/versioned"
)

// secretsGVR is the resource coordinate used for metadata-only Secret listing.
var secretsGVR = schema.GroupVersionResource{Group: "", Version: "v1", Resource: "secrets"}

// Service provides Kubernetes operations for one context.
// Its methods are safe for concurrent use.
type Service struct {
	clientset     kubernetes.Interface
	metricsClient metricsclient.Interface
	// metadataClient lists objects as metadata-only.
	metadataClient   metadata.Interface
	config           *rest.Config
	currentContext   string
	defaultNamespace string
}

// NewServiceForContext builds a Service for contextName.
// An empty contextName selects the current kubeconfig context.
func NewServiceForContext(contextName string) (*Service, error) {
	overrides := &clientcmd.ConfigOverrides{}
	if contextName != "" {
		overrides.CurrentContext = contextName
	}
	loader := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		clientcmd.NewDefaultClientConfigLoadingRules(),
		overrides,
	)
	rawConfig, err := loader.RawConfig()
	if err != nil {
		return nil, fmt.Errorf("load kubeconfig contexts: %w", err)
	}
	// RawConfig() returns the on-disk config untouched by overrides.
	currentContext := rawConfig.CurrentContext
	if contextName != "" {
		currentContext = contextName
	}
	config, err := loader.ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("load kubeconfig: %w", err)
	}
	namespace, _, err := loader.Namespace()
	if err != nil {
		return nil, fmt.Errorf("load kubeconfig namespace: %w", err)
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("build kubernetes client: %w", err)
	}
	// The metrics client is optional.
	metricsClient, _ := metricsclient.NewForConfig(config)
	// The metadata client backs metadata-only Secret listing.
	metadataClient, _ := metadata.NewForConfig(config)
	return &Service{
		clientset:        clientset,
		metricsClient:    metricsClient,
		metadataClient:   metadataClient,
		config:           config,
		currentContext:   currentContext,
		defaultNamespace: namespace,
	}, nil
}

// NewServiceForConfig builds a Service from config without reading kubeconfig.
func NewServiceForConfig(config *rest.Config) (*Service, error) {
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("build kubernetes client: %w", err)
	}
	metricsClient, _ := metricsclient.NewForConfig(config)
	metadataClient, _ := metadata.NewForConfig(config)
	return &Service{
		clientset:        clientset,
		metricsClient:    metricsClient,
		metadataClient:   metadataClient,
		config:           config,
		defaultNamespace: "default",
	}, nil
}

const (
	listPageSize = 500
	maxListItems = 5000
)

func listPageOptions(continueToken string) metav1.ListOptions {
	return metav1.ListOptions{Limit: listPageSize, Continue: continueToken}
}

// ensureUID guards a mutation against a name-reuse race.
func ensureUID(kind, name, want, got string) error {
	if want != "" && want != got {
		return fmt.Errorf("%s %q identity changed (expected uid %s but found %s) — refresh and retry", kind, name, want, got)
	}
	return nil
}

func deleteOptionsForUID(uid string) metav1.DeleteOptions {
	if uid == "" {
		return metav1.DeleteOptions{}
	}
	u := types.UID(uid)
	return metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &u}}
}

var ErrListTruncated = fmt.Errorf("list truncated at %d objects — the view is partial; narrow the namespace filter", maxListItems)

func paginate[T any](fetch func(continueToken string) ([]T, string, error)) ([]T, error) {
	var out []T
	cont := ""
	for {
		items, next, err := fetch(cont)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
		if next == "" {
			return out, nil
		}
		if len(out) >= maxListItems {
			// Trim to the cap: pages smaller than listPageSize could otherwise overshoot it.
			return out[:maxListItems], ErrListTruncated
		}
		cont = next
	}
}

// listMapped paginates a Kubernetes list and converts each item to its UI view.
// fetch returns one page (items, continue token, error); conv maps one object.
// A truncated list is not an error: the partial rows are returned alongside
// ErrListTruncated so callers can flag "the view is partial" without losing data.
func listMapped[K, T any](
	fetch func(continueToken string) ([]K, string, error),
	conv func(K) T,
) ([]T, error) {
	items, listErr := paginate(fetch)
	if listErr != nil && !errors.Is(listErr, ErrListTruncated) {
		return nil, listErr
	}
	out := make([]T, 0, len(items))
	for _, item := range items {
		out = append(out, conv(item))
	}
	return out, listErr
}

// KubeContexts returns the contexts in the user's kubeconfig without opening a Kubernetes connection.
func KubeContexts() ([]ContextInfo, error) {
	// Cached load: this is called from the UI's 2s context-refresh poll and from per-row cluster tagging.
	config, err := loadKubeconfigCached()
	if err != nil {
		return nil, fmt.Errorf("load kubeconfig contexts: %w", err)
	}
	contexts := make([]ContextInfo, 0, len(config.Contexts))
	for name, ctx := range config.Contexts {
		contexts = append(contexts, ContextInfo{
			Name:      name,
			Cluster:   ctx.Cluster,
			Namespace: ctx.Namespace,
			Current:   name == config.CurrentContext,
		})
	}
	SortContexts(contexts)
	return contexts, nil
}

func SortContexts(contexts []ContextInfo) {
	sort.Slice(contexts, func(i, j int) bool {
		if contexts[i].Current != contexts[j].Current {
			return contexts[i].Current
		}
		return contexts[i].Name < contexts[j].Name
	})
}

func (s *Service) DefaultNamespace() string {
	return s.defaultNamespace
}

func (s *Service) CurrentContext() string {
	return s.currentContext
}

// PodContainers returns the names of a pod's regular containers — the exec targets.
func (s *Service) PodContainers(ctx context.Context, namespace, pod string) ([]string, error) {
	p, err := s.clientset.CoreV1().Pods(namespace).Get(ctx, pod, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(p.Spec.Containers))
	for _, c := range p.Spec.Containers {
		names = append(names, c.Name)
	}
	return names, nil
}

// PodLogContainer describes one pod container that Kubernetes can serve logs for.
type PodLogContainer struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // container | init | ephemeral
}

// PodLogContainers returns every container source supported by the pod log API.
func (s *Service) PodLogContainers(ctx context.Context, namespace, pod string) ([]PodLogContainer, error) {
	p, err := s.clientset.CoreV1().Pods(namespace).Get(ctx, pod, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	out := make([]PodLogContainer, 0, len(p.Spec.Containers)+len(p.Spec.InitContainers)+len(p.Spec.EphemeralContainers))
	for _, c := range p.Spec.Containers {
		out = append(out, PodLogContainer{Name: c.Name, Kind: containerKindStandard})
	}
	for _, c := range p.Spec.InitContainers {
		out = append(out, PodLogContainer{Name: c.Name, Kind: containerKindInit})
	}
	for _, c := range p.Spec.EphemeralContainers {
		out = append(out, PodLogContainer{Name: c.Name, Kind: containerKindEphemeral})
	}
	return out, nil
}

// Pods lists pods in the given namespace ("" means all namespaces).
//
// ctx is accepted per-call rather than stored on the Service.
func (s *Service) Pods(ctx context.Context, namespace string) ([]PodInfo, error) {
	return listMapped(func(cont string) ([]corev1.Pod, string, error) {
		list, err := s.clientset.CoreV1().Pods(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(pod corev1.Pod) PodInfo {
		// Restart total counts regular, init, and ephemeral container restarts.
		var restarts int32
		var readyCount int
		for _, cs := range pod.Status.InitContainerStatuses {
			restarts += cs.RestartCount
		}
		for _, cs := range pod.Status.ContainerStatuses {
			restarts += cs.RestartCount
			if cs.Ready {
				readyCount++
			}
		}
		for _, cs := range pod.Status.EphemeralContainerStatuses {
			restarts += cs.RestartCount
		}
		cpuLimit, memLimit := podEffectiveLimits(pod)
		lastState, lastStateAge := podLastState(pod)
		return PodInfo{
			Name:                pod.Name,
			Namespace:           pod.Namespace,
			UID:                 string(pod.UID),
			Status:              podDisplayStatus(pod),
			Ready:               fmt.Sprintf("%d/%d", readyCount, len(pod.Spec.Containers)),
			Restarts:            restarts,
			LastState:           lastState,
			LastStateAgeSeconds: lastStateAge,
			Age:                 formatAge(pod.CreationTimestamp.Time),
			NodeName:            pod.Spec.NodeName,
			PodIP:               pod.Status.PodIP,
			CPULimitMilli:       cpuLimit,
			MemLimitBytes:       memLimit,
		}
	})
}

// podEffectiveLimits returns effective pod limits.
//
// "Steady-state" containers are the regular containers plus any restartable init containers.
func podEffectiveLimits(pod corev1.Pod) (cpuMilli, memBytes int64) {
	var cpuSum, memSum int64
	cpuBounded, memBounded, hasContainer := true, true, false
	add := func(c corev1.Container) {
		hasContainer = true
		cl := c.Resources.Limits.Cpu().MilliValue()
		ml := c.Resources.Limits.Memory().Value()
		cpuSum += cl
		memSum += ml
		if cl == 0 {
			cpuBounded = false
		}
		if ml == 0 {
			memBounded = false
		}
	}
	for i := range pod.Spec.Containers {
		add(pod.Spec.Containers[i])
	}
	for i := range pod.Spec.InitContainers {
		ic := pod.Spec.InitContainers[i]
		if ic.RestartPolicy != nil && *ic.RestartPolicy == corev1.ContainerRestartPolicyAlways {
			add(ic) // native sidecar: runs for the pod's whole life
		}
	}
	if !hasContainer {
		return 0, 0
	}
	// Pod overhead (spec.overhead) counts toward the pod's effective use.
	if cpuBounded {
		cpuSum += pod.Spec.Overhead.Cpu().MilliValue()
	}
	if memBounded {
		memSum += pod.Spec.Overhead.Memory().Value()
	}
	// Pod-level resources override the container-derived total per resource.
	if pod.Spec.Resources != nil {
		if q := pod.Spec.Resources.Limits.Cpu(); !q.IsZero() {
			cpuSum, cpuBounded = q.MilliValue(), true
		}
		if q := pod.Spec.Resources.Limits.Memory(); !q.IsZero() {
			memSum, memBounded = q.Value(), true
		}
	}
	if !cpuBounded {
		cpuSum = 0
	}
	if !memBounded {
		memSum = 0
	}
	return cpuSum, memSum
}

func (s *Service) PodResources(ctx context.Context, namespace, pod string) ([]ContainerResources, error) {
	p, err := s.clientset.CoreV1().Pods(namespace).Get(ctx, pod, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	out := make([]ContainerResources, 0, len(p.Spec.Containers))
	for _, c := range p.Spec.Containers {
		out = append(out, ContainerResources{
			Name:            c.Name,
			CPURequestMilli: c.Resources.Requests.Cpu().MilliValue(),
			CPULimitMilli:   c.Resources.Limits.Cpu().MilliValue(),
			MemRequestBytes: c.Resources.Requests.Memory().Value(),
			MemLimitBytes:   c.Resources.Limits.Memory().Value(),
		})
	}
	return out, nil
}

// podLastState summarizes the most recent prior container termination across
// all of the pod's containers, e.g. "OOMKilled (5m ago)". A pod that recovered
// after a crash shows Running in Status; this keeps the previous crash reason
// visible without digging through events or YAML. ageSeconds is how long ago
// the termination finished (0 when there is none or it is undated).
func podLastState(pod corev1.Pod) (summary string, ageSeconds int64) {
	var latest *corev1.ContainerStateTerminated
	consider := func(statuses []corev1.ContainerStatus) {
		for _, cs := range statuses {
			t := cs.LastTerminationState.Terminated
			if t == nil {
				continue
			}
			if latest == nil || t.FinishedAt.After(latest.FinishedAt.Time) {
				latest = t
			}
		}
	}
	consider(pod.Status.InitContainerStatuses)
	consider(pod.Status.ContainerStatuses)
	consider(pod.Status.EphemeralContainerStatuses)
	if latest == nil {
		return "", 0
	}
	reason := latest.Reason
	switch {
	case reason != "":
	case latest.Signal != 0:
		reason = fmt.Sprintf("Signal:%d", latest.Signal)
	default:
		reason = fmt.Sprintf("ExitCode:%d", latest.ExitCode)
	}
	if latest.FinishedAt.IsZero() {
		return reason, 0
	}
	age := int64(time.Since(latest.FinishedAt.Time).Seconds())
	return fmt.Sprintf("%s (%s ago)", reason, formatAge(latest.FinishedAt.Time)), age
}

func podDisplayStatus(pod corev1.Pod) string {
	if pod.DeletionTimestamp != nil {
		return podStatusTerminating
	}

	// Restartable init containers stay Running by design.
	restartableInit := make(map[string]bool)
	for _, ic := range pod.Spec.InitContainers {
		if ic.RestartPolicy != nil && *ic.RestartPolicy == corev1.ContainerRestartPolicyAlways {
			restartableInit[ic.Name] = true
		}
	}

	for i, cs := range pod.Status.InitContainerStatuses {
		switch {
		case cs.State.Terminated != nil && cs.State.Terminated.ExitCode == 0:
			continue // this init container finished; check the next one
		case cs.State.Terminated != nil:
			if cs.State.Terminated.Reason != "" {
				return "Init:" + cs.State.Terminated.Reason
			}
			return fmt.Sprintf("Init:ExitCode:%d", cs.State.Terminated.ExitCode)
		case cs.State.Waiting != nil && cs.State.Waiting.Reason != "" && cs.State.Waiting.Reason != "PodInitializing":
			return "Init:" + cs.State.Waiting.Reason
		}
		// A started native sidecar is expected to keep running.
		if restartableInit[cs.Name] && cs.Started != nil && *cs.Started {
			continue
		}
		// First init container that hasn't completed yet.
		return fmt.Sprintf("Init:%d/%d", i, len(pod.Spec.InitContainers))
	}
	if len(pod.Spec.InitContainers) > len(pod.Status.InitContainerStatuses) {
		return fmt.Sprintf("Init:%d/%d", len(pod.Status.InitContainerStatuses), len(pod.Spec.InitContainers))
	}

	status := string(pod.Status.Phase)
	for _, cs := range pod.Status.ContainerStatuses {
		switch {
		case cs.State.Waiting != nil && cs.State.Waiting.Reason != "":
			status = cs.State.Waiting.Reason
		case cs.State.Terminated != nil && cs.State.Terminated.Reason != "":
			status = cs.State.Terminated.Reason
		case cs.State.Terminated != nil && cs.State.Terminated.Reason == "":
			if cs.State.Terminated.Signal != 0 {
				status = fmt.Sprintf("Signal:%d", cs.State.Terminated.Signal)
			} else {
				status = fmt.Sprintf("ExitCode:%d", cs.State.Terminated.ExitCode)
			}
		}
	}
	return status
}

func (s *Service) EnsurePodUID(ctx context.Context, namespace, name, uid string) error {
	if uid == "" {
		return nil
	}
	p, err := s.clientset.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	return ensureUID("pod", name, uid, string(p.UID))
}

func (s *Service) CloseIdleConnections() {
	if s.config == nil {
		return
	}
	cfg, err := s.config.TransportConfig()
	if err != nil {
		return
	}
	// transport.New returns the cached round tripper for this configuration.
	rt, err := transport.New(cfg)
	if err != nil {
		return
	}
	utilnet.CloseIdleConnectionsFor(rt)
}

func (s *Service) DeletePod(ctx context.Context, namespace, name, uid string) error {
	return s.clientset.CoreV1().Pods(namespace).Delete(ctx, name, deleteOptionsForUID(uid))
}

func (s *Service) Namespaces(ctx context.Context) ([]string, error) {
	names, listErr := listMapped(func(cont string) ([]corev1.Namespace, string, error) {
		list, err := s.clientset.CoreV1().Namespaces().List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(n corev1.Namespace) string { return n.Name })
	if names == nil {
		// Hard error: listMapped returns nil rows. Preserve the nil result.
		return nil, listErr
	}
	// "" is the "all namespaces" sentinel the UI's namespace selector shows first.
	return append([]string{""}, names...), listErr
}
