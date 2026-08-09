// Package mcpserver exposes nereida's read-only Kubernetes tools over MCP.
package mcpserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"nereida/core"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/yaml"
)

const (
	defaultRequestTimeout = 15 * time.Second
	defaultStreamTimeout  = 750 * time.Millisecond
	defaultLogTailLines   = int64(500)
	defaultMaxBytes       = int64(1024 * 1024)
	// maxAllowedBytes caps a caller-supplied maxBytes.
	maxAllowedBytes = int64(16 * 1024 * 1024)
	// maxRequestTimeoutSeconds is the ceiling on a caller-supplied read timeout.
	maxRequestTimeoutSeconds = 600
	// maxSessions caps live stream sessions.
	maxSessions = 64
	// sessionIdleTTL retires a stream that hasn't been read or stopped within the window.
	sessionIdleTTL = 10 * time.Minute
)

type serverState struct {
	fleet *core.Fleet

	// baseCtx is the parent for every long-lived stream context.
	baseCtx context.Context

	mu       sync.Mutex
	seq      atomic.Uint64
	sessions map[string]*streamSession
}

type streamSession struct {
	id     string
	kind   string
	cancel context.CancelFunc
	out    chan string

	// readMu serializes a whole read_stream operation.
	readMu sync.Mutex

	mu           sync.Mutex
	outputClosed bool
	// pending holds the tail of a chunk that did not fit within a read_stream byte limit.
	pending string
	// lastActivity is when the session was created or last read.
	lastActivity time.Time
}

func newServerState() *serverState {
	return &serverState{
		fleet:    core.NewFleet(),
		baseCtx:  context.Background(),
		sessions: make(map[string]*streamSession),
	}
}

// NewServer builds a read-only MCP server.
// The returned shutdown function cancels streams and releases server resources.
func NewServer(ctx context.Context) (server *mcp.Server, shutdown func()) {
	runCtx, cancel := context.WithCancel(ctx)

	state := newServerState()
	state.baseCtx = runCtx

	server = mcp.NewServer(&mcp.Implementation{Name: "nereida-mcp", Version: "0.1.0"}, nil)
	state.registerReadTools(server)

	go state.reapIdleSessions(runCtx)

	return server, func() {
		cancel()
		state.shutdown()
	}
}

// Run serves the read-only MCP server over standard input and output until ctx ends.
func Run(ctx context.Context) error {
	log.SetOutput(os.Stderr)

	server, shutdown := NewServer(ctx)
	defer shutdown()

	return server.Run(ctx, &mcp.StdioTransport{})
}

func (s *serverState) shutdown() {
	s.mu.Lock()
	sessions := make([]*streamSession, 0, len(s.sessions))
	for _, session := range s.sessions {
		sessions = append(sessions, session)
	}
	s.mu.Unlock()
	for _, session := range sessions {
		s.teardownSession(session)
	}
}

func (s *serverState) reapIdleSessions(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.reapStale(time.Now())
		}
	}
}

func (s *serverState) reapStale(now time.Time) {
	s.mu.Lock()
	var stale []*streamSession
	for _, session := range s.sessions {
		session.mu.Lock()
		idle := now.Sub(session.lastActivity)
		session.mu.Unlock()
		if idle > sessionIdleTTL {
			stale = append(stale, session)
		}
	}
	s.mu.Unlock()
	for _, session := range stale {
		s.teardownSession(session)
	}
}

func addTool[In, Out any](server *mcp.Server, name, description string, fn func(context.Context, In) (Out, error)) {
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description},
		func(ctx context.Context, _ *mcp.CallToolRequest, input In) (*mcp.CallToolResult, Out, error) {
			out, err := fn(ctx, input)
			return nil, out, err
		})
}

// listFleet adapts a Fleet list method taking (contexts, namespace) into a tool
// handler over listArgs. Pass the method expression, e.g. (*core.Fleet).Pods.
func listFleet[R any](s *serverState, fn func(*core.Fleet, context.Context, []string, string) R) func(context.Context, listArgs) (R, error) {
	return func(ctx context.Context, args listArgs) (R, error) {
		c, cancel := requestContext(ctx, 0)
		defer cancel()
		return fn(s.fleet, c, selectedContexts(args.Contexts), args.Namespace), nil
	}
}

