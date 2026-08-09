package core

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

// podOnNode builds a pod bound to `node` with optional controller/mirror/phase traits.
func podOnNode(name, node, ownerKind string, mirror bool, phase corev1.PodPhase) *corev1.Pod {
	p := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "prod"},
		Spec:       corev1.PodSpec{NodeName: node},
		Status:     corev1.PodStatus{Phase: phase},
	}
	if ownerKind != "" {
		p.OwnerReferences = []metav1.OwnerReference{{
			APIVersion: "apps/v1", Kind: ownerKind, Name: "owner", UID: "owner-uid", Controller: new(true),
		}}
	}
	if mirror {
		p.Annotations = map[string]string{corev1.MirrorPodAnnotationKey: "abc123"}
	}
	return p
}

func TestDrainNodeCordonsAndEvictsEligiblePods(t *testing.T) {
	client := fake.NewSimpleClientset(
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "worker-1", UID: "node-uid"}},
		podOnNode("web", "worker-1", "ReplicaSet", false, corev1.PodRunning),   // evicted
		podOnNode("fluentd", "worker-1", "DaemonSet", false, corev1.PodRunning), // skipped (daemonset)
		podOnNode("static", "worker-1", "", true, corev1.PodRunning),            // skipped (mirror)
		podOnNode("job-done", "worker-1", "Job", false, corev1.PodSucceeded),    // skipped (terminal)
		podOnNode("elsewhere", "worker-2", "ReplicaSet", false, corev1.PodRunning), // other node, untouched
	)
	svc := &Service{clientset: client}

	res, err := svc.DrainNode(context.Background(), "worker-1", "node-uid")
	if err != nil {
		t.Fatalf("DrainNode: %v", err)
	}
	if res.Evicted != 1 {
		t.Errorf("evicted = %d, want 1", res.Evicted)
	}
	if res.Skipped != 3 {
		t.Errorf("skipped = %d, want 3 (daemonset + mirror + terminal)", res.Skipped)
	}
	if len(res.Failures) != 0 {
		t.Errorf("unexpected failures: %v", res.Failures)
	}

	// The node is cordoned.
	node, err := client.CoreV1().Nodes().Get(context.Background(), "worker-1", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get node: %v", err)
	}
	if !node.Spec.Unschedulable {
		t.Error("node should be cordoned after drain")
	}

	// Exactly one eviction was requested via the eviction subresource.
	evictions := 0
	for _, a := range client.Actions() {
		if a.GetVerb() == "create" && a.GetSubresource() == "eviction" {
			evictions++
		}
	}
	if evictions != 1 {
		t.Fatalf("got %d eviction actions, want 1", evictions)
	}

	// A stale row UID must be rejected before cordoning.
	if _, err := svc.DrainNode(context.Background(), "worker-1", "stale"); err == nil {
		t.Fatal("DrainNode accepted a stale UID")
	}
}
