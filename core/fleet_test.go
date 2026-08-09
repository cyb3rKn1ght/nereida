package core

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

// fleetService builds a Service backed by a fake clientset for a fake cluster.
func fleetService(objects ...runtime.Object) *Service {
	return &Service{clientset: fake.NewSimpleClientset(objects...)}
}

// failingService returns a Service whose pod/namespace listing always errors.
func failingService() *Service {
	cs := fake.NewSimpleClientset()
	cs.PrependReactor("list", "*", func(ktesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("connection refused")
	})
	return &Service{clientset: cs}
}

// unreachableService returns a Service whose listing fails with a real connection-refused dial error.
func unreachableService() *Service {
	cs := fake.NewSimpleClientset()
	cs.PrependReactor("list", "*", func(ktesting.Action) (bool, runtime.Object, error) {
		return true, nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
	})
	return &Service{clientset: cs}
}

// authFailingService returns a Service whose listing fails with an RBAC/auth error.
func authFailingService() *Service {
	cs := fake.NewSimpleClientset()
	cs.PrependReactor("list", "*", func(ktesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New(`pods is forbidden: User "x" cannot list resource "pods"`)
	})
	return &Service{clientset: cs}
}

func pod(name string) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "prod"}}
}

func namespace(name string) *corev1.Namespace {
	return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}
}

func TestFleetPodsMergesAndTagsByCluster(t *testing.T) {
	f := newFleetWithServices(
		map[string]*Service{
			"ctx-a": fleetService(pod("a-pod")),
			"ctx-b": fleetService(pod("b-pod")),
		},
		map[string]string{"ctx-a": "alpha", "ctx-b": "beta"},
	)

	res := f.Pods(context.Background(), []string{"ctx-a", "ctx-b"}, "")

	if len(res.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", res.Errors)
	}
	if len(res.Items) != 2 {
		t.Fatalf("got %d pods, want 2", len(res.Items))
	}
	// Rows are grouped in the requested context order.
	if res.Items[0].Name != "a-pod" || res.Items[0].Context != "ctx-a" || res.Items[0].Cluster != "alpha" {
		t.Fatalf("row 0 = %+v, want a-pod/ctx-a/alpha", res.Items[0])
	}
	if res.Items[1].Name != "b-pod" || res.Items[1].Context != "ctx-b" || res.Items[1].Cluster != "beta" {
		t.Fatalf("row 1 = %+v, want b-pod/ctx-b/beta", res.Items[1])
	}
}

func TestFleetPodsReturnsPartialResultsOnContextError(t *testing.T) {
	f := newFleetWithServices(
		map[string]*Service{
			"ctx-good": fleetService(pod("ok-pod")),
			"ctx-bad":  failingService(),
		},
		map[string]string{"ctx-good": "alpha", "ctx-bad": "beta"},
	)

	res := f.Pods(context.Background(), []string{"ctx-good", "ctx-bad"}, "")

	if len(res.Items) != 1 || res.Items[0].Name != "ok-pod" {
		t.Fatalf("items = %+v, want just ok-pod", res.Items)
	}
	if len(res.Errors) != 1 {
		t.Fatalf("got %d errors, want 1: %+v", len(res.Errors), res.Errors)
	}
	if res.Errors[0].Context != "ctx-bad" || res.Errors[0].Error == "" {
		t.Fatalf("error = %+v, want one tagged ctx-bad", res.Errors[0])
	}
}

func TestFleetEvictsCachedClientWhenUnreachable(t *testing.T) {
	f := newFleetWithServices(
		map[string]*Service{"ctx-bad": unreachableService()},
		map[string]string{"ctx-bad": "beta"},
	)

	res := f.Pods(context.Background(), []string{"ctx-bad"}, "")
	if len(res.Errors) != 1 {
		t.Fatalf("got %d errors, want 1: %+v", len(res.Errors), res.Errors)
	}

	// A network-level failure means the endpoint may have moved, so the stale client is dropped.
	f.mu.RLock()
	_, cached := f.services["ctx-bad"]
	f.mu.RUnlock()
	if cached {
		t.Fatalf("unreachable context should have been evicted from the client cache")
	}
}