// listFleetByContext adapts a cluster-scoped Fleet list method taking only
// contexts into a tool handler over contextsOnlyArgs.
func listFleetByContext[R any](s *serverState, fn func(*core.Fleet, context.Context, []string) R) func(context.Context, contextsOnlyArgs) (R, error) {
	return func(ctx context.Context, args contextsOnlyArgs) (R, error) {
		c, cancel := requestContext(ctx, 0)
		defer cancel()
		return fn(s.fleet, c, selectedContexts(args.Contexts)), nil
	}
}

func (s *serverState) registerReadTools(server *mcp.Server) {
	addTool(server, "list_contexts", "List kubeconfig contexts without connecting to clusters.", s.listContexts)
	addTool(server, "get_default_namespace", "Return the kubeconfig namespace for a context. Empty context uses the current context.", s.getDefaultNamespace)

	addTool(server, "list_pods", "List pods across contexts. Empty contexts uses the current context.", listFleet(s, (*core.Fleet).Pods))
	addTool(server, "list_deployments", "List deployments across contexts. Empty contexts uses the current context.", listFleet(s, (*core.Fleet).Deployments))
	addTool(server, "list_statefulsets", "List StatefulSets across contexts. Empty contexts uses the current context.", listFleet(s, (*core.Fleet).StatefulSets))
	addTool(server, "list_daemonsets", "List DaemonSets across contexts. Empty contexts uses the current context.", listFleet(s, (*core.Fleet).DaemonSets))
	addTool(server, "list_jobs", "List Jobs (status, completions, duration) across contexts. Empty contexts uses the current context.", listFleet(s, (*core.Fleet).Jobs))
	addTool(server, "list_cronjobs", "List CronJobs (schedule, suspend, last run) across contexts. Empty contexts uses the current context.", listFleet(s, (*core.Fleet).CronJobs))
	addTool(server, "list_pvcs", "List PersistentVolumeClaims (status, bound volume, capacity) across contexts. Empty contexts uses the current context.", listFleet(s, (*core.Fleet).PersistentVolumeClaims))
	addTool(server, "list_ingresses", "List Ingresses (class, hosts, address) across contexts. Empty contexts uses the current context.", listFleet(s, (*core.Fleet).Ingresses))
	addTool(server, "list_hpas", "List HorizontalPodAutoscalers (target ref, current vs target metrics, replica bounds) across contexts. Empty contexts uses the current context.", listFleet(s, (*core.Fleet).HorizontalPodAutoscalers))
	addTool(server, "list_secrets", "List Secret metadata across contexts. Values are not returned.", listFleet(s, (*core.Fleet).Secrets))
	addTool(server, "list_services", "List Services across contexts. Empty contexts uses the current context.", listFleet(s, (*core.Fleet).Services))
	addTool(server, "list_configmaps", "List ConfigMaps across contexts. Empty contexts uses the current context.", listFleet(s, (*core.Fleet).ConfigMaps))
	addTool(server, "list_event_feed", "List newest-first Kubernetes events across contexts.", listFleet(s, (*core.Fleet).EventFeed))
	addTool(server, "list_nodes", "List nodes across contexts. Empty contexts uses the current context.", listFleetByContext(s, (*core.Fleet).Nodes))
	addTool(server, "list_pod_metrics", "List current pod CPU and memory metrics across contexts.", listFleet(s, (*core.Fleet).PodMetrics))
	addTool(server, "list_node_metrics", "List current node CPU and memory metrics across contexts.", listFleetByContext(s, (*core.Fleet).NodeMetrics))
	addTool(server, "list_namespaces", "List the union of namespaces across contexts.", s.listNamespaces)

	addTool(server, "get_pod_containers", "List container names in a pod.", s.getPodContainers)
	addTool(server, "get_pod_ports", "List declared container ports in a pod.", s.getPodPorts)
	addTool(server, "get_pod_resources", "List per-container CPU/memory requests and limits for a pod (OOM-kill and throttling diagnosis; pairs with list_pod_metrics).", s.getPodResources)
	addTool(server, "get_deployment_revisions", "List a Deployment's rollout history newest-first: revision, images, pod-template-hash, change-cause.", s.getDeploymentRevisions)
	addTool(server, "get_events", "List events for one Kubernetes object.", s.getEvents)
	addTool(server, "get_service_endpoints", "List EndpointSlice-backed endpoints for a Service.", s.getServiceEndpoints)
	addTool(server, "get_yaml", "Return cleaned YAML for a supported resource kind.", s.getYAML)
	addTool(server, "read_pod_logs", "Read bounded pod logs without leaving a stream open.", s.readPodLogs)
	addTool(server, "read_aggregated_logs", "Read bounded aggregated logs for pods selected directly or by workload.", s.readAggregatedLogs)
	addTool(server, "get_workload_pod_selector", "Resolve a workload to the label selector matching its pods.", s.getWorkloadPodSelector)

	addTool(server, "start_pod_log_stream", "Start a pod log stream. Use read_stream and stop_stream with the returned id.", s.startPodLogStream)
	addTool(server, "start_aggregated_log_stream", "Start an aggregated workload/pod-selector log stream. Use read_stream and stop_stream.", s.startAggregatedLogStream)
	addTool(server, "read_stream", "Read buffered output from a previously started log stream.", s.readStream)
	addTool(server, "stop_stream", "Stop and remove a previously started log stream.", s.stopStream)
}

