package main

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nereida/core"
)

// Every bound read/action method must guard against an uninitialised client
// before touching a cluster. This table calls each one on an App whose fleet is
// nil and asserts it returns the guard error rather than panicking — which also
// confirms requireFleet/clusterService are wired into every wrapper.
func TestBoundMethodsRequireInitialisedFleet(t *testing.T) {
	a, _ := newTestApp() // fleet is nil

	// Each entry adapts a bound method to a func() error, discarding any value.
	cases := map[string]func() error{
		// Read methods (onFleet).
		"GetPods":                     func() error { _, err := a.GetPods(nil, ""); return err },
		"GetDeployments":              func() error { _, err := a.GetDeployments(nil, ""); return err },
		"GetStatefulSets":             func() error { _, err := a.GetStatefulSets(nil, ""); return err },
		"GetDaemonSets":               func() error { _, err := a.GetDaemonSets(nil, ""); return err },
		"GetJobs":                     func() error { _, err := a.GetJobs(nil, ""); return err },
		"GetCronJobs":                 func() error { _, err := a.GetCronJobs(nil, ""); return err },
		"GetPersistentVolumeClaims":   func() error { _, err := a.GetPersistentVolumeClaims(nil, ""); return err },
		"GetIngresses":                func() error { _, err := a.GetIngresses(nil, ""); return err },
		"GetHorizontalPodAutoscalers": func() error { _, err := a.GetHorizontalPodAutoscalers(nil, ""); return err },
		"GetSecrets":                  func() error { _, err := a.GetSecrets(nil, ""); return err },
		"GetServices":                 func() error { _, err := a.GetServices(nil, ""); return err },
		"GetConfigMaps":               func() error { _, err := a.GetConfigMaps(nil, ""); return err },
		"GetEventFeed":                func() error { _, err := a.GetEventFeed(nil, ""); return err },
		"GetNodes":                    func() error { _, err := a.GetNodes(nil); return err },
		"GetPodMetrics":               func() error { _, err := a.GetPodMetrics(nil, ""); return err },
		"GetNodeMetrics":              func() error { _, err := a.GetNodeMetrics(nil); return err },
		"GetNamespaces":               func() error { _, err := a.GetNamespaces(nil); return err },

		// Per-object reads (onService).
		"GetPodContainers":       func() error { _, err := a.GetPodContainers("c", "ns", "p"); return err },
		"GetPodLogContainers":    func() error { _, err := a.GetPodLogContainers("c", "ns", "p"); return err },
		"GetPodResources":        func() error { _, err := a.GetPodResources("c", "ns", "p"); return err },
		"GetPodPorts":            func() error { _, err := a.GetPodPorts("c", "ns", "p"); return err },
		"GetDeploymentRevisions": func() error { _, err := a.GetDeploymentRevisions("c", "ns", "n"); return err },
		"GetPodRolloutHistory":   func() error { _, err := a.GetPodRolloutHistory("c", "ns", "p"); return err },
		"GetStatefulSetRevisions": func() error {
			_, err := a.GetStatefulSetRevisions("c", "ns", "n")
			return err
		},
		"GetDaemonSetRevisions": func() error { _, err := a.GetDaemonSetRevisions("c", "ns", "n"); return err },
		"GetEvents":             func() error { _, err := a.GetEvents("c", "ns", "n", "Pod", ""); return err },
		"GetServiceEndpoints":   func() error { _, err := a.GetServiceEndpoints("c", "ns", "n"); return err },

		// YAML reads (onService).
		"GetPodYAML":              func() error { _, err := a.GetPodYAML("c", "ns", "n"); return err },
		"GetDeploymentYAML":       func() error { _, err := a.GetDeploymentYAML("c", "ns", "n"); return err },
		"GetStatefulSetYAML":      func() error { _, err := a.GetStatefulSetYAML("c", "ns", "n"); return err },
		"GetConfigMapYAML":        func() error { _, err := a.GetConfigMapYAML("c", "ns", "n"); return err },
		"GetDaemonSetYAML":        func() error { _, err := a.GetDaemonSetYAML("c", "ns", "n"); return err },
		"GetJobYAML":              func() error { _, err := a.GetJobYAML("c", "ns", "n"); return err },
		"GetCronJobYAML":          func() error { _, err := a.GetCronJobYAML("c", "ns", "n"); return err },
		"GetPVCYAML":              func() error { _, err := a.GetPVCYAML("c", "ns", "n"); return err },
		"GetIngressYAML":          func() error { _, err := a.GetIngressYAML("c", "ns", "n"); return err },
		"GetHPAYAML":              func() error { _, err := a.GetHPAYAML("c", "ns", "n"); return err },
		"GetServiceYAML":          func() error { _, err := a.GetServiceYAML("c", "ns", "n"); return err },
		"GetNodeYAML":             func() error { _, err := a.GetNodeYAML("c", "n"); return err },
		"GetSecretYAML":           func() error { _, err := a.GetSecretYAML("c", "ns", "n"); return err },
		"GetSecretYAMLUnredacted": func() error { _, err := a.GetSecretYAMLUnredacted("c", "ns", "n"); return err },
		"CreateResourceYAML":      func() error { _, err := a.CreateResourceYAML("c", "Pod", "ns", "y"); return err },
		"ApplyResourceYAML":       func() error { _, err := a.ApplyResourceYAML("c", "Pod", "ns", "n", "y"); return err },

		// Action methods (onServiceErr). Scale calls pass valid replicas so they
		// clear validReplicas and reach the fleet guard.
		"DeletePod":                     func() error { return a.DeletePod("c", "ns", "n", "") },
		"ScaleDeployment":               func() error { return a.ScaleDeployment("c", "ns", "n", "", 1) },
		"RestartDeployment":             func() error { return a.RestartDeployment("c", "ns", "n", "") },
		"RollbackDeployment":            func() error { return a.RollbackDeployment("c", "ns", "n", "", 1) },
		"DeleteDeployment":              func() error { return a.DeleteDeployment("c", "ns", "n", "") },
		"SetDeploymentPaused":           func() error { return a.SetDeploymentPaused("c", "ns", "n", "", true) },
		"DeleteJob":                     func() error { return a.DeleteJob("c", "ns", "n", "") },
		"SetCronJobSuspended":           func() error { return a.SetCronJobSuspended("c", "ns", "n", "", true) },
		"TriggerCronJob":                func() error { _, err := a.TriggerCronJob("c", "ns", "n", ""); return err },
		"SetNodeUnschedulable":          func() error { return a.SetNodeUnschedulable("c", "n", "", true) },
		"ScaleStatefulSet":              func() error { return a.ScaleStatefulSet("c", "ns", "n", "", 1) },
		"RestartStatefulSet":            func() error { return a.RestartStatefulSet("c", "ns", "n", "") },
		"DeleteStatefulSet":             func() error { return a.DeleteStatefulSet("c", "ns", "n", "") },
		"RestartDaemonSet":              func() error { return a.RestartDaemonSet("c", "ns", "n", "") },
		"DeleteDaemonSet":               func() error { return a.DeleteDaemonSet("c", "ns", "n", "") },
		"SetJobSuspended":               func() error { return a.SetJobSuspended("c", "ns", "n", "", true) },
		"DeleteCronJob":                 func() error { return a.DeleteCronJob("c", "ns", "n", "") },
		"DeleteService":                 func() error { return a.DeleteService("c", "ns", "n", "") },
		"DeleteConfigMap":               func() error { return a.DeleteConfigMap("c", "ns", "n", "") },
		"DeleteSecret":                  func() error { return a.DeleteSecret("c", "ns", "n", "") },
		"DeletePersistentVolumeClaim":   func() error { return a.DeletePersistentVolumeClaim("c", "ns", "n", "") },
		"DeleteIngress":                 func() error { return a.DeleteIngress("c", "ns", "n", "") },
		"DeleteHorizontalPodAutoscaler": func() error { return a.DeleteHorizontalPodAutoscaler("c", "ns", "n", "") },
		"RollbackStatefulSet":           func() error { return a.RollbackStatefulSet("c", "ns", "n", "", 1) },
		"RollbackDaemonSet":             func() error { return a.RollbackDaemonSet("c", "ns", "n", "", 1) },
		"DrainNode":                     func() error { _, err := a.DrainNode("c", "n", ""); return err },
		"AWSConnectKeycloakClusters": func() error {
			_, err := a.AWSConnectKeycloakClusters("login-id", "arn:aws:iam::111111111111:role/Admin", []AWSProfileClusterRef{{Region: "us-east-1", Name: "n"}})
			return err
		},
	}

	for name, call := range cases {
		err := call()
		if err == nil {
			t.Errorf("%s: want guard error on a nil fleet, got nil", name)
			continue
		}
		if !strings.Contains(err.Error(), "not initialised") {
			t.Errorf("%s: err = %q, want it to mention the uninitialised client", name, err.Error())
		}
	}
}

