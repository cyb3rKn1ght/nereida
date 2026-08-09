package core

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"sync"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// maxAggregatedLogSources caps how many pod/container log streams a single AggregatedLogs call opens.
const maxAggregatedLogSources = 60

// LogOptions controls a pod log request.
type LogOptions struct {
	Container    string // which container; "" lets Kubernetes pick the default
	Follow       bool   // stream new lines as they arrive (like `logs -f`)
	Previous     bool   // logs from the previously terminated container (crash debugging)
	TailLines    int64  // initial number of lines to show; 0 means "all"
	Timestamps   bool   // prefix each line with the server-side RFC3339 timestamp
	SinceSeconds int64  // only lines newer than this many seconds; 0 means no time bound
}

func (s *Service) PodLogs(ctx context.Context, namespace, pod string, opts LogOptions) (io.ReadCloser, error) {
	return s.clientset.CoreV1().Pods(namespace).
		GetLogs(pod, buildPodLogOptions(opts)).
		Stream(ctx)
}

func buildPodLogOptions(opts LogOptions) *corev1.PodLogOptions {
	logOpts := &corev1.PodLogOptions{
		Container:  opts.Container,
		Follow:     opts.Follow,
		Previous:   opts.Previous,
		Timestamps: opts.Timestamps,
	}
	if opts.TailLines > 0 {
		logOpts.TailLines = &opts.TailLines
	}
	if opts.SinceSeconds > 0 {
		logOpts.SinceSeconds = &opts.SinceSeconds
	}
	return logOpts
}

func (s *Service) WorkloadPodSelector(ctx context.Context, kind, namespace, name string) (string, error) {
	var selector *metav1.LabelSelector
	switch parseResourceKind(kind) {
	case KindDeployment:
		d, err := s.clientset.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return "", err
		}
		selector = d.Spec.Selector
	case KindStatefulSet:
		st, err := s.clientset.AppsV1().StatefulSets(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return "", err
		}
		selector = st.Spec.Selector
	case KindDaemonSet:
		ds, err := s.clientset.AppsV1().DaemonSets(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return "", err
		}
		selector = ds.Spec.Selector
	case KindJob:
		j, err := s.clientset.BatchV1().Jobs(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return "", err
		}
		selector = j.Spec.Selector
	default:
		return "", fmt.Errorf("unsupported workload kind %q", kind)
	}
	sel, err := metav1.LabelSelectorAsSelector(selector)
	if err != nil {
		return "", err
	}
	return sel.String(), nil
}

// AggregatedLogs merges logs from pods matching labelSelector.
// It snapshots matching pods when called and caps the number of source streams.
func (s *Service) AggregatedLogs(ctx context.Context, namespace, labelSelector string, opts LogOptions) (io.ReadCloser, error) {
	// Sources are capped at maxAggregatedLogSources below, so a single page is
	// always enough to fill that cap; bounding the List keeps a broad selector
	// in a large namespace from materializing every matching pod just to drop
	// all but a handful.
	pods, err := s.clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{
		LabelSelector: labelSelector,
		Limit:         listPageSize,
	})
	if err != nil {
		return nil, err
	}

	// Expand pods into regular, init, and ephemeral container sources.
	type source struct{ pod, container, prefix string }
	var sources []source
	for _, p := range pods.Items {
		containerNames := make([]string, 0, len(p.Spec.Containers)+len(p.Spec.InitContainers)+len(p.Spec.EphemeralContainers))
		for _, c := range p.Spec.Containers {
			containerNames = append(containerNames, c.Name)
		}
		for _, c := range p.Spec.InitContainers {
			containerNames = append(containerNames, c.Name)
		}
		for _, c := range p.Spec.EphemeralContainers {
			containerNames = append(containerNames, c.Name)
		}
		multi := len(containerNames) > 1
		for _, container := range containerNames {
			prefix := p.Name
			if multi {
				prefix = p.Name + "/" + container
			}
			sources = append(sources, source{pod: p.Name, container: container, prefix: prefix})
		}
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf("no pods match selector %q in namespace %q", labelSelector, namespace)
	}

	omitted := 0
	if len(sources) > maxAggregatedLogSources {
		omitted = len(sources) - maxAggregatedLogSources
		sources = sources[:maxAggregatedLogSources]
	}

	// streamCtx lets Close() (or a cancelled parent ctx) stop every sub-stream.
	streamCtx, cancel := context.WithCancel(ctx) //nolint:gosec // cancel is stored in aggregatedLogStream and invoked by Close
	pr, pw := io.Pipe()
	var mu sync.Mutex // serializes line writes so sources never interleave mid-line
	var wg sync.WaitGroup

	if omitted > 0 {
		wg.Go(func() {
			mu.Lock()
			_, _ = fmt.Fprintf(pw, "[aggregated logs limited to %d of %d sources; %d omitted — narrow the selector or namespace]\n",
				maxAggregatedLogSources, maxAggregatedLogSources+omitted, omitted)
			mu.Unlock()
		})
	}

	for _, src := range sources {
		wg.Go(func() {
			rc, err := s.PodLogs(streamCtx, namespace, src.pod, LogOptions{
				Container:    src.container,
				Follow:       opts.Follow,
				Previous:     opts.Previous,
				TailLines:    opts.TailLines,
				Timestamps:   opts.Timestamps,
				SinceSeconds: opts.SinceSeconds,
			})
			if err != nil {
				mu.Lock()
				_, _ = fmt.Fprintf(pw, "%s | [log stream error] %v\n", src.prefix, err)
				mu.Unlock()
				return
			}
			defer func() { _ = rc.Close() }()
			scanner := bufio.NewScanner(rc)
			scanner.Buffer(make([]byte, 64*1024), 1024*1024)
			for scanner.Scan() {
				mu.Lock()
				_, werr := fmt.Fprintf(pw, "%s | %s\n", src.prefix, scanner.Text())
				mu.Unlock()
				if werr != nil {
					return // reader closed the pipe; stop pumping this source
				}
			}
			// A line longer than the 1 MiB buffer or a read error otherwise ends this source silently.
			if serr := scanner.Err(); serr != nil {
				mu.Lock()
				_, _ = fmt.Fprintf(pw, "%s | [log stream error] %v\n", src.prefix, serr)
				mu.Unlock()
			}
		})
	}

	// Close the pipe once every source has finished, signalling EOF downstream.
	go func() {
		wg.Wait()
		_ = pw.Close()
	}()

	return &aggregatedLogStream{pr: pr, cancel: cancel}, nil
}

// aggregatedLogStream is the merged reader handed back by AggregatedLogs.
type aggregatedLogStream struct {
	pr     *io.PipeReader
	cancel context.CancelFunc
	once   sync.Once
}

func (a *aggregatedLogStream) Read(p []byte) (int, error) { return a.pr.Read(p) }

func (a *aggregatedLogStream) Close() error {
	a.once.Do(a.cancel)
	return a.pr.Close()
}
