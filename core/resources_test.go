package core

import (
	"context"
	"strings"
	"testing"

	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestPersistentVolumeClaimsMapKubectlColumns(t *testing.T) {
	svc := testService(
		&corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{Name: "data", Namespace: "prod"},
			Spec: corev1.PersistentVolumeClaimSpec{
				VolumeName:       "pv-1",
				StorageClassName: new("fast"),
				AccessModes: []corev1.PersistentVolumeAccessMode{
					corev1.ReadWriteOnce, corev1.ReadWriteMany,
				},
			},
			Status: corev1.PersistentVolumeClaimStatus{
				Phase: corev1.ClaimBound,
				Capacity: corev1.ResourceList{
					corev1.ResourceStorage: resource.MustParse("10Gi"),
				},
			},
		},
		&corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{Name: "stuck", Namespace: "prod"},
			Status:     corev1.PersistentVolumeClaimStatus{Phase: corev1.ClaimPending},
		},
	)

	pvcs, err := svc.PersistentVolumeClaims(context.Background(), "prod")
	if err != nil {
		t.Fatalf("PersistentVolumeClaims returned error: %v", err)
	}
	if len(pvcs) != 2 {
		t.Fatalf("PersistentVolumeClaims returned %d items, want 2", len(pvcs))
	}
	byName := make(map[string]PVCInfo, len(pvcs))
	for _, p := range pvcs {
		byName[p.Name] = p
	}

	bound := byName["data"]
	if bound.Status != "Bound" || bound.Volume != "pv-1" || bound.Capacity != "10Gi" ||
		bound.AccessModes != "RWO,RWX" || bound.StorageClass != "fast" {
		t.Errorf("unexpected bound PVC row: %#v", bound)
	}
	// The troubleshooting case: a Pending claim has no volume and no capacity yet.
	pending := byName["stuck"]
	if pending.Status != "Pending" || pending.Volume != "" || pending.Capacity != "" {
		t.Errorf("unexpected pending PVC row: %#v", pending)
	}
}

func TestSetNodeUnschedulableChecksUIDAndUpdates(t *testing.T) {
	svc := testService(&corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "worker-1", UID: "node-uid"},
	})

	if err := svc.SetNodeUnschedulable(context.Background(), "worker-1", "node-uid", true); err != nil {
		t.Fatalf("SetNodeUnschedulable returned error: %v", err)
	}
	got, err := svc.clientset.CoreV1().Nodes().Get(context.Background(), "worker-1", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get updated Node: %v", err)
	}
	if !got.Spec.Unschedulable {
		t.Fatal("spec.unschedulable = false, want true")
	}
	if err := svc.SetNodeUnschedulable(context.Background(), "worker-1", "stale-uid", false); err == nil {
		t.Fatal("SetNodeUnschedulable accepted a stale UID")
	}
}

func TestIngressesMapClassHostsAddressAndPorts(t *testing.T) {
	svc := testService(
		&networkingv1.Ingress{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"},
			Spec: networkingv1.IngressSpec{
				IngressClassName: new("nginx"),
				Rules: []networkingv1.IngressRule{
					{Host: "app.example.com"},
					{Host: ""}, // catch-all rule renders as "*"
				},
				TLS: []networkingv1.IngressTLS{{Hosts: []string{"app.example.com"}}},
			},
			Status: networkingv1.IngressStatus{
				LoadBalancer: networkingv1.IngressLoadBalancerStatus{
					Ingress: []networkingv1.IngressLoadBalancerIngress{{IP: "203.0.113.7"}},
				},
			},
		},
		&networkingv1.Ingress{
			ObjectMeta: metav1.ObjectMeta{
				Name:        "legacy",
				Namespace:   "prod",
				Annotations: map[string]string{"kubernetes.io/ingress.class": "traefik"},
			},
		},
	)

	ingresses, err := svc.Ingresses(context.Background(), "prod")
	if err != nil {
		t.Fatalf("Ingresses returned error: %v", err)
	}
	if len(ingresses) != 2 {
		t.Fatalf("Ingresses returned %d items, want 2", len(ingresses))
	}
	byName := make(map[string]IngressInfo, len(ingresses))
	for _, ing := range ingresses {
		byName[ing.Name] = ing
	}

	web := byName["web"]
	if web.Class != "nginx" || web.Hosts != "app.example.com,*" ||
		web.Address != "203.0.113.7" || web.Ports != "80, 443" {
		t.Errorf("unexpected ingress row: %#v", web)
	}
	// The class falls back to the legacy annotation; no rules means any host.
	legacy := byName["legacy"]
	if legacy.Class != "traefik" || legacy.Hosts != "*" || legacy.Address != "" || legacy.Ports != "80" {
		t.Errorf("unexpected legacy ingress row: %#v", legacy)
	}
}