type emptyArgs struct{}

type contextNameArgs struct {
	Context string `json:"context" jsonschema:"kubeconfig context name; empty means current context"`
}

type contextsOnlyArgs struct {
	Contexts []string `json:"contexts" jsonschema:"kubeconfig contexts; empty means current context"`
}

type listArgs struct {
	Contexts  []string `json:"contexts" jsonschema:"kubeconfig contexts; empty means current context"`
	Namespace string   `json:"namespace" jsonschema:"namespace to query; empty means all namespaces"`
}

type podRefArgs struct {
	Context   string `json:"context" jsonschema:"kubeconfig context; empty means current context"`
	Namespace string `json:"namespace" jsonschema:"pod namespace"`
	Pod       string `json:"pod" jsonschema:"pod name"`
}

type objectRefArgs struct {
	Context   string `json:"context" jsonschema:"kubeconfig context; empty means current context"`
	Namespace string `json:"namespace" jsonschema:"object namespace"`
	Name      string `json:"name" jsonschema:"object name"`
}

type deploymentRefArgs struct {
	Context   string `json:"context" jsonschema:"kubeconfig context; empty means current context"`
	Namespace string `json:"namespace" jsonschema:"deployment namespace"`
	Name      string `json:"name" jsonschema:"deployment name"`
}

type eventsArgs struct {
	Context   string `json:"context" jsonschema:"kubeconfig context; empty means current context"`
	Namespace string `json:"namespace" jsonschema:"object namespace"`
	Name      string `json:"name" jsonschema:"object name"`
	Kind      string `json:"kind" jsonschema:"object kind, such as Pod or Deployment"`
	UID       string `json:"uid" jsonschema:"object UID; preferred when known"`
}

type yamlArgs struct {
	Context   string `json:"context" jsonschema:"kubeconfig context; empty means current context"`
	Kind      string `json:"kind" jsonschema:"pod, deployment, statefulset, daemonset, configmap, service, node, secret, job, cronjob, ingress, pvc, or hpa"`
	Namespace string `json:"namespace" jsonschema:"object namespace; ignored for node"`
	Name      string `json:"name" jsonschema:"object name"`
}

type logOptionsArgs struct {
	Container      string `json:"container" jsonschema:"container name; empty lets Kubernetes choose"`
	Previous       bool   `json:"previous" jsonschema:"read previous terminated container logs"`
	TailLines      int64  `json:"tailLines" jsonschema:"tail lines to request; zero means all for read tools or default for stream tools"`
	SinceSeconds   int64  `json:"sinceSeconds" jsonschema:"only lines newer than this many seconds; zero means no time bound"`
	Timestamps     bool   `json:"timestamps" jsonschema:"prefix each line with its server-side RFC3339 timestamp"`
	MaxBytes       int64  `json:"maxBytes" jsonschema:"maximum bytes to return; zero uses default, capped at 16MiB"`
	TimeoutSeconds int    `json:"timeoutSeconds" jsonschema:"request timeout in seconds for slow clusters or large tails; zero uses the 15s default, capped at 600"`
}

type podLogArgs struct {
	Context   string `json:"context" jsonschema:"kubeconfig context; empty means current context"`
	Namespace string `json:"namespace" jsonschema:"pod namespace"`
	Pod       string `json:"pod" jsonschema:"pod name"`
	logOptionsArgs
}