func TestValidReplicas(t *testing.T) {
	for _, n := range []int{-1, int(math.MaxInt32) + 1} {
		if err := validReplicas(n); err == nil {
			t.Errorf("validReplicas(%d) = nil, want an out-of-range error", n)
		}
	}
	for _, n := range []int{0, 1, math.MaxInt32} {
		if err := validReplicas(n); err != nil {
			t.Errorf("validReplicas(%d) = %v, want nil", n, err)
		}
	}
}

func TestRequireFleet(t *testing.T) {
	a, _ := newTestApp()

	if _, err := a.requireFleet(); err == nil {
		t.Fatal("requireFleet on a nil fleet must error")
	}
	if _, err := a.clusterService("any"); err == nil {
		t.Fatal("clusterService on a nil fleet must error")
	}

	a.fleet = core.NewFleet()
	got, err := a.requireFleet()
	if err != nil || got != a.fleet {
		t.Fatalf("requireFleet after init = (%v, %v), want the fleet and no error", got, err)
	}
}

// onFleet is the shared spine of every read: with a fleet present it runs fn
// against a request-scoped (deadline-bearing) context and returns fn's result.
func TestOnFleetRunsWithDeadline(t *testing.T) {
	a, _ := newTestApp()
	a.fleet = core.NewFleet()

	ran := false
	got, err := onFleet(a, func(ctx context.Context, fleet *core.Fleet) (string, error) {
		ran = true
		if fleet == nil {
			t.Error("onFleet passed a nil fleet")
		}
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Error("onFleet must run fn under a deadline")
		} else if d := time.Until(deadline); d <= 0 || d > requestTimeout+time.Second {
			t.Errorf("deadline in %v, want roughly within requestTimeout (%v)", d, requestTimeout)
		}
		return "result", nil
	})
	if err != nil || got != "result" {
		t.Fatalf("onFleet = (%q, %v), want (result, nil)", got, err)
	}
	if !ran {
		t.Fatal("onFleet did not invoke fn")
	}
}

