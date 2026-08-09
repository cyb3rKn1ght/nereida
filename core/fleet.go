package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net"
	"sort"
	"strings"
	"sync"
	"syscall"
)

// maxFleetConcurrency bounds how many per-context goroutines a single fan-out runs at once.
const maxFleetConcurrency = 8

// Fleet manages lazily connected Services across kubeconfig contexts.
// It is safe for concurrent use.
type Fleet struct {
	mu       sync.RWMutex
	services map[string]*cachedService // context name -> connected client
	clusters map[string]string         // context name -> cluster name, for row tagging
	// inflight deduplicates concurrent cold connects for the same context.
	inflight map[string]*connectResult
}

// cachedService is a connected client plus a fingerprint of the kubeconfig connection/auth settings it was built from.
type cachedService struct {
	svc         *Service
	fingerprint string
	// synthetic marks a context registered via RegisterService (e.g. an
	// AWS-discovered EKS cluster) rather than read from kubeconfig, so
	// RegisteredContexts can list it without double-counting kubeconfig contexts.
	synthetic bool
}

// connectResult is the shared outcome of one in-progress connect.
type connectResult struct {
	done chan struct{}
	svc  *Service
	err  error
}

// ContextError reports that one context in a fan-out failed.
type ContextError struct {
	Context string `json:"context"`
	Error   string `json:"error"`
}

// NewFleet returns an empty Fleet; clients are connected on first use.
func NewFleet() *Fleet {
	return &Fleet{
		services: make(map[string]*cachedService),
		clusters: make(map[string]string),
		inflight: make(map[string]*connectResult),
	}
}

func newFleetWithServices(services map[string]*Service, clusters map[string]string) *Fleet {
	f := NewFleet()
	for name, svc := range services {
		// Seed with an empty fingerprint.
		f.services[name] = &cachedService{svc: svc}
	}
	maps.Copy(f.clusters, clusters)
	return f
}

func (f *Fleet) Service(name string) (*Service, error) {
	fp := contextFingerprint(name)

	f.mu.RLock()
	cached := f.services[name]
	f.mu.RUnlock()
	if cached != nil && (fp == "" || cached.fingerprint == fp) {
		return cached.svc, nil
	}
	// Either no client yet, or its fingerprint no longer matches kubeconfig.
	return f.connect(name, fp)
}

// connect builds (or returns an in-progress build of) the client for a context.
func (f *Fleet) connect(name, fp string) (*Service, error) {
	f.mu.Lock()
	// Re-check under the write lock: another goroutine may have just connected with a current fingerprint.
	if cached := f.services[name]; cached != nil && (fp == "" || cached.fingerprint == fp) {
		f.mu.Unlock()
		return cached.svc, nil
	}
	if inflight := f.inflight[name]; inflight != nil {
		f.mu.Unlock()
		<-inflight.done
		return inflight.svc, inflight.err
	}
	result := &connectResult{done: make(chan struct{})}
	f.inflight[name] = result
	f.mu.Unlock()

	svc, err := NewServiceForContext(name)

	f.mu.Lock()
	delete(f.inflight, name)
	var replaced *cachedService
	if err == nil {
		stored := fp
		if stored == "" {
			// We connected without a fingerprint; capture one now so later edits evict.
			stored = contextFingerprint(name)
		}
		replaced = f.services[name]
		f.services[name] = &cachedService{svc: svc, fingerprint: stored}
	}
	result.svc, result.err = svc, err
	close(result.done)
	f.mu.Unlock()
	if replaced != nil && replaced.svc != nil {
		replaced.svc.CloseIdleConnections()
	}
	return svc, err
}

// Disconnect drops a context's cached client and closes the dropped client's
// idle connections. Synthetic contexts (see RegisterService) are exempt:
// unlike a kubeconfig context, there's nothing to reconnect from — evicting
// one here would strand it with no way back short of a fresh AWS sign-in —
// so it's left in place. Its credentials/token source keep refreshing
// themselves regardless of whether it's currently selected, so leaving the
// client cached costs nothing and callers (deselecting it in the context
// picker, or fleetList dropping it after a transient network error) don't
// need to know the difference.
func (f *Fleet) Disconnect(name string) {
	f.mu.Lock()
	cached := f.services[name]
	if cached != nil && cached.synthetic {
		f.mu.Unlock()
		return
	}
	delete(f.services, name)
	f.mu.Unlock()
	if cached != nil && cached.svc != nil {
		cached.svc.CloseIdleConnections()
	}
}