type aggregatedLogArgs struct {
	Context       string `json:"context" jsonschema:"kubeconfig context; empty means current context"`
	Kind          string `json:"kind" jsonschema:"workload kind deployment, statefulset, daemonset, or job; optional if labelSelector is set"`
	Namespace     string `json:"namespace" jsonschema:"namespace"`
	Name          string `json:"name" jsonschema:"workload name; optional if labelSelector is set"`
	LabelSelector string `json:"labelSelector" jsonschema:"raw pod label selector; used directly when set"`
	logOptionsArgs
}

type selectorArgs struct {
	Context   string `json:"context" jsonschema:"kubeconfig context; empty means current context"`
	Kind      string `json:"kind" jsonschema:"workload kind deployment, statefulset, daemonset, or job"`
	Namespace string `json:"namespace" jsonschema:"workload namespace"`
	Name      string `json:"name" jsonschema:"workload name"`
}

type podLogStreamArgs struct {
	Context      string `json:"context" jsonschema:"kubeconfig context; empty means current context"`
	Namespace    string `json:"namespace" jsonschema:"pod namespace"`
	Pod          string `json:"pod" jsonschema:"pod name"`
	Container    string `json:"container" jsonschema:"container name; empty lets Kubernetes choose"`
	Previous     bool   `json:"previous" jsonschema:"stream previous terminated container logs"`
	TailLines    int64  `json:"tailLines" jsonschema:"initial tail lines; zero uses default"`
	SinceSeconds int64  `json:"sinceSeconds" jsonschema:"only lines newer than this many seconds; zero means no time bound"`
	Timestamps   bool   `json:"timestamps" jsonschema:"prefix each line with its server-side RFC3339 timestamp"`
	Follow       *bool  `json:"follow,omitempty" jsonschema:"follow new log lines; omitted defaults to true"`
}

type aggregatedLogStreamArgs struct {
	Context       string `json:"context" jsonschema:"kubeconfig context; empty means current context"`
	Kind          string `json:"kind" jsonschema:"workload kind deployment, statefulset, daemonset, or job; optional if labelSelector is set"`
	Namespace     string `json:"namespace" jsonschema:"namespace"`
	Name          string `json:"name" jsonschema:"workload name; optional if labelSelector is set"`
	LabelSelector string `json:"labelSelector" jsonschema:"raw pod label selector; used directly when set"`
	Previous      bool   `json:"previous" jsonschema:"stream previous terminated container logs"`
	TailLines     int64  `json:"tailLines" jsonschema:"initial tail lines; zero uses default"`
	SinceSeconds  int64  `json:"sinceSeconds" jsonschema:"only lines newer than this many seconds; zero means no time bound"`
	Timestamps    bool   `json:"timestamps" jsonschema:"prefix each line with its server-side RFC3339 timestamp"`
	Follow        *bool  `json:"follow,omitempty" jsonschema:"follow new log lines; omitted defaults to true"`
}

type readStreamArgs struct {
	ID            string `json:"id" jsonschema:"stream id"`
	MaxBytes      int64  `json:"maxBytes" jsonschema:"maximum bytes to return; zero uses default, capped at 16MiB"`
	TimeoutMillis int    `json:"timeoutMillis" jsonschema:"how long to wait for output; zero uses default"`
}

type streamIDArgs struct {
	ID string `json:"id" jsonschema:"stream id"`
}

type okOutput struct {
	OK bool `json:"ok"`
}

type contextsOutput struct {
	Items []core.ContextInfo `json:"items"`
}

type namespacesOutput struct {
	Items  []string            `json:"items"`
	Errors []core.ContextError `json:"errors"`
}

type stringsOutput struct {
	Items []string `json:"items"`
}

type stringOutput struct {
	Value string `json:"value"`
}

type textOutput struct {
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

type yamlOutput struct {
	YAML string `json:"yaml"`
}

type eventsOutput struct {
	Items []core.EventInfo `json:"items"`
}

type endpointsOutput struct {
	Items []core.EndpointInfo `json:"items"`
}

type podPortsOutput struct {
	Items []core.PodPortInfo `json:"items"`
}

type podResourcesOutput struct {
	Items []core.ContainerResources `json:"items"`
}

type revisionsOutput struct {
	Items []core.RevisionInfo `json:"items"`
}

type streamInfoOutput struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

type streamReadOutput struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Active bool   `json:"active"`
}

func (s *serverState) listContexts(ctx context.Context, _ emptyArgs) (contextsOutput, error) {
	contexts, err := core.KubeContexts()
	if err != nil {
		return contextsOutput{}, err
	}
	return contextsOutput{Items: contexts}, nil
}

