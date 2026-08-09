package core

import (
	"context"
	"errors"
	"sort"
	"time"
	"unicode/utf8"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/yaml"
)

type EventInfo struct {
	Type    string `json:"type"` // Normal | Warning
	Reason  string `json:"reason"`
	Age     string `json:"age"` // since the event was last seen
	Count   int32  `json:"count"`
	Message string `json:"message"`
}

// Events returns the events for a single object in a namespace, newest first.
func (s *Service) Events(ctx context.Context, namespace, name, kind, uid string) ([]EventInfo, error) {
	selector := fields.OneTermEqualSelector("involvedObject.name", name)
	if uid != "" {
		selector = fields.AndSelectors(selector, fields.OneTermEqualSelector("involvedObject.uid", uid))
	} else if kind != "" {
		selector = fields.AndSelectors(selector, fields.OneTermEqualSelector("involvedObject.kind", kind))
	}

	// Truncation is swallowed here: this is a direct UI/MCP boundary where an error would discard the rows.
	items, err := paginate(func(cont string) ([]corev1.Event, string, error) {
		opts := listPageOptions(cont)
		opts.FieldSelector = selector.String()
		list, err := s.clientset.CoreV1().Events(namespace).List(ctx, opts)
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	})
	if err != nil && !errors.Is(err, ErrListTruncated) {
		return nil, err
	}
	sort.Slice(items, func(i, j int) bool {
		return eventTime(items[i]).After(eventTime(items[j]))
	})
	out := make([]EventInfo, 0, len(items))
	for _, e := range items {
		out = append(out, EventInfo{
			Type:    e.Type,
			Reason:  e.Reason,
			Age:     formatAge(eventTime(e)),
			Count:   eventCount(e),
			Message: e.Message,
		})
	}
	return out, nil
}

type EventListInfo struct {
	Namespace string `json:"namespace"`
	Type      string `json:"type"` // Normal | Warning
	Reason    string `json:"reason"`
	Object    string `json:"object"` // involved object as "Kind/name", e.g. "Pod/web-xyz"
	Age       string `json:"age"`    // since the event was last seen
	Count     int32  `json:"count"`
	Message   string `json:"message"`
	Context   string `json:"context"`
	Cluster   string `json:"cluster"`
}

