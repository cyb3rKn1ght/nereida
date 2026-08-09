package core

import (
	"context"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// PodMetric is the current resource usage of one pod, as reported by the metrics.k8s.io API.
//
// Context/Cluster identify the cluster the row came from in a merged multi-cluster view.
type PodMetric struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	CPUMilli  int64  `json:"cpuMilli"` // CPU usage in milli-cores (e.g. 250 == 0.25 cores)
	MemBytes  int64  `json:"memBytes"` // memory working-set in bytes
	Context   string `json:"context"`
	Cluster   string `json:"cluster"`
}

// NodeMetric is a node's current CPU/memory usage plus its allocatable capacity.
type NodeMetric struct {
	Name             string `json:"name"`
	CPUMilli         int64  `json:"cpuMilli"`         // current CPU usage, milli-cores
	MemBytes         int64  `json:"memBytes"`         // current memory usage, bytes
	CPUCapacityMilli int64  `json:"cpuCapacityMilli"` // allocatable CPU, milli-cores (0 if unknown)
	MemCapacityBytes int64  `json:"memCapacityBytes"` // allocatable memory, bytes (0 if unknown)
	Context          string `json:"context"`
	Cluster          string `json:"cluster"`
}

// PodMetrics returns current CPU/memory usage per pod for a namespace.
//
// It is best-effort about a *missing* metrics-server.
func (s *Service) PodMetrics(ctx context.Context, namespace string) ([]PodMetric, error) {
	out := []PodMetric{}
	if s.metricsClient == nil {
		return out, nil
	}
	// metrics.k8s.io is an aggregated API served by metrics-server, which does
	// not honor limit/continue — so, unlike the paginated resource lists, this
	// is intentionally a single best-effort call (bounded in practice by the
	// namespace's pod count, and joined by name to the already-capped pod table).
	list, err := s.metricsClient.MetricsV1beta1().PodMetricses(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		if metricsUnavailable(err) {
			return out, nil
		}
		return out, err
	}
	for _, pm := range list.Items {
		var cpu, mem int64
		for _, c := range pm.Containers {
			cpu += c.Usage.Cpu().MilliValue()
			mem += c.Usage.Memory().Value()
		}
		out = append(out, PodMetric{
			Name:      pm.Name,
			Namespace: pm.Namespace,
			CPUMilli:  cpu,
			MemBytes:  mem,
		})
	}
	return out, nil
}

// NodeMetrics returns current CPU/memory usage per node.
func (s *Service) NodeMetrics(ctx context.Context) ([]NodeMetric, error) {
	out := []NodeMetric{}
	if s.metricsClient == nil {
		return out, nil
	}
	// As with PodMetrics, the metrics API does not paginate; this is a single
	// best-effort call, bounded by the cluster's node count.
	list, err := s.metricsClient.MetricsV1beta1().NodeMetricses().List(ctx, metav1.ListOptions{})
	if err != nil {
		if metricsUnavailable(err) {
			return out, nil
		}
		return out, err
	}
	// Capacity comes from the Node objects, not the metrics API.
	type capacity struct{ cpu, mem int64 }
	caps := make(map[string]capacity)
	if nodes, nerr := s.clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{}); nerr == nil {
		for _, n := range nodes.Items {
			caps[n.Name] = capacity{
				cpu: n.Status.Allocatable.Cpu().MilliValue(),
				mem: n.Status.Allocatable.Memory().Value(),
			}
		}
	}
	for _, nm := range list.Items {
		c := caps[nm.Name]
		out = append(out, NodeMetric{
			Name:             nm.Name,
			CPUMilli:         nm.Usage.Cpu().MilliValue(),
			MemBytes:         nm.Usage.Memory().Value(),
			CPUCapacityMilli: c.cpu,
			MemCapacityBytes: c.mem,
		})
	}
	return out, nil
}

// metricsUnavailable reports whether err means the metrics.k8s.io API simply isn't being served.
func metricsUnavailable(err error) bool {
	return apierrors.IsNotFound(err) || meta.IsNoMatchError(err)
}