func (s *serverState) getDefaultNamespace(ctx context.Context, args contextNameArgs) (stringOutput, error) {
	contexts, err := core.KubeContexts()
	if err != nil {
		return stringOutput{}, err
	}
	name := args.Context
	for _, c := range contexts {
		if (name == "" && c.Current) || c.Name == name {
			return stringOutput{Value: c.Namespace}, nil
		}
	}
	return stringOutput{}, nil
}

func (s *serverState) listNamespaces(ctx context.Context, args contextsOnlyArgs) (namespacesOutput, error) {
	c, cancel := requestContext(ctx, 0)
	defer cancel()
	items, errs := s.fleet.Namespaces(c, selectedContexts(args.Contexts))
	return namespacesOutput{Items: items, Errors: errs}, nil
}

func (s *serverState) getPodContainers(ctx context.Context, args podRefArgs) (stringsOutput, error) {
	svc, err := s.service(args.Context)
	if err != nil {
		return stringsOutput{}, err
	}
	c, cancel := requestContext(ctx, 0)
	defer cancel()
	items, err := svc.PodContainers(c, args.Namespace, args.Pod)
	return stringsOutput{Items: items}, err
}

func (s *serverState) getPodPorts(ctx context.Context, args podRefArgs) (podPortsOutput, error) {
	svc, err := s.service(args.Context)
	if err != nil {
		return podPortsOutput{}, err
	}
	c, cancel := requestContext(ctx, 0)
	defer cancel()
	items, err := svc.PodPorts(c, args.Namespace, args.Pod)
	return podPortsOutput{Items: items}, err
}

func (s *serverState) getPodResources(ctx context.Context, args podRefArgs) (podResourcesOutput, error) {
	svc, err := s.service(args.Context)
	if err != nil {
		return podResourcesOutput{}, err
	}
	c, cancel := requestContext(ctx, 0)
	defer cancel()
	items, err := svc.PodResources(c, args.Namespace, args.Pod)
	return podResourcesOutput{Items: items}, err
}

func (s *serverState) getDeploymentRevisions(ctx context.Context, args deploymentRefArgs) (revisionsOutput, error) {
	svc, err := s.service(args.Context)
	if err != nil {
		return revisionsOutput{}, err
	}
	c, cancel := requestContext(ctx, 0)
	defer cancel()
	items, err := svc.DeploymentRevisions(c, args.Namespace, args.Name)
	return revisionsOutput{Items: items}, err
}

func (s *serverState) getEvents(ctx context.Context, args eventsArgs) (eventsOutput, error) {
	svc, err := s.service(args.Context)
	if err != nil {
		return eventsOutput{}, err
	}
	c, cancel := requestContext(ctx, 0)
	defer cancel()
	items, err := svc.Events(c, args.Namespace, args.Name, args.Kind, args.UID)
	return eventsOutput{Items: items}, err
}

func (s *serverState) getServiceEndpoints(ctx context.Context, args objectRefArgs) (endpointsOutput, error) {
	svc, err := s.service(args.Context)
	if err != nil {
		return endpointsOutput{}, err
	}
	c, cancel := requestContext(ctx, 0)
	defer cancel()
	items, err := svc.ServiceEndpoints(c, args.Namespace, args.Name)
	return endpointsOutput{Items: items}, err
}

func (s *serverState) getYAML(ctx context.Context, args yamlArgs) (yamlOutput, error) {
	svc, err := s.service(args.Context)
	if err != nil {
		return yamlOutput{}, err
	}
	c, cancel := requestContext(ctx, 0)
	defer cancel()
	// core.ResourceYAML resolves the kind (canonical or alias) against the shared
	// kind registry and serves the manifest with Secret values redacted, so this
	// LLM-reachable tool never sees them in the clear.
	y, err := svc.ResourceYAML(c, args.Kind, args.Namespace, args.Name)
	if err != nil {
		return yamlOutput{}, err
	}
	return yamlOutput{YAML: stripLastApplied(y)}, nil
}

// lastAppliedAnnotation mirrors the entire manifest kubectl last applied.
const lastAppliedAnnotation = "kubectl.kubernetes.io/last-applied-configuration"

