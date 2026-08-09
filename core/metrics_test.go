package core

import (
	"context"
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
	metricsv1beta1 "k8s.io/metrics/pkg/apis/metrics/v1beta1"
	metricsfake "k8s.io/metrics/pkg/client/clientset/versioned/fake"
)

// metricsClientWith builds a fake metrics clientset holding the given objects.
func metricsClientWith(t *testing.T, pods []*metricsv1beta1.PodMetrics, nodes []*metricsv1beta1.NodeMetrics) *metricsfake.Clientset {
	t.Helper()
	mc := metricsfake.NewSimpleClientset()
	podsGVR := metricsv1beta1.SchemeGroupVersion.WithResource("pods")
	nodesGVR := metricsv1beta1.SchemeGroupVersion.WithResource("nodes")
	for _, p := range pods {
		if err := mc.Tracker().Create(podsGVR, runtime.Object(p), p.Namespace); err != nil {
			t.Fatalf("seed pod metric %s: %v", p.Name, err)
		}
	}
	for _, n := range nodes {
		if err := mc.Tracker().Create(nodesGVR, runtime.Object(n), ""); err != nil {
			t.Fatalf("seed node metric %s: %v", n.Name, err)
		}
	}
	return mc
}

func TestPodMetricsSumsContainers(t *testing.T) {
	mc := metricsClientWith(t, []*metricsv1beta1.PodMetrics{{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"},
		Containers: []metricsv1beta1.ContainerMetrics{
			{Name: "app", Usage: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("100m"),
				corev1.ResourceMemory: resource.MustParse("128Mi"),
			}},
			{Name: "sidecar", Usage: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("50m"),
				corev1.ResourceMemory: resource.MustParse("64Mi"),
			}},
		},
	}}, nil)
	svc := &Service{metricsClient: mc}

	got, err := svc.PodMetrics(context.Background(), "prod")
	if err != nil {
		t.Fatalf("PodMetrics: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 pod metric, got %d: %v", len(got), got)
	}
	m := got[0]
	if m.Name != "web" || m.Namespace != "prod" {
		t.Errorf("identity = %s/%s, want prod/web", m.Namespace, m.Name)
	}
	if m.CPUMilli != 150 {
		t.Errorf("CPUMilli = %d, want 150 (100m + 50m)", m.CPUMilli)
	}
	if want := int64(192 * 1024 * 1024); m.MemBytes != want {
		t.Errorf("MemBytes = %d, want %d (128Mi + 64Mi)", m.MemBytes, want)
	}
}

func TestPodMetricsNilClientDegradesToEmpty(t *testing.T) {
	svc := &Service{} // no metricsClient — metrics-server absent
	got, err := svc.PodMetrics(context.Background(), "prod")
	if err != nil {
		t.Fatalf("expected no error when metrics client is nil, got %v", err)
	}
	if got == nil {
		t.Fatal("expected a non-nil empty slice so callers can range over it")
	}
	if len(got) != 0 {
		t.Errorf("expected empty slice, got %v", got)
	}
}

// A NotFound from the list means the metrics.k8s.io API isn't served.
func TestPodMetricsNotServedDegradesToEmpty(t *testing.T) {
	mc := metricsfake.NewSimpleClientset()
	mc.PrependReactor("list", "pods", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(
			schema.GroupResource{Group: "metrics.k8s.io", Resource: "pods"}, "")
	})
	svc := &Service{metricsClient: mc}

	got, err := svc.PodMetrics(context.Background(), "prod")
	if err != nil {
		t.Fatalf("NotFound (metrics API not served) should degrade to empty, got %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Errorf("expected non-nil empty slice, got %v", got)
	}
}

// A Forbidden (RBAC) — unlike a missing metrics-server — is a real failure the user should see.
func TestPodMetricsSurfacesRealError(t *testing.T) {
	mc := metricsfake.NewSimpleClientset()
	mc.PrependReactor("list", "pods", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(
			schema.GroupResource{Group: "metrics.k8s.io", Resource: "pods"}, "", errors.New("denied"))
	})
	svc := &Service{metricsClient: mc}

	if _, err := svc.PodMetrics(context.Background(), "prod"); !apierrors.IsForbidden(err) {
		t.Fatalf("expected Forbidden to surface, got %v", err)
	}
}

func TestNodeMetricsJoinsAllocatableCapacity(t *testing.T) {
	mc := metricsClientWith(t, nil, []*metricsv1beta1.NodeMetrics{{
		ObjectMeta: metav1.ObjectMeta{Name: "node-1"},
		Usage: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("500m"),
			corev1.ResourceMemory: resource.MustParse("1Gi"),
		},
	}})
	cs := fake.NewSimpleClientset(&corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "node-1"},
		Status: corev1.NodeStatus{Allocatable: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("2"),
			corev1.ResourceMemory: resource.MustParse("4Gi"),
		}},
	})
	svc := &Service{clientset: cs, metricsClient: mc}

	got, err := svc.NodeMetrics(context.Background())
	if err != nil {
		t.Fatalf("NodeMetrics: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 node metric, got %d: %v", len(got), got)
	}
	n := got[0]
	if n.Name != "node-1" {
		t.Errorf("Name = %q, want node-1", n.Name)
	}
	if n.CPUMilli != 500 {
		t.Errorf("CPUMilli = %d, want 500", n.CPUMilli)
	}
	if n.CPUCapacityMilli != 2000 {
		t.Errorf("CPUCapacityMilli = %d, want 2000 (2 cores)", n.CPUCapacityMilli)
	}
	if want := int64(1024 * 1024 * 1024); n.MemBytes != want {
		t.Errorf("MemBytes = %d, want %d (1Gi)", n.MemBytes, want)
	}
	if want := int64(4 * 1024 * 1024 * 1024); n.MemCapacityBytes != want {
		t.Errorf("MemCapacityBytes = %d, want %d (4Gi)", n.MemCapacityBytes, want)
	}
}

func TestNodeMetricsNilClientDegradesToEmpty(t *testing.T) {
	svc := &Service{}
	got, err := svc.NodeMetrics(context.Background())
	if err != nil {
		t.Fatalf("expected no error when metrics client is nil, got %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Errorf("expected non-nil empty slice, got %v", got)
	}
}