func TestFleetKeepsCachedClientOnAuthError(t *testing.T) {
	svc := authFailingService()
	f := newFleetWithServices(
		map[string]*Service{"ctx-rbac": svc},
		map[string]string{"ctx-rbac": "beta"},
	)

	res := f.Pods(context.Background(), []string{"ctx-rbac"}, "")
	if len(res.Errors) != 1 {
		t.Fatalf("got %d errors, want 1: %+v", len(res.Errors), res.Errors)
	}

	// The server answered — rebuilding wouldn't help and would re-run exec credential plugins.
	f.mu.RLock()
	got := f.services["ctx-rbac"]
	f.mu.RUnlock()
	if got == nil || got.svc != svc {
		t.Fatalf("auth error should not evict the cached client")
	}
}

func node(name string) *corev1.Node {
	return &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}},
		},
	}
}

func TestFleetNodesMergesAndTagsByCluster(t *testing.T) {
	f := newFleetWithServices(
		map[string]*Service{
			"ctx-a": fleetService(node("a-node")),
			"ctx-b": fleetService(node("b-node")),
		},
		map[string]string{"ctx-a": "alpha", "ctx-b": "beta"},
	)

	res := f.Nodes(context.Background(), []string{"ctx-a", "ctx-b"})

	if len(res.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", res.Errors)
	}
	if len(res.Items) != 2 {
		t.Fatalf("got %d nodes, want 2", len(res.Items))
	}
	if res.Items[0].Name != "a-node" || res.Items[0].Context != "ctx-a" || res.Items[0].Cluster != "alpha" {
		t.Fatalf("row 0 = %+v, want a-node/ctx-a/alpha", res.Items[0])
	}
	if res.Items[1].Name != "b-node" || res.Items[1].Cluster != "beta" {
		t.Fatalf("row 1 = %+v, want b-node/.../beta", res.Items[1])
	}
}

func TestFleetNamespacesUnion(t *testing.T) {
	f := newFleetWithServices(
		map[string]*Service{
			"ctx-a": fleetService(namespace("prod"), namespace("dev")),
			"ctx-b": fleetService(namespace("prod"), namespace("stage")),
		},
		map[string]string{"ctx-a": "alpha", "ctx-b": "beta"},
	)

	got, errs := f.Namespaces(context.Background(), []string{"ctx-a", "ctx-b"})
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %+v", errs)
	}
	// Service.Namespaces prepends ""; the union dedupes "prod" and sorts. "" sorts first.
	want := []string{"", "dev", "prod", "stage"}
	if len(got) != len(want) {
		t.Fatalf("namespaces = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("namespaces = %v, want %v", got, want)
		}
	}
}

func TestFleetServiceRoutesActionsToTheRightCluster(t *testing.T) {
	svcA := fleetService(pod("a-pod"))
	svcB := fleetService(pod("b-pod"))
	f := newFleetWithServices(
		map[string]*Service{"ctx-a": svcA, "ctx-b": svcB},
		map[string]string{"ctx-a": "alpha", "ctx-b": "beta"},
	)

	got, err := f.Service("ctx-b")
	if err != nil {
		t.Fatalf("Service(ctx-b) error: %v", err)
	}
	if got != svcB {
		t.Fatalf("Service(ctx-b) returned the wrong cached client")
	}
}

func TestFleetRegisterServiceIsReturnedByService(t *testing.T) {
	f := NewFleet()
	svc := fleetService(pod("aws-pod"))
	f.RegisterService("aws:111111111111:us-east-1:my-cluster", svc, "my-cluster")

	got, err := f.Service("aws:111111111111:us-east-1:my-cluster")
	if err != nil {
		t.Fatalf("Service: %v", err)
	}
	if got != svc {
		t.Fatal("Service returned a different client than the one registered")
	}
}

func TestFleetRegisterServiceSurvivesRepeatedServiceCalls(t *testing.T) {
	// A synthetic context has no kubeconfig entry, so contextFingerprint
	// returns "" for it; Service must not mistake that for "needs a
	// kubeconfig-driven reconnect" and silently drop the registered client.
	f := NewFleet()
	svc := fleetService(pod("aws-pod"))
	f.RegisterService("aws:acct:region:cluster", svc, "cluster")

	for range 3 {
		got, err := f.Service("aws:acct:region:cluster")
		if err != nil {
			t.Fatalf("Service: %v", err)
		}
		if got != svc {
			t.Fatal("Service stopped returning the registered client")
		}
	}
}