// stripLastApplied drops the kubectl last-applied annotation from a served
// manifest. Only the read-only tool surface strips it: the UI keeps the
// annotation because its edit flow round-trips served YAML through Update,
// where the missing annotation would be erased from the live object.
func stripLastApplied(manifest string) string {
	var m map[string]any
	if err := yaml.Unmarshal([]byte(manifest), &m); err != nil {
		return manifest
	}
	md, _ := m["metadata"].(map[string]any)
	ann, _ := md["annotations"].(map[string]any)
	if _, ok := ann[lastAppliedAnnotation]; !ok {
		return manifest
	}
	delete(ann, lastAppliedAnnotation)
	if len(ann) == 0 {
		delete(md, "annotations")
	}
	b, err := yaml.Marshal(m)
	if err != nil {
		return manifest
	}
	return string(b)
}

func (s *serverState) readPodLogs(ctx context.Context, args podLogArgs) (textOutput, error) {
	svc, err := s.service(args.Context)
	if err != nil {
		return textOutput{}, err
	}
	c, cancel := requestContext(ctx, args.TimeoutSeconds)
	defer cancel()
	rc, err := svc.PodLogs(c, args.Namespace, args.Pod, core.LogOptions{
		Container:    args.Container,
		Previous:     args.Previous,
		TailLines:    args.TailLines,
		SinceSeconds: args.SinceSeconds,
		Timestamps:   args.Timestamps,
	})
	if err != nil {
		return textOutput{}, err
	}
	defer func() { _ = rc.Close() }()
	text, truncated, err := readLimited(rc, maxBytes(args.MaxBytes))
	return textOutput{Text: text, Truncated: truncated}, err
}

func (s *serverState) readAggregatedLogs(ctx context.Context, args aggregatedLogArgs) (textOutput, error) {
	svc, err := s.service(args.Context)
	if err != nil {
		return textOutput{}, err
	}
	c, cancel := requestContext(ctx, args.TimeoutSeconds)
	defer cancel()
	selector, err := s.resolveSelector(c, svc, args.Kind, args.Namespace, args.Name, args.LabelSelector)
	if err != nil {
		return textOutput{}, err
	}
	rc, err := svc.AggregatedLogs(c, args.Namespace, selector, core.LogOptions{
		Previous:     args.Previous,
		TailLines:    args.TailLines,
		SinceSeconds: args.SinceSeconds,
		Timestamps:   args.Timestamps,
	})
	if err != nil {
		return textOutput{}, err
	}
	defer func() { _ = rc.Close() }()
	text, truncated, err := readLimited(rc, maxBytes(args.MaxBytes))
	return textOutput{Text: text, Truncated: truncated}, err
}

func (s *serverState) getWorkloadPodSelector(ctx context.Context, args selectorArgs) (stringOutput, error) {
	svc, err := s.service(args.Context)
	if err != nil {
		return stringOutput{}, err
	}
	c, cancel := requestContext(ctx, 0)
	defer cancel()
	selector, err := svc.WorkloadPodSelector(c, args.Kind, args.Namespace, args.Name)
	return stringOutput{Value: selector}, err
}

func (s *serverState) startPodLogStream(ctx context.Context, args podLogStreamArgs) (streamInfoOutput, error) {
	svc, err := s.service(args.Context)
	if err != nil {
		return streamInfoOutput{}, err
	}
	streamCtx, cancel := context.WithCancel(s.baseCtx)
	tail := args.TailLines
	if tail == 0 {
		tail = defaultLogTailLines
	}
	//nolint:contextcheck // stream outlives the MCP request; lifetime bound to baseCtx
	rc, err := svc.PodLogs(streamCtx, args.Namespace, args.Pod, core.LogOptions{
		Container:    args.Container,
		Follow:       boolDefault(args.Follow, true),
		Previous:     args.Previous,
		TailLines:    tail,
		SinceSeconds: args.SinceSeconds,
		Timestamps:   args.Timestamps,
	})
	if err != nil {
		cancel()
		return streamInfoOutput{}, err
	}
	session, err := s.addSession(cancel)
	if err != nil {
		cancel()
		_ = rc.Close()
		return streamInfoOutput{}, err
	}
	//nolint:contextcheck // stream outlives the MCP request; lifetime bound to baseCtx
	go s.pumpReader(streamCtx, session, rc)
	return streamInfoOutput{ID: session.id, Kind: session.kind}, nil
}