// The action spines must not invoke fn when the client is uninitialised.
func TestOnServiceSpinesGuardBeforeRunningFn(t *testing.T) {
	a, _ := newTestApp() // nil fleet

	if _, err := onService(a, "c", func(context.Context, *core.Service) (int, error) {
		t.Fatal("onService ran fn despite an uninitialised client")
		return 0, nil
	}); err == nil {
		t.Fatal("onService must error on a nil fleet")
	}

	if err := onServiceErr(a, "c", func(context.Context, *core.Service) error {
		t.Fatal("onServiceErr ran fn despite an uninitialised client")
		return nil
	}); err == nil {
		t.Fatal("onServiceErr must error on a nil fleet")
	}
}

// GetContexts and GetDefaultNamespace read the kubeconfig directly (no cluster
// connection), so they work against a temp kubeconfig.
func TestGetContextsAndDefaultNamespace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	cfg := `apiVersion: v1
kind: Config
current-context: ctx-a
contexts:
- name: ctx-a
  context:
    cluster: c1
    user: u1
    namespace: team-ns
- name: ctx-b
  context:
    cluster: c1
    user: u1
clusters:
- name: c1
  cluster:
    server: https://example.invalid
users:
- name: u1
  user: {}
`
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}
	t.Setenv("KUBECONFIG", path)

	a, _ := newTestApp()

	contexts, err := a.GetContexts()
	if err != nil {
		t.Fatalf("GetContexts: %v", err)
	}
	if len(contexts) != 2 {
		t.Fatalf("GetContexts returned %d contexts, want 2", len(contexts))
	}
	// SortContexts puts the current context first.
	if contexts[0].Name != "ctx-a" || !contexts[0].Current {
		t.Errorf("first context = %+v, want ctx-a marked current", contexts[0])
	}

	if ns, err := a.GetDefaultNamespace("ctx-a"); err != nil || ns != "team-ns" {
		t.Errorf("GetDefaultNamespace(ctx-a) = (%q, %v), want (team-ns, nil)", ns, err)
	}
	// A context without a namespace, and an unknown context, both yield "".
	if ns, err := a.GetDefaultNamespace("ctx-b"); err != nil || ns != "" {
		t.Errorf("GetDefaultNamespace(ctx-b) = (%q, %v), want empty", ns, err)
	}
	if ns, err := a.GetDefaultNamespace("nope"); err != nil || ns != "" {
		t.Errorf("GetDefaultNamespace(nope) = (%q, %v), want empty for an unknown context", ns, err)
	}
}

func TestDisconnectContextsToleratesNilFleetAndUnknownNames(t *testing.T) {
	a, _ := newTestApp()
	a.DisconnectContexts([]string{"c"}) // nil fleet: must be a no-op, not a panic

	a.fleet = core.NewFleet()
	a.DisconnectContexts([]string{"never-connected"}) // unknown context: no-op, no panic

	// Disconnecting leaves the fleet intact and usable.
	if _, err := a.requireFleet(); err != nil {
		t.Fatalf("fleet unusable after DisconnectContexts: %v", err)
	}
}