func TestHorizontalPodAutoscalersMapReferenceAndTargets(t *testing.T) {
	svc := testService(
		&autoscalingv2.HorizontalPodAutoscaler{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"},
			Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
				ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{Kind: "Deployment", Name: "web"},
				MinReplicas:    new(int32(2)),
				MaxReplicas:    10,
				Metrics: []autoscalingv2.MetricSpec{{
					Type: autoscalingv2.ResourceMetricSourceType,
					Resource: &autoscalingv2.ResourceMetricSource{
						Name: corev1.ResourceCPU,
						Target: autoscalingv2.MetricTarget{
							Type:               autoscalingv2.UtilizationMetricType,
							AverageUtilization: new(int32(80)),
						},
					},
				}},
			},
			Status: autoscalingv2.HorizontalPodAutoscalerStatus{
				CurrentReplicas: 4,
				CurrentMetrics: []autoscalingv2.MetricStatus{{
					Type: autoscalingv2.ResourceMetricSourceType,
					Resource: &autoscalingv2.ResourceMetricStatus{
						Name: corev1.ResourceCPU,
						Current: autoscalingv2.MetricValueStatus{
							AverageUtilization: new(int32(63)),
						},
					},
				}},
			},
		},
		&autoscalingv2.HorizontalPodAutoscaler{
			ObjectMeta: metav1.ObjectMeta{Name: "bare", Namespace: "prod"},
			Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
				ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{Kind: "StatefulSet", Name: "db"},
				MaxReplicas:    3,
			},
		},
	)

	hpas, err := svc.HorizontalPodAutoscalers(context.Background(), "prod")
	if err != nil {
		t.Fatalf("HorizontalPodAutoscalers returned error: %v", err)
	}
	if len(hpas) != 2 {
		t.Fatalf("HorizontalPodAutoscalers returned %d items, want 2", len(hpas))
	}
	byName := make(map[string]HPAInfo, len(hpas))
	for _, h := range hpas {
		byName[h.Name] = h
	}

	web := byName["web"]
	if web.Reference != "Deployment/web" || web.Targets != "cpu: 63%/80%" ||
		web.MinPods != 2 || web.MaxPods != 10 || web.Replicas != 4 {
		t.Errorf("unexpected HPA row: %#v", web)
	}
	// No metrics declared and no minReplicas: targets "<none>", min defaults to 1.
	bare := byName["bare"]
	if bare.Reference != "StatefulSet/db" || bare.Targets != "<none>" || bare.MinPods != 1 || bare.MaxPods != 3 {
		t.Errorf("unexpected bare HPA row: %#v", bare)
	}
}

func TestIngressPVCAndHPAYAMLRestoreTypeMeta(t *testing.T) {
	svc := testService(
		&networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"}},
		&corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "data", Namespace: "prod"}},
		&autoscalingv2.HorizontalPodAutoscaler{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"}},
	)

	cases := []struct {
		name       string
		fetch      func() (string, error)
		apiVersion string
		kind       string
	}{
		{"Ingress", func() (string, error) { return svc.IngressYAML(context.Background(), "prod", "web") }, "networking.k8s.io/v1", "Ingress"},
		{"PVC", func() (string, error) { return svc.PVCYAML(context.Background(), "prod", "data") }, "v1", "PersistentVolumeClaim"},
		{"HPA", func() (string, error) { return svc.HPAYAML(context.Background(), "prod", "web") }, "autoscaling/v2", "HorizontalPodAutoscaler"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := tc.fetch()
			if err != nil {
				t.Fatalf("%s YAML returned error: %v", tc.name, err)
			}
			if !strings.Contains(out, "apiVersion: "+tc.apiVersion) || !strings.Contains(out, "kind: "+tc.kind) {
				t.Errorf("%s YAML missing restored TypeMeta:\n%s", tc.name, out)
			}
		})
	}
}
