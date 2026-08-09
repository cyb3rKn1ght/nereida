package core

import (
	"context"
	"io"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

// WorkloadPodSelector covers all aggregated-log workloads.
func TestWorkloadPodSelectorByKind(t *testing.T) {
	svc := testService(
		&batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{Name: "backup", Namespace: "prod"},
			Spec: batchv1.JobSpec{
				Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"job-name": "backup"}},
			},
		},
		&appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"},
			Spec: appsv1.DeploymentSpec{
				Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "web"}},
			},
		},
		&appsv1.StatefulSet{
			ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "prod"},
			Spec: appsv1.StatefulSetSpec{
				Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "db"}},
			},
		},
		&appsv1.DaemonSet{
			ObjectMeta: metav1.ObjectMeta{Name: "agent", Namespace: "prod"},
			Spec: appsv1.DaemonSetSpec{
				Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "agent"}},
			},
		},
	)

	cases := map[string]string{
		"deployment":  "app=web",
		"statefulset": "app=db",
		"daemonset":   "app=agent",
		"job":         "job-name=backup",
	}
	for kind, want := range cases {
		got, err := svc.WorkloadPodSelector(context.Background(), kind, "prod", strings.Split(want, "=")[1])
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", kind, err)
		}
		if got != want {
			t.Errorf("%s: got selector %q, want %q", kind, got, want)
		}
	}

	// Casing is normalised, so "Deployment" resolves the same as "deployment".
	if _, err := svc.WorkloadPodSelector(context.Background(), "Deployment", "prod", "web"); err != nil {
		t.Errorf("mixed-case kind should resolve: %v", err)
	}
}

func TestWorkloadPodSelectorUnsupportedKind(t *testing.T) {
	svc := testService()
	if _, err := svc.WorkloadPodSelector(context.Background(), "cronjob", "prod", "x"); err == nil {
		t.Fatal("expected an error for an unsupported workload kind")
	}
}

// AggregatedLogs should fan out across every pod matching the selector and merge their output.
func TestAggregatedLogsMergesAndPrefixesPods(t *testing.T) {
	svc := testService(
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "web-1", Namespace: "prod", Labels: map[string]string{"app": "web"}},
			Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app"}}},
		},
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "web-2", Namespace: "prod", Labels: map[string]string{"app": "web"}},
			Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app"}}},
		},
		// A pod that does NOT match the selector — its logs must be excluded.
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "other", Namespace: "prod", Labels: map[string]string{"app": "other"}},
			Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app"}}},
		},
	)

	rc, err := svc.AggregatedLogs(context.Background(), "prod", "app=web", LogOptions{Follow: false, TailLines: 100})
	if err != nil {
		t.Fatalf("AggregatedLogs: %v", err)
	}
	defer func() { _ = rc.Close() }()

	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read merged stream: %v", err)
	}
	out := string(data)

	for _, want := range []string{"web-1 | ", "web-2 | "} {
		if !strings.Contains(out, want) {
			t.Errorf("merged output missing prefix %q; got:\n%s", want, out)
		}
	}
	if strings.Contains(out, "other |") {
		t.Errorf("merged output should not include the non-matching pod; got:\n%s", out)
	}
}

// A pod's regular, init, and ephemeral sources should all be streamed and qualified with pod/container.
func TestAggregatedLogsQualifiesMultiContainerPods(t *testing.T) {
	svc := testService(
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "prod", Labels: map[string]string{"app": "api"}},
			Spec: corev1.PodSpec{Containers: []corev1.Container{
				{Name: "server"},
				{Name: "sidecar"},
			},
				InitContainers: []corev1.Container{{Name: "migrate"}},
				EphemeralContainers: []corev1.EphemeralContainer{{
					EphemeralContainerCommon: corev1.EphemeralContainerCommon{Name: "debugger"},
				}},
			},
		},
	)

	rc, err := svc.AggregatedLogs(context.Background(), "prod", "app=api", LogOptions{})
	if err != nil {
		t.Fatalf("AggregatedLogs: %v", err)
	}
	defer func() { _ = rc.Close() }()

	out, _ := io.ReadAll(rc)
	for _, want := range []string{
		"api/server | ",
		"api/sidecar | ",
		"api/migrate | ",
		"api/debugger | ",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("merged output missing prefix %q; got:\n%s", want, out)
		}
	}
}