func (s *serverState) startAggregatedLogStream(ctx context.Context, args aggregatedLogStreamArgs) (streamInfoOutput, error) {
	svc, err := s.service(args.Context)
	if err != nil {
		return streamInfoOutput{}, err
	}
	c, cancel := requestContext(ctx, 0)
	selector, err := s.resolveSelector(c, svc, args.Kind, args.Namespace, args.Name, args.LabelSelector)
	cancel()
	if err != nil {
		return streamInfoOutput{}, err
	}
	streamCtx, stop := context.WithCancel(s.baseCtx)
	tail := args.TailLines
	if tail == 0 {
		tail = defaultLogTailLines
	}
	//nolint:contextcheck // stream outlives the MCP request; lifetime bound to baseCtx
	rc, err := svc.AggregatedLogs(streamCtx, args.Namespace, selector, core.LogOptions{
		Follow:       boolDefault(args.Follow, true),
		Previous:     args.Previous,
		TailLines:    tail,
		SinceSeconds: args.SinceSeconds,
		Timestamps:   args.Timestamps,
	})
	if err != nil {
		stop()
		return streamInfoOutput{}, err
	}
	session, err := s.addSession(stop)
	if err != nil {
		stop()
		_ = rc.Close()
		return streamInfoOutput{}, err
	}
	//nolint:contextcheck // stream outlives the MCP request; lifetime bound to baseCtx
	go s.pumpReader(streamCtx, session, rc)
	return streamInfoOutput{ID: session.id, Kind: session.kind}, nil
}