// EventFeed lists events across a namespace, newest first — the "why is it broken" feed.
func (s *Service) EventFeed(ctx context.Context, namespace string) ([]EventListInfo, error) {
	// listErr is nil or ErrListTruncated.
	items, listErr := paginate(func(cont string) ([]corev1.Event, string, error) {
		list, err := s.clientset.CoreV1().Events(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	})
	if listErr != nil && !errors.Is(listErr, ErrListTruncated) {
		return nil, listErr
	}
	sort.Slice(items, func(i, j int) bool {
		return eventTime(items[i]).After(eventTime(items[j]))
	})
	if len(items) > maxEventRows {
		items = items[:maxEventRows]
	}
	out := make([]EventListInfo, 0, len(items))
	for _, e := range items {
		object := e.InvolvedObject.Kind
		if e.InvolvedObject.Name != "" {
			object += "/" + e.InvolvedObject.Name
		}
		out = append(out, EventListInfo{
			Namespace: e.Namespace,
			Type:      e.Type,
			Reason:    e.Reason,
			Object:    object,
			Age:       formatAge(eventTime(e)),
			Count:     eventCount(e),
			Message:   e.Message,
		})
	}
	return out, listErr
}

// maxEventRows caps the cluster-wide events feed after newest-first sorting.
const maxEventRows = 1000

func eventTime(e corev1.Event) time.Time {
	if e.Series != nil && !e.Series.LastObservedTime.IsZero() {
		return e.Series.LastObservedTime.Time
	}
	if !e.LastTimestamp.IsZero() {
		return e.LastTimestamp.Time
	}
	if !e.EventTime.IsZero() {
		return e.EventTime.Time
	}
	return e.CreationTimestamp.Time
}

func eventCount(e corev1.Event) int32 {
	if e.Series != nil && e.Series.Count > 0 {
		return e.Series.Count
	}
	return e.Count
}

// manifestObject is a typed Kubernetes object that can be cleaned for display:
// metav1.Object exposes SetManagedFields and runtime.Object exposes the
// TypeMeta accessor used to restore the GVK that typed Gets clear.
type manifestObject interface {
	metav1.Object
	runtime.Object
}

// cleanYAML strips the server-managed ManagedFields, restores the GVK (typed
// Gets clear TypeMeta), and marshals obj to YAML. It is the shared tail of
// every *YAML getter below; each getter only adds the typed Get and the
// object's apiVersion/kind.
func cleanYAML[T manifestObject](obj T, apiVersion, kind string) (string, error) {
	obj.SetManagedFields(nil)
	obj.GetObjectKind().SetGroupVersionKind(schema.FromAPIVersionAndKind(apiVersion, kind))
	b, err := yaml.Marshal(obj)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (s *Service) PodYAML(ctx context.Context, namespace, name string) (string, error) {
	p, err := s.clientset.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return cleanYAML(p, apiVersionCore, k8sKindPod)
}

func (s *Service) DeploymentYAML(ctx context.Context, namespace, name string) (string, error) {
	d, err := s.clientset.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return cleanYAML(d, apiVersionApps, k8sKindDeployment)
}

func (s *Service) StatefulSetYAML(ctx context.Context, namespace, name string) (string, error) {
	st, err := s.clientset.AppsV1().StatefulSets(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return cleanYAML(st, apiVersionApps, k8sKindStatefulSet)
}

func (s *Service) DaemonSetYAML(ctx context.Context, namespace, name string) (string, error) {
	ds, err := s.clientset.AppsV1().DaemonSets(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return cleanYAML(ds, apiVersionApps, k8sKindDaemonSet)
}

func (s *Service) ConfigMapYAML(ctx context.Context, namespace, name string) (string, error) {
	cm, err := s.clientset.CoreV1().ConfigMaps(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return cleanYAML(cm, apiVersionCore, k8sKindConfigMap)
}

func (s *Service) ServiceYAML(ctx context.Context, namespace, name string) (string, error) {
	svc, err := s.clientset.CoreV1().Services(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return cleanYAML(svc, apiVersionCore, k8sKindService)
}

func (s *Service) NodeYAML(ctx context.Context, name string) (string, error) {
	n, err := s.clientset.CoreV1().Nodes().Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return cleanYAML(n, apiVersionCore, k8sKindNode)
}

// SecretYAML returns a secret's live manifest as YAML with its data values redacted.
func (s *Service) SecretYAML(ctx context.Context, namespace, name string) (string, error) {
	sec, err := s.clientset.CoreV1().Secrets(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	for k := range sec.Data {
		sec.Data[k] = []byte("<redacted>")
	}
	sec.StringData = nil
	// kubectl apply mirrors the whole manifest.
	delete(sec.Annotations, corev1.LastAppliedConfigAnnotation)
	// Every other annotation is an arbitrary string.
	for k := range sec.Annotations {
		sec.Annotations[k] = "<redacted>"
	}
	return cleanYAML(sec, apiVersionCore, k8sKindSecret)
}

// SecretYAMLUnredacted returns a secret's live manifest as YAML with its
// values in the clear.
//
// GUI-only: the MCP server and the assistant must keep using SecretYAML so
// secret values never enter an LLM context. Do not expose this through any
// LLM-reachable tool.
func (s *Service) SecretYAMLUnredacted(ctx context.Context, namespace, name string) (string, error) {
	sec, err := s.clientset.CoreV1().Secrets(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	delete(sec.Annotations, corev1.LastAppliedConfigAnnotation)
	// data marshals base64-encoded; lift text values into stringData so a
	// human reads them directly. Binary values stay base64 under data.
	for k, v := range sec.Data {
		if utf8.Valid(v) {
			if sec.StringData == nil {
				sec.StringData = map[string]string{}
			}
			sec.StringData[k] = string(v)
			delete(sec.Data, k)
		}
	}
	return cleanYAML(sec, apiVersionCore, k8sKindSecret)
}

func (s *Service) JobYAML(ctx context.Context, namespace, name string) (string, error) {
	j, err := s.clientset.BatchV1().Jobs(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return cleanYAML(j, apiVersionBatch, k8sKindJob)
}

func (s *Service) CronJobYAML(ctx context.Context, namespace, name string) (string, error) {
	cj, err := s.clientset.BatchV1().CronJobs(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return cleanYAML(cj, apiVersionBatch, k8sKindCronJob)
}

func (s *Service) IngressYAML(ctx context.Context, namespace, name string) (string, error) {
	ing, err := s.clientset.NetworkingV1().Ingresses(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return cleanYAML(ing, apiVersionNetworking, k8sKindIngress)
}

func (s *Service) PVCYAML(ctx context.Context, namespace, name string) (string, error) {
	pvc, err := s.clientset.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return cleanYAML(pvc, apiVersionCore, k8sKindPersistentVolumeClaim)
}

// HPAYAML returns a HorizontalPodAutoscaler's live manifest (autoscaling/v2) as YAML.
func (s *Service) HPAYAML(ctx context.Context, namespace, name string) (string, error) {
	hpa, err := s.clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return cleanYAML(hpa, apiVersionAutoscaling, k8sKindHPA)
}