func TestFleetRegisterServiceReplacesPrevious(t *testing.T) {
	f := NewFleet()
	first := fleetService(pod("first"))
	second := fleetService(pod("second"))
	f.RegisterService("aws:acct:region:cluster", first, "cluster")
	f.RegisterService("aws:acct:region:cluster", second, "cluster")

	got, err := f.Service("aws:acct:region:cluster")
	if err != nil {
		t.Fatalf("Service: %v", err)
	}
	if got != second {
		t.Fatal("Service returned the replaced client instead of the new one")
	}
}

func TestFleetRegisteredContexts(t *testing.T) {
	f := NewFleet()
	f.RegisterService("aws:acct:us-west-2:beta", fleetService(), "beta-cluster")
	f.RegisterService("aws:acct:us-east-1:alpha", fleetService(), "alpha-cluster")

	got := f.RegisteredContexts()
	if len(got) != 2 {
		t.Fatalf("RegisteredContexts = %+v, want 2 entries", got)
	}
	// SortContexts orders alphabetically by name when none is "current".
	if got[0].Name != "aws:acct:us-east-1:alpha" || got[0].Cluster != "alpha-cluster" {
		t.Fatalf("unexpected first entry: %+v", got[0])
	}
	if got[1].Name != "aws:acct:us-west-2:beta" || got[1].Cluster != "beta-cluster" {
		t.Fatalf("unexpected second entry: %+v", got[1])
	}
}

func TestFleetRegisteredContextsExcludesKubeconfigConnectedServices(t *testing.T) {
	// newFleetWithServices seeds services the way a kubeconfig-driven connect
	// does (not synthetic), so they must never show up as "registered".
	f := newFleetWithServices(map[string]*Service{"ctx-a": fleetService()}, nil)
	f.RegisterService("aws:acct:region:cluster", fleetService(), "cluster")

	got := f.RegisteredContexts()
	if len(got) != 1 || got[0].Name != "aws:acct:region:cluster" {
		t.Fatalf("RegisteredContexts = %+v, want only the synthetic entry", got)
	}
}

func TestFleetDisconnectIsNoOpForSyntheticContext(t *testing.T) {
	// Unlike a kubeconfig context, a synthetic one (e.g. an AWS-connected
	// EKS cluster) has nothing to rebuild from — NewServiceForContext would
	// just fail to find a kubeconfig entry with this name. Disconnect must
	// leave it cached rather than stranding it, so deselecting it in the
	// context picker (see app.go's DisconnectContexts) doesn't make it
	// unreconnectable.
	f := NewFleet()
	svc := fleetService(pod("aws-pod"))
	f.RegisterService("aws:acct:region:cluster", svc, "cluster")

	f.Disconnect("aws:acct:region:cluster")

	got, err := f.Service("aws:acct:region:cluster")
	if err != nil {
		t.Fatalf("Service after Disconnect: %v", err)
	}
	if got != svc {
		t.Fatal("Disconnect evicted the synthetic client; Service rebuilt (or failed) instead of reusing it")
	}
}

func TestFleetRegisteredContextsSurvivesDisconnect(t *testing.T) {
	f := NewFleet()
	f.RegisterService("aws:acct:region:cluster", fleetService(), "cluster")

	f.Disconnect("aws:acct:region:cluster")

	got := f.RegisteredContexts()
	if len(got) != 1 || got[0].Name != "aws:acct:region:cluster" {
		t.Fatalf("RegisteredContexts after Disconnect = %+v, want the synthetic entry still listed", got)
	}
}

func TestFleetKeepsSyntheticClientOnUnreachableError(t *testing.T) {
	// Mirrors TestFleetEvictsCachedClientWhenUnreachable, but for a
	// synthetic (AWS) context: fleetList's auto-evict-on-unreachable path
	// (core/fleet.go) must not strand it after a transient network error,
	// since there's no kubeconfig entry to reconnect from afterward.
	f := NewFleet()
	svc := unreachableService()
	f.RegisterService("aws:acct:region:cluster", svc, "cluster")

	res := f.Pods(context.Background(), []string{"aws:acct:region:cluster"}, "")
	if len(res.Errors) != 1 {
		t.Fatalf("got %d errors, want 1: %+v", len(res.Errors), res.Errors)
	}

	got, err := f.Service("aws:acct:region:cluster")
	if err != nil {
		t.Fatalf("Service after unreachable error: %v", err)
	}
	if got != svc {
		t.Fatal("unreachable error evicted the synthetic client; a retry can no longer reuse it")
	}
}