// RegisterService seeds the fleet with a pre-built Service under a synthetic
// context name outside kubeconfig — e.g. an AWS EKS cluster found via SSO
// (see internal/awslogin). contextFingerprint finds no kubeconfig entry for
// that name, so Fleet.Service returns it unchanged rather than reconnecting
// it. Calling this again for the same name replaces the previous client.
func (f *Fleet) RegisterService(name string, svc *Service, cluster string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if old := f.services[name]; old != nil && old.svc != nil {
		old.svc.CloseIdleConnections()
	}
	f.services[name] = &cachedService{svc: svc, synthetic: true}
	f.clusters[name] = cluster
}

// RegisteredContexts lists the synthetic contexts seeded via RegisterService,
// sorted by name, so the UI's context picker can offer them alongside
// kubeconfig contexts.
func (f *Fleet) RegisteredContexts() []ContextInfo {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]ContextInfo, 0, len(f.services))
	for name, cached := range f.services {
		if !cached.synthetic {
			continue
		}
		out = append(out, ContextInfo{Name: name, Cluster: f.clusters[name]})
	}
	SortContexts(out)
	return out
}

// contextFingerprint hashes the kubeconfig connection/auth settings.
func contextFingerprint(name string) string {
	// The cached load matters here: this runs on every Fleet.Service call.
	cfg, err := loadKubeconfigCached()
	if err != nil {
		return ""
	}
	ctxName := name
	if ctxName == "" {
		ctxName = cfg.CurrentContext
	}
	kctx := cfg.Contexts[ctxName]
	if kctx == nil {
		return ""
	}
	// Writes to a hash never error, so the Fprintf results are intentionally discarded.
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "context=%s\x00cluster=%s\x00user=%s\x00", ctxName, kctx.Cluster, kctx.AuthInfo)
	if cl := cfg.Clusters[kctx.Cluster]; cl != nil {
		_, _ = fmt.Fprintf(h, "server=%s\x00ca=%s\x00cadata=%x\x00insecure=%t\x00proxy=%s\x00tlsname=%s\x00",
			cl.Server, cl.CertificateAuthority, sha256.Sum256(cl.CertificateAuthorityData),
			cl.InsecureSkipTLSVerify, cl.ProxyURL, cl.TLSServerName)
	}
	if au := cfg.AuthInfos[kctx.AuthInfo]; au != nil {
		_, _ = fmt.Fprintf(h, "token=%s\x00tokenfile=%s\x00cert=%s\x00certdata=%x\x00key=%s\x00keydata=%x\x00username=%s\x00password=%s\x00impersonate=%s\x00",
			au.Token, au.TokenFile, au.ClientCertificate, sha256.Sum256(au.ClientCertificateData),
			au.ClientKey, sha256.Sum256(au.ClientKeyData), au.Username, au.Password, au.Impersonate)
		if ex := au.Exec; ex != nil {
			_, _ = fmt.Fprintf(h, "execcmd=%s\x00execapi=%s\x00execargs=%q\x00", ex.Command, ex.APIVersion, ex.Args)
			for _, e := range ex.Env {
				_, _ = fmt.Fprintf(h, "execenv=%s=%s\x00", e.Name, e.Value)
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// clusterFor returns the cluster a context points at, for tagging rows.
func (f *Fleet) clusterFor(name string) string {
	f.mu.RLock()
	cluster, ok := f.clusters[name]
	f.mu.RUnlock()
	if ok {
		return cluster
	}
	if ctxs, err := KubeContexts(); err == nil {
		f.mu.Lock()
		for _, c := range ctxs {
			f.clusters[c.Name] = c.Cluster
		}
		cluster = f.clusters[name]
		f.mu.Unlock()
	}
	if cluster == "" {
		return name
	}
	return cluster
}

// isUnreachable reports whether err is a network-level failure to reach the API server.
func isUnreachable(err error) bool {
	if err == nil {
		return false
	}
	// Our own cancellation/timeout isn't the cluster moving.
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.EHOSTUNREACH) ||
		errors.Is(err, syscall.ENETUNREACH) {
		return true
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	// A net.OpError specifically from the *dial* phase is connection establishment failing.
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return true
	}
	// client-go sometimes flattens the dial failure into a plain error string.
	msg := err.Error()
	for _, s := range []string{
		"connection refused",
		"no such host",
		"network is unreachable",
		"no route to host",
		"TLS handshake timeout",
		"dial tcp",
	} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// fleetList is the shared fan-out engine.
func fleetList[T any](
	f *Fleet,
	ctx context.Context,
	contexts []string,
	call func(svc *Service, ctx context.Context) ([]T, error),
	tag func(item *T, ctxName, cluster string),
) ([]T, []ContextError) {
	type slot struct {
		items []T
		err   *ContextError
	}
	contexts = dedupeContexts(contexts)
	slots := make([]slot, len(contexts))
	// sem caps how many contexts we hit concurrently.
	sem := make(chan struct{}, maxFleetConcurrency)
	var wg sync.WaitGroup
	for i, name := range contexts {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, name string) {
			defer wg.Done()
			defer func() { <-sem }()
			svc, err := f.Service(name)
			if err != nil {
				slots[i].err = &ContextError{Context: name, Error: err.Error()}
				return
			}
			items, err := call(svc, ctx)
			if err != nil && !errors.Is(err, ErrListTruncated) {
				if isUnreachable(err) {
					// The endpoint may have moved; drop the cached client.
					f.Disconnect(name)
				}
				slots[i].err = &ContextError{Context: name, Error: err.Error()}
				return
			}
			if err != nil {
				// ErrListTruncated arrives alongside valid rows.
				slots[i].err = &ContextError{Context: name, Error: err.Error()}
			}
			cluster := f.clusterFor(name)
			for j := range items {
				tag(&items[j], name, cluster)
			}
			slots[i].items = items
		}(i, name)
	}
	wg.Wait()

	var out []T
	var errs []ContextError
	for _, s := range slots {
		out = append(out, s.items...)
		if s.err != nil {
			errs = append(errs, *s.err)
		}
	}
	return out, errs
}

func dedupeContexts(contexts []string) []string {
	seen := make(map[string]bool, len(contexts))
	out := make([]string, 0, len(contexts))
	for _, c := range contexts {
		if seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out
}

type PodsResult struct {
	Items  []PodInfo      `json:"items"`
	Errors []ContextError `json:"errors"`
}

type DeploymentsResult struct {
	Items  []DeploymentInfo `json:"items"`
	Errors []ContextError   `json:"errors"`
}

type StatefulSetsResult struct {
	Items  []StatefulSetInfo `json:"items"`
	Errors []ContextError    `json:"errors"`
}

type DaemonSetsResult struct {
	Items  []DaemonSetInfo `json:"items"`
	Errors []ContextError  `json:"errors"`
}

type SecretsResult struct {
	Items  []SecretInfo   `json:"items"`
	Errors []ContextError `json:"errors"`
}

type ServicesResult struct {
	Items  []ServiceInfo  `json:"items"`
	Errors []ContextError `json:"errors"`
}

type ConfigMapsResult struct {
	Items  []ConfigMapInfo `json:"items"`
	Errors []ContextError  `json:"errors"`
}

type EventsResult struct {
	Items  []EventListInfo `json:"items"`
	Errors []ContextError  `json:"errors"`
}

type NodesResult struct {
	Items  []NodeInfo     `json:"items"`
	Errors []ContextError `json:"errors"`
}

type PodMetricsResult struct {
	Items  []PodMetric    `json:"items"`
	Errors []ContextError `json:"errors"`
}

type NodeMetricsResult struct {
	Items  []NodeMetric   `json:"items"`
	Errors []ContextError `json:"errors"`
}

type NamespacesResult struct {
	Items  []string       `json:"items"`
	Errors []ContextError `json:"errors"`
}

type JobsResult struct {
	Items  []JobInfo      `json:"items"`
	Errors []ContextError `json:"errors"`
}

type CronJobsResult struct {
	Items  []CronJobInfo  `json:"items"`
	Errors []ContextError `json:"errors"`
}

type PVCsResult struct {
	Items  []PVCInfo      `json:"items"`
	Errors []ContextError `json:"errors"`
}

type IngressesResult struct {
	Items  []IngressInfo  `json:"items"`
	Errors []ContextError `json:"errors"`
}

type HPAsResult struct {
	Items  []HPAInfo      `json:"items"`
	Errors []ContextError `json:"errors"`
}

func (f *Fleet) Pods(ctx context.Context, contexts []string, namespace string) PodsResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]PodInfo, error) { return s.Pods(c, namespace) },
		func(p *PodInfo, cn, cl string) { p.Context, p.Cluster = cn, cl })
	return PodsResult{Items: items, Errors: errs}
}