func (s *serverState) readStream(ctx context.Context, args readStreamArgs) (streamReadOutput, error) {
	session, err := s.getSession(args.ID)
	if err != nil {
		return streamReadOutput{}, err
	}
	// Serialize reads to preserve output order.
	session.readMu.Lock()
	defer session.readMu.Unlock()

	session.mu.Lock()
	session.lastActivity = time.Now()
	session.mu.Unlock()

	limit := maxBytes(args.MaxBytes)
	wait := time.Duration(args.TimeoutMillis) * time.Millisecond
	if wait <= 0 {
		wait = defaultStreamTimeout
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()

	var b strings.Builder

	// Drain any tail left over from a previous read.
	session.mu.Lock()
	if session.pending != "" {
		if int64(len(session.pending)) > limit {
			head, tail := core.SplitUTF8(session.pending, int(limit))
			b.WriteString(head)
			session.pending = tail
			session.mu.Unlock()
			return streamReadOutput{ID: session.id, Kind: session.kind, Text: b.String(), Active: true}, nil
		}
		b.WriteString(session.pending)
		session.pending = ""
	}
	session.mu.Unlock()

	for int64(b.Len()) < limit {
		select {
		case chunk, ok := <-session.out:
			if !ok {
				// The producer finished and the buffer is drained.
				s.teardownSession(session)
				return streamReadOutput{ID: session.id, Kind: session.kind, Text: b.String(), Active: false}, nil
			}
			if int64(b.Len()+len(chunk)) > limit {
				take := limit - int64(b.Len())
				head, tail := core.SplitUTF8(chunk, int(take))
				b.WriteString(head)
				session.mu.Lock()
				session.pending = tail
				session.mu.Unlock()
				return streamReadOutput{ID: session.id, Kind: session.kind, Text: b.String(), Active: true}, nil
			}
			b.WriteString(chunk)
		case <-timer.C:
			return streamReadOutput{ID: session.id, Kind: session.kind, Text: b.String(), Active: true}, nil
		case <-ctx.Done():
			return streamReadOutput{}, ctx.Err()
		}
	}
	return streamReadOutput{ID: session.id, Kind: session.kind, Text: b.String(), Active: true}, nil
}

func (s *serverState) stopStream(ctx context.Context, args streamIDArgs) (okOutput, error) {
	session, err := s.getSession(args.ID)
	if err != nil {
		// A stream that already ended on its own is retired by read_stream.
		return okOutput{OK: true}, nil //nolint:nilerr // missing session means already stopped; report success
	}
	s.teardownSession(session)
	return okOutput{OK: true}, nil
}

func (s *serverState) teardownSession(session *streamSession) {
	session.cancel()
	s.removeSession(session.id)
}

func (s *serverState) service(contextName string) (*core.Service, error) {
	return s.fleet.Service(contextName)
}

func (s *serverState) addSession(cancel context.CancelFunc) (*streamSession, error) {
	s.mu.Lock()
	if len(s.sessions) >= maxSessions {
		s.mu.Unlock()
		return nil, fmt.Errorf("too many active stream sessions (limit %d); stop some with stop_stream", maxSessions)
	}
	id := fmt.Sprintf("s%d", s.seq.Add(1))
	session := &streamSession{
		id:           id,
		kind:         "logs",
		cancel:       cancel,
		out:          make(chan string, 128),
		lastActivity: time.Now(),
	}
	s.sessions[id] = session
	s.mu.Unlock()
	return session, nil
}

func (s *serverState) getSession(id string) (*streamSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session := s.sessions[id]
	if session == nil {
		return nil, fmt.Errorf("unknown stream id %q", id)
	}
	return session, nil
}

func (s *serverState) removeSession(id string) {
	s.mu.Lock()
	delete(s.sessions, id)
	s.mu.Unlock()
}

func (s *serverState) closeSessionOutput(session *streamSession) {
	session.mu.Lock()
	if !session.outputClosed {
		close(session.out)
		session.outputClosed = true
	}
	session.mu.Unlock()
}

func (s *serverState) pumpReader(ctx context.Context, session *streamSession, rc io.ReadCloser) {
	defer func() { _ = rc.Close() }()
	defer s.closeSessionOutput(session)
	buf := make([]byte, 8192)
	// carry holds the trailing bytes of a multi-byte rune split across two reads.
	var carry []byte
	for {
		n, err := rc.Read(buf)
		if n > 0 {
			chunk := make([]byte, 0, len(carry)+n)
			chunk = append(chunk, carry...)
			chunk = append(chunk, buf[:n]...)
			keep := core.CompleteRuneLen(chunk)
			carry = append([]byte(nil), chunk[keep:]...)
			if keep > 0 {
				if writeStreamMessage(ctx, session.out, string(chunk[:keep])) != nil {
					return
				}
			}
		}
		if err != nil {
			if len(carry) > 0 {
				_ = writeStreamMessage(ctx, session.out, string(carry))
			}
			if !errors.Is(err, io.EOF) {
				_ = writeStreamMessage(ctx, session.out, "\n[stream ended] "+err.Error())
			}
			return
		}
	}
}

func (s *serverState) resolveSelector(ctx context.Context, svc *core.Service, kind, namespace, name, raw string) (string, error) {
	if raw != "" {
		// A raw selector with no namespace would aggregate logs across every namespace in the cluster.
		if namespace == "" {
			return "", errors.New("a namespace is required when aggregating by raw labelSelector")
		}
		return raw, nil
	}
	if kind == "" || name == "" {
		return "", errors.New("labelSelector or both kind and name are required")
	}
	return svc.WorkloadPodSelector(ctx, kind, namespace, name)
}

func writeStreamMessage(ctx context.Context, ch chan<- string, text string) error {
	select {
	case ch <- text:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func selectedContexts(contexts []string) []string {
	if len(contexts) > 0 {
		return contexts
	}
	if infos, err := core.KubeContexts(); err == nil {
		for _, info := range infos {
			if info.Current {
				return []string{info.Name}
			}
		}
	}
	return []string{""}
}

func requestContext(parent context.Context, timeoutSeconds int) (context.Context, context.CancelFunc) {
	timeout := defaultRequestTimeout
	if timeoutSeconds > 0 {
		// Clamp to a documented maximum: a caller can't keep a Kubernetes connection open arbitrarily long.
		if timeoutSeconds > maxRequestTimeoutSeconds {
			timeoutSeconds = maxRequestTimeoutSeconds
		}
		timeout = time.Duration(timeoutSeconds) * time.Second
	}
	return context.WithTimeout(parent, timeout)
}

func maxBytes(n int64) int64 {
	if n <= 0 {
		return defaultMaxBytes
	}
	if n > maxAllowedBytes {
		return maxAllowedBytes
	}
	return n
}

func boolDefault(v *bool, fallback bool) bool {
	if v == nil {
		return fallback
	}
	return *v
}

func readLimited(r io.Reader, limit int64) (string, bool, error) {
	var b bytes.Buffer
	n, err := io.CopyN(&b, r, limit+1)
	if err != nil && !errors.Is(err, io.EOF) {
		return b.String(), n > limit, err
	}
	text := b.String()
	if n > limit {
		head, _ := core.SplitUTF8(text, int(limit))
		return head, true, nil
	}
	return text, false, nil
}