func TestAggregatedLogsPropagatesSinceSeconds(t *testing.T) {
	svc := testService(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod", Labels: map[string]string{"app": "web"}},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app"}}},
	})

	rc, err := svc.AggregatedLogs(context.Background(), "prod", "app=web", LogOptions{
		SinceSeconds: 600,
	})
	if err != nil {
		t.Fatalf("AggregatedLogs: %v", err)
	}
	if _, err := io.ReadAll(rc); err != nil {
		t.Fatalf("read merged stream: %v", err)
	}
	_ = rc.Close()

	client := svc.clientset.(*fake.Clientset)
	for _, action := range client.Actions() {
		if action.GetSubresource() != "log" {
			continue
		}
		generic, ok := action.(ktesting.GenericAction)
		if !ok {
			t.Fatalf("log action type = %T, want testing.GenericAction", action)
		}
		opts, ok := generic.GetValue().(*corev1.PodLogOptions)
		if !ok {
			t.Fatalf("log action value type = %T, want *corev1.PodLogOptions", generic.GetValue())
		}
		if opts.SinceSeconds == nil || *opts.SinceSeconds != 600 {
			t.Fatalf("SinceSeconds = %v, want a pointer to 600", opts.SinceSeconds)
		}
		return
	}
	t.Fatal("no pod log action was recorded")
}

func TestAggregatedLogsNoMatchingPods(t *testing.T) {
	svc := testService() // no pods seeded
	if _, err := svc.AggregatedLogs(context.Background(), "prod", "app=ghost", LogOptions{}); err == nil {
		t.Fatal("expected an error when no pods match the selector")
	}
}

// The LogOptions→PodLogOptions mapping is where the "0 tail lines means all" rule lives.
func TestBuildPodLogOptions(t *testing.T) {
	t.Run("zero tail lines leaves the pointer nil (means all lines)", func(t *testing.T) {
		got := buildPodLogOptions(LogOptions{Container: "app", TailLines: 0})
		if got.TailLines != nil {
			t.Fatalf("TailLines = %d, want nil so the server returns all lines", *got.TailLines)
		}
		if got.Container != "app" {
			t.Errorf("Container = %q, want app", got.Container)
		}
	})

	t.Run("positive tail lines is set by pointer", func(t *testing.T) {
		got := buildPodLogOptions(LogOptions{TailLines: 100})
		if got.TailLines == nil || *got.TailLines != 100 {
			t.Fatalf("TailLines = %v, want a pointer to 100", got.TailLines)
		}
	})

	t.Run("flags pass through", func(t *testing.T) {
		got := buildPodLogOptions(LogOptions{Follow: true, Previous: true, Timestamps: true})
		if !got.Follow || !got.Previous || !got.Timestamps {
			t.Fatalf("flags not propagated: %+v", got)
		}
	})

	t.Run("zero sinceSeconds leaves the pointer nil (no time bound)", func(t *testing.T) {
		got := buildPodLogOptions(LogOptions{})
		if got.SinceSeconds != nil {
			t.Fatalf("SinceSeconds = %d, want nil so the server applies no time bound", *got.SinceSeconds)
		}
	})

	t.Run("positive sinceSeconds is set by pointer", func(t *testing.T) {
		got := buildPodLogOptions(LogOptions{SinceSeconds: 600})
		if got.SinceSeconds == nil || *got.SinceSeconds != 600 {
			t.Fatalf("SinceSeconds = %v, want a pointer to 600", got.SinceSeconds)
		}
	})
}