func (f *Fleet) Deployments(ctx context.Context, contexts []string, namespace string) DeploymentsResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]DeploymentInfo, error) { return s.Deployments(c, namespace) },
		func(d *DeploymentInfo, cn, cl string) { d.Context, d.Cluster = cn, cl })
	return DeploymentsResult{Items: items, Errors: errs}
}

func (f *Fleet) StatefulSets(ctx context.Context, contexts []string, namespace string) StatefulSetsResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]StatefulSetInfo, error) { return s.StatefulSets(c, namespace) },
		func(st *StatefulSetInfo, cn, cl string) { st.Context, st.Cluster = cn, cl })
	return StatefulSetsResult{Items: items, Errors: errs}
}

func (f *Fleet) DaemonSets(ctx context.Context, contexts []string, namespace string) DaemonSetsResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]DaemonSetInfo, error) { return s.DaemonSets(c, namespace) },
		func(ds *DaemonSetInfo, cn, cl string) { ds.Context, ds.Cluster = cn, cl })
	return DaemonSetsResult{Items: items, Errors: errs}
}

func (f *Fleet) Secrets(ctx context.Context, contexts []string, namespace string) SecretsResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]SecretInfo, error) { return s.Secrets(c, namespace) },
		func(sec *SecretInfo, cn, cl string) { sec.Context, sec.Cluster = cn, cl })
	return SecretsResult{Items: items, Errors: errs}
}

