package mcpserver

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// writeKubeconfig writes a minimal single-context kubeconfig and points
// KUBECONFIG at it for the duration of the test.
func writeKubeconfig(t *testing.T, currentContext, namespace string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	cfg := `apiVersion: v1
kind: Config
current-context: ` + currentContext + `
contexts:
- name: ` + currentContext + `
  context:
    cluster: c1
    user: u1
    namespace: ` + namespace + `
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
}

// expectedTools is the read-only tool surface NewServer must register.
// It pins the public contract: adding or dropping a tool must update this list.
var expectedTools = []string{
	"list_contexts", "get_default_namespace",
	"list_pods", "list_deployments", "list_statefulsets", "list_daemonsets",
	"list_jobs", "list_cronjobs", "list_pvcs", "list_ingresses", "list_hpas",
	"list_secrets", "list_services", "list_configmaps", "list_event_feed",
	"list_nodes", "list_pod_metrics", "list_node_metrics", "list_namespaces",
	"get_pod_containers", "get_pod_ports", "get_pod_resources",
	"get_deployment_revisions", "get_events", "get_service_endpoints",
	"get_yaml", "read_pod_logs", "read_aggregated_logs",
	"get_workload_pod_selector",
	"start_pod_log_stream", "start_aggregated_log_stream",
	"read_stream", "stop_stream",
}

// TestNewServerRegistersExpectedTools drives a real client over an in-memory
// transport and asserts the server exposes exactly the expected tool set. This
// exercises NewServer, registerReadTools, addTool, and the list* adapters.
func TestNewServerRegistersExpectedTools(t *testing.T) {
	ctx := context.Background()
	server, shutdown := NewServer(ctx)
	defer shutdown()

	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server.Connect: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := client.Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}
	defer func() { _ = cs.Close() }()

	res, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}

	got := make([]string, 0, len(res.Tools))
	for _, tool := range res.Tools {
		got = append(got, tool.Name)
	}
	want := append([]string(nil), expectedTools...)
	sort.Strings(got)
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("registered %d tools, want %d\n got: %v\nwant: %v", len(got), len(want), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tool set mismatch at %d: got %q, want %q\n got: %v\nwant: %v", i, got[i], want[i], got, want)
		}
	}
}

// TestTeardownFreesSessionSlot verifies that tearing a session down returns its
// slot to the capped pool. The cap itself is covered by TestAddSessionEnforcesLimit.
func TestTeardownFreesSessionSlot(t *testing.T) {
	s := newServerState()
	var first *streamSession
	for i := range maxSessions {
		session, err := s.addSession(func() {})
		if err != nil {
			t.Fatalf("addSession %d returned error: %v", i, err)
		}
		if i == 0 {
			first = session
		}
	}
	if _, err := s.addSession(func() {}); err == nil {
		t.Fatalf("addSession past the limit of %d should error", maxSessions)
	}

	// Freeing one slot lets the next session in.
	s.teardownSession(first)
	if _, err := s.addSession(func() {}); err != nil {
		t.Fatalf("addSession after freeing a slot returned error: %v", err)
	}
}

// TestShutdownTearsDownSessions verifies shutdown cancels every live session and
// empties the session map.
func TestShutdownTearsDownSessions(t *testing.T) {
	s := newServerState()
	canceled := make([]bool, 3)
	for i := range canceled {
		if _, err := s.addSession(func() { canceled[i] = true }); err != nil {
			t.Fatalf("addSession: %v", err)
		}
	}

	s.shutdown()

	for i, c := range canceled {
		if !c {
			t.Errorf("session %d cancel func was not invoked by shutdown", i)
		}
	}
	s.mu.Lock()
	remaining := len(s.sessions)
	s.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("shutdown left %d sessions behind", remaining)
	}
}

// TestReapStale verifies idle sessions are retired while active ones survive.
func TestReapStale(t *testing.T) {
	s := newServerState()
	staleCanceled := false
	stale, err := s.addSession(func() { staleCanceled = true })
	if err != nil {
		t.Fatalf("addSession stale: %v", err)
	}
	fresh, err := s.addSession(func() {})
	if err != nil {
		t.Fatalf("addSession fresh: %v", err)
	}

	now := time.Now()
	stale.mu.Lock()
	stale.lastActivity = now.Add(-2 * sessionIdleTTL)
	stale.mu.Unlock()
	fresh.mu.Lock()
	fresh.lastActivity = now
	fresh.mu.Unlock()

	s.reapStale(now)

	if !staleCanceled {
		t.Errorf("idle session was not canceled")
	}
	if _, err := s.getSession(stale.id); err == nil {
		t.Errorf("idle session was not removed from the map")
	}
	if _, err := s.getSession(fresh.id); err != nil {
		t.Errorf("active session was reaped: %v", err)
	}
}

// TestSelectedContexts verifies the current kubeconfig context is the fallback
// and that an explicit selection passes through untouched.
func TestSelectedContexts(t *testing.T) {
	writeKubeconfig(t, "ctx-a", "team-ns")

	if got := selectedContexts(nil); len(got) != 1 || got[0] != "ctx-a" {
		t.Fatalf("selectedContexts(nil) = %v, want [ctx-a]", got)
	}
	if got := selectedContexts([]string{"x", "y"}); len(got) != 2 || got[0] != "x" || got[1] != "y" {
		t.Fatalf("selectedContexts([x y]) = %v, want passthrough", got)
	}
}

// TestListContextsAndDefaultNamespace covers the kubeconfig-only handlers, which
// resolve without connecting to a cluster.
func TestListContextsAndDefaultNamespace(t *testing.T) {
	writeKubeconfig(t, "ctx-a", "team-ns")
	s := newServerState()
	ctx := context.Background()

	contexts, err := s.listContexts(ctx, emptyArgs{})
	if err != nil {
		t.Fatalf("listContexts: %v", err)
	}
	if len(contexts.Items) != 1 || contexts.Items[0].Name != "ctx-a" {
		t.Fatalf("listContexts = %+v, want one ctx-a", contexts.Items)
	}

	// Empty context resolves to the current context's namespace.
	got, err := s.getDefaultNamespace(ctx, contextNameArgs{})
	if err != nil {
		t.Fatalf("getDefaultNamespace(current): %v", err)
	}
	if got.Value != "team-ns" {
		t.Fatalf("getDefaultNamespace(current) = %q, want team-ns", got.Value)
	}

	// Named context resolves the same way.
	got, err = s.getDefaultNamespace(ctx, contextNameArgs{Context: "ctx-a"})
	if err != nil {
		t.Fatalf("getDefaultNamespace(ctx-a): %v", err)
	}
	if got.Value != "team-ns" {
		t.Fatalf("getDefaultNamespace(ctx-a) = %q, want team-ns", got.Value)
	}

	// An unknown context yields an empty namespace, not an error.
	got, err = s.getDefaultNamespace(ctx, contextNameArgs{Context: "nope"})
	if err != nil {
		t.Fatalf("getDefaultNamespace(nope): %v", err)
	}
	if got.Value != "" {
		t.Fatalf("getDefaultNamespace(nope) = %q, want empty", got.Value)
	}
}

// TestServiceHandlersErrorOnUnknownContext verifies the per-object handlers
// surface the service-resolution error for a context absent from kubeconfig
// rather than panicking on a nil service.
func TestServiceHandlersErrorOnUnknownContext(t *testing.T) {
	writeKubeconfig(t, "ctx-a", "team-ns")
	s := newServerState()
	ctx := context.Background()
	const bad = "does-not-exist"

	calls := map[string]func() error{
		"get_pod_containers": func() error {
			_, err := s.getPodContainers(ctx, podRefArgs{Context: bad})
			return err
		},
		"get_pod_ports": func() error {
			_, err := s.getPodPorts(ctx, podRefArgs{Context: bad})
			return err
		},
		"get_pod_resources": func() error {
			_, err := s.getPodResources(ctx, podRefArgs{Context: bad})
			return err
		},
		"get_deployment_revisions": func() error {
			_, err := s.getDeploymentRevisions(ctx, deploymentRefArgs{Context: bad})
			return err
		},
		"get_events": func() error {
			_, err := s.getEvents(ctx, eventsArgs{Context: bad})
			return err
		},
		"get_service_endpoints": func() error {
			_, err := s.getServiceEndpoints(ctx, objectRefArgs{Context: bad})
			return err
		},
		"get_yaml": func() error {
			_, err := s.getYAML(ctx, yamlArgs{Context: bad, Kind: "pod"})
			return err
		},
		"read_pod_logs": func() error {
			_, err := s.readPodLogs(ctx, podLogArgs{Context: bad})
			return err
		},
		"read_aggregated_logs": func() error {
			_, err := s.readAggregatedLogs(ctx, aggregatedLogArgs{Context: bad})
			return err
		},
		"get_workload_pod_selector": func() error {
			_, err := s.getWorkloadPodSelector(ctx, selectorArgs{Context: bad})
			return err
		},
		"start_pod_log_stream": func() error {
			_, err := s.startPodLogStream(ctx, podLogStreamArgs{Context: bad})
			return err
		},
		"start_aggregated_log_stream": func() error {
			_, err := s.startAggregatedLogStream(ctx, aggregatedLogStreamArgs{Context: bad})
			return err
		},
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if err := call(); err == nil {
				t.Fatalf("%s with unknown context should return an error", name)
			}
		})
	}
}