func (f *Fleet) Services(ctx context.Context, contexts []string, namespace string) ServicesResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]ServiceInfo, error) { return s.Services(c, namespace) },
		func(sv *ServiceInfo, cn, cl string) { sv.Context, sv.Cluster = cn, cl })
	return ServicesResult{Items: items, Errors: errs}
}

func (f *Fleet) ConfigMaps(ctx context.Context, contexts []string, namespace string) ConfigMapsResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]ConfigMapInfo, error) { return s.ConfigMaps(c, namespace) },
		func(cm *ConfigMapInfo, cn, cl string) { cm.Context, cm.Cluster = cn, cl })
	return ConfigMapsResult{Items: items, Errors: errs}
}

func (f *Fleet) Jobs(ctx context.Context, contexts []string, namespace string) JobsResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]JobInfo, error) { return s.Jobs(c, namespace) },
		func(j *JobInfo, cn, cl string) { j.Context, j.Cluster = cn, cl })
	return JobsResult{Items: items, Errors: errs}
}

func (f *Fleet) CronJobs(ctx context.Context, contexts []string, namespace string) CronJobsResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]CronJobInfo, error) { return s.CronJobs(c, namespace) },
		func(cj *CronJobInfo, cn, cl string) { cj.Context, cj.Cluster = cn, cl })
	return CronJobsResult{Items: items, Errors: errs}
}

func (f *Fleet) PersistentVolumeClaims(ctx context.Context, contexts []string, namespace string) PVCsResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]PVCInfo, error) { return s.PersistentVolumeClaims(c, namespace) },
		func(p *PVCInfo, cn, cl string) { p.Context, p.Cluster = cn, cl })
	return PVCsResult{Items: items, Errors: errs}
}

func (f *Fleet) Ingresses(ctx context.Context, contexts []string, namespace string) IngressesResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]IngressInfo, error) { return s.Ingresses(c, namespace) },
		func(i *IngressInfo, cn, cl string) { i.Context, i.Cluster = cn, cl })
	return IngressesResult{Items: items, Errors: errs}
}

func (f *Fleet) HorizontalPodAutoscalers(ctx context.Context, contexts []string, namespace string) HPAsResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]HPAInfo, error) {
			return s.HorizontalPodAutoscalers(c, namespace)
		},
		func(h *HPAInfo, cn, cl string) { h.Context, h.Cluster = cn, cl })
	return HPAsResult{Items: items, Errors: errs}
}

func (f *Fleet) EventFeed(ctx context.Context, contexts []string, namespace string) EventsResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]EventListInfo, error) { return s.EventFeed(c, namespace) },
		func(e *EventListInfo, cn, cl string) { e.Context, e.Cluster = cn, cl })
	return EventsResult{Items: items, Errors: errs}
}

func (f *Fleet) Nodes(ctx context.Context, contexts []string) NodesResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]NodeInfo, error) { return s.Nodes(c) },
		func(n *NodeInfo, cn, cl string) { n.Context, n.Cluster = cn, cl })
	return NodesResult{Items: items, Errors: errs}
}

func (f *Fleet) PodMetrics(ctx context.Context, contexts []string, namespace string) PodMetricsResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]PodMetric, error) { return s.PodMetrics(c, namespace) },
		func(m *PodMetric, cn, cl string) { m.Context, m.Cluster = cn, cl })
	return PodMetricsResult{Items: items, Errors: errs}
}

func (f *Fleet) NodeMetrics(ctx context.Context, contexts []string) NodeMetricsResult {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]NodeMetric, error) { return s.NodeMetrics(c) },
		func(m *NodeMetric, cn, cl string) { m.Context, m.Cluster = cn, cl })
	return NodeMetricsResult{Items: items, Errors: errs}
}

func (f *Fleet) Namespaces(ctx context.Context, contexts []string) ([]string, []ContextError) {
	items, errs := fleetList(f, ctx, contexts,
		func(s *Service, c context.Context) ([]string, error) { return s.Namespaces(c) },
		func(*string, string, string) {})
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, n := range items {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out, errs
}
