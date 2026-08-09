package core

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

// C12: the kind argument selects the typed client.
func TestApplyResourceYAMLValidatesGVK(t *testing.T) {
	svc := testService(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "cfg", Namespace: "prod", UID: "cfg-uid", ResourceVersion: "1",
	}})
	bad := map[string]string{
		"wrong kind":          "apiVersion: v1\nkind: Secret\nmetadata:\n  name: cfg\n  namespace: prod\n",
		"wrong group/version": "apiVersion: v2\nkind: ConfigMap\nmetadata:\n  name: cfg\n  namespace: prod\n",
		"missing type meta":   "metadata:\n  name: cfg\n  namespace: prod\n",
		"kind case":           "apiVersion: v1\nkind: configmap\nmetadata:\n  name: cfg\n  namespace: prod\n",
	}
	for name, y := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := svc.ApplyResourceYAML(context.Background(), "configmap", "prod", "cfg", y); err == nil {
				t.Error("expected GVK validation error, got nil")
			}
		})
	}
	good := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n  namespace: prod\n  uid: cfg-uid\n  resourceVersion: \"1\"\ndata:\n  k: v\n"
	if _, err := svc.ApplyResourceYAML(context.Background(), "configmap", "prod", "cfg", good); err != nil {
		t.Fatalf("matching GVK should apply cleanly: %v", err)
	}
}

// An edit draft must keep the served metadata.resourceVersion and metadata.uid.
func TestApplyResourceYAMLRequiresResourceVersionAndUID(t *testing.T) {
	svc := testService(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "cfg", Namespace: "prod", UID: "cfg-uid", ResourceVersion: "1",
	}})
	cases := map[string]string{
		"missing both":            "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n  namespace: prod\n",
		"missing uid":             "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n  namespace: prod\n  resourceVersion: \"1\"\n",
		"missing resourceVersion": "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n  namespace: prod\n  uid: cfg-uid\n",
	}
	for name, y := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := svc.ApplyResourceYAML(context.Background(), "configmap", "prod", "cfg", y)
			if err == nil || !strings.Contains(err.Error(), "resourceVersion") {
				t.Errorf("expected a resourceVersion/uid guard error, got %v", err)
			}
		})
	}
}

// C30: scale/restart verify identity.
func TestScaleDeploymentGuardsReplicasAndIdentity(t *testing.T) {
	if err := (&Service{clientset: fake.NewSimpleClientset()}).
		ScaleDeployment(context.Background(), "prod", "api", "", -1); err == nil {
		t.Fatal("negative replicas must be rejected")
	}

	client := fake.NewSimpleClientset()
	installScaleReactors(client, "deployments", 2) // the fake scale carries no UID
	svc := &Service{clientset: client}
	if err := svc.ScaleDeployment(context.Background(), "prod", "api", "expected-uid", 3); err == nil {
		t.Fatal("a UID that doesn't match the live object must fail the scale")
	}
}

// C30: delete carries the UID as a precondition.
func TestDeletePodSetsUIDPrecondition(t *testing.T) {
	client := fake.NewSimpleClientset(&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"}})
	var seen *metav1.Preconditions
	client.PrependReactor("delete", "pods", func(a ktesting.Action) (bool, runtime.Object, error) {
		seen = a.(ktesting.DeleteAction).GetDeleteOptions().Preconditions
		return false, nil, nil // fall through to the default tracker delete
	})
	svc := &Service{clientset: client}
	if err := svc.DeletePod(context.Background(), "prod", "web", "pod-uid-123"); err != nil {
		t.Fatalf("DeletePod: %v", err)
	}
	if seen == nil || seen.UID == nil || string(*seen.UID) != "pod-uid-123" {
		t.Fatalf("delete precondition UID = %#v, want pod-uid-123", seen)
	}
}

// EnsurePodUID is the name-reuse guard for session-style actions.
func TestEnsurePodUIDGuardsNameReuse(t *testing.T) {
	svc := testService(&corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: "web", Namespace: "prod", UID: "live-uid",
	}})

	if err := svc.EnsurePodUID(context.Background(), "prod", "web", "live-uid"); err != nil {
		t.Fatalf("matching UID must pass: %v", err)
	}
	if err := svc.EnsurePodUID(context.Background(), "prod", "web", "stale-uid"); err == nil {
		t.Fatal("a replaced pod (UID mismatch) must be refused")
	} else if !strings.Contains(err.Error(), "identity changed") {
		t.Fatalf("mismatch error should explain the identity change, got %v", err)
	}
	if err := svc.EnsurePodUID(context.Background(), "prod", "web", ""); err != nil {
		t.Fatalf("an empty UID must skip the check: %v", err)
	}
	if err := svc.EnsurePodUID(context.Background(), "prod", "gone", "any-uid"); err == nil {
		t.Fatal("a missing pod must surface the lookup error")
	}
}

// C24: effective pod limits include restartable init sidecars.
func TestPodEffectiveLimitsIncludeSidecarsOverheadAndPodLevel(t *testing.T) {
	always := corev1.ContainerRestartPolicyAlways
	cpu := resource.MustParse
	mem := resource.MustParse
	lim := func(c, m string) corev1.ResourceRequirements {
		return corev1.ResourceRequirements{Limits: corev1.ResourceList{
			corev1.ResourceCPU: cpu(c), corev1.ResourceMemory: mem(m),
		}}
	}

	// app (200m/256Mi) + sidecar (100m/128Mi) + overhead (50m/64Mi).
	pod := corev1.Pod{Spec: corev1.PodSpec{
		Containers: []corev1.Container{{Name: "app", Resources: lim("200m", "256Mi")}},
		InitContainers: []corev1.Container{
			{Name: "setup", Resources: lim("500m", "1Gi")},                             // ordinary init: excluded
			{Name: "sidecar", RestartPolicy: &always, Resources: lim("100m", "128Mi")}, // sidecar: counted
		},
		Overhead: corev1.ResourceList{corev1.ResourceCPU: cpu("50m"), corev1.ResourceMemory: mem("64Mi")},
	}}
	gotCPU, gotMem := podEffectiveLimits(pod)
	if wantCPU := int64(350); gotCPU != wantCPU { // 200+100+50
		t.Errorf("cpu limit = %d, want %d", gotCPU, wantCPU)
	}
	if wantMem := int64((256 + 128 + 64) * 1024 * 1024); gotMem != wantMem {
		t.Errorf("mem limit = %d, want %d", gotMem, wantMem)
	}

	// An uncapped regular container makes the pod unbounded for that resource.
	unbounded := corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{
		{Name: "app", Resources: lim("200m", "256Mi")},
		{Name: "other"}, // no limits
	}}}
	if c, m := podEffectiveLimits(unbounded); c != 0 || m != 0 {
		t.Errorf("unbounded pod limits = (%d,%d), want (0,0)", c, m)
	}

	// Pod-level resources are authoritative.
	podLevel := corev1.Pod{Spec: corev1.PodSpec{
		Containers: []corev1.Container{{Name: "app", Resources: lim("200m", "256Mi")}},
		Resources:  &corev1.ResourceRequirements{Limits: corev1.ResourceList{corev1.ResourceCPU: cpu("1")}},
	}}
	if c, _ := podEffectiveLimits(podLevel); c != 1000 {
		t.Errorf("pod-level cpu limit = %d, want 1000", c)
	}
}

// C32: a started restartable init container must not leave the pod displayed as forever-initializing.
func TestPodStatusHandlesNativeSidecars(t *testing.T) {
	always := corev1.ContainerRestartPolicyAlways
	started := true
	pod := corev1.Pod{
		Spec: corev1.PodSpec{
			InitContainers: []corev1.Container{{Name: "sidecar", RestartPolicy: &always}},
			Containers:     []corev1.Container{{Name: "app"}},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			InitContainerStatuses: []corev1.ContainerStatus{
				{Name: "sidecar", Started: &started, RestartCount: 2, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}},
			},
			ContainerStatuses: []corev1.ContainerStatus{
				{Name: "app", Ready: true, RestartCount: 1, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}},
			},
		},
	}
	if got := podDisplayStatus(pod); got != "Running" {
		t.Fatalf("podDisplayStatus = %q, want Running (sidecar must not read as initializing)", got)
	}

	svc := testService(&pod)
	pods, err := svc.Pods(context.Background(), "")
	if err != nil {
		t.Fatalf("Pods: %v", err)
	}
	if pods[0].Restarts != 3 { // 2 (init) + 1 (regular)
		t.Fatalf("restarts = %d, want 3 (init + regular)", pods[0].Restarts)
	}
}

// C33: a repeating EventSeries provides the freshest timestamp and the real occurrence count.
func TestEventSeriesTimestampAndCount(t *testing.T) {
	old := metav1.NewTime(mustTime("2020-01-01T00:00:00Z"))
	recent := metav1.NewMicroTime(mustTime("2020-01-01T01:00:00Z"))
	e := corev1.Event{
		LastTimestamp: old,
		Count:         1,
		Series:        &corev1.EventSeries{Count: 9, LastObservedTime: recent},
	}
	if got := eventTime(e); !got.Equal(recent.Time) {
		t.Errorf("eventTime = %v, want series LastObservedTime %v", got, recent.Time)
	}
	if got := eventCount(e); got != 9 {
		t.Errorf("eventCount = %d, want series count 9", got)
	}
}

// C21: Secrets are listed via the metadata API so values never transfer.
func TestSecretsListIsMetadataOnly(t *testing.T) {
	svc := testService(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "tls", Namespace: "prod"},
		Type:       corev1.SecretTypeTLS,
		Data:       map[string][]byte{"tls.crt": []byte("secret")},
	})
	rows, err := svc.Secrets(context.Background(), "prod")
	if err != nil {
		t.Fatalf("Secrets: %v", err)
	}
	if len(rows) != 1 || rows[0].Name != "tls" || rows[0].Namespace != "prod" {
		t.Fatalf("unexpected secret rows: %#v", rows)
	}

	noMeta := &Service{clientset: fake.NewSimpleClientset()}
	if _, err := noMeta.Secrets(context.Background(), "prod"); err == nil {
		t.Fatal("Secrets must refuse to list without a metadata client")
	}
}

// C23: a broad selector can't open an unbounded number of log streams.
func TestAggregatedLogsCapsSources(t *testing.T) {
	var objs []runtime.Object
	for i := range maxAggregatedLogSources + 5 {
		objs = append(objs, &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "p" + strconv.Itoa(i), Namespace: "prod", Labels: map[string]string{"app": "web"}},
			Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "c"}}},
		})
	}
	svc := testService(objs...)
	rc, err := svc.AggregatedLogs(context.Background(), "prod", "app=web", LogOptions{})
	if err != nil {
		t.Fatalf("AggregatedLogs: %v", err)
	}
	defer func() { _ = rc.Close() }()
	buf := make([]byte, 64*1024)
	var sb strings.Builder
	for {
		n, rerr := rc.Read(buf)
		sb.Write(buf[:n])
		if rerr != nil {
			break
		}
		if sb.Len() > 256*1024 {
			break
		}
	}
	if !strings.Contains(sb.String(), "aggregated logs limited to") {
		t.Fatalf("expected an omission notice in the merged feed, got:\n%s", sb.String())
	}
}

// A list that hits maxListItems with pages still remaining must say so.
func TestPaginateReportsTruncation(t *testing.T) {
	page := make([]int, listPageSize)
	pages := 0
	endless := func(cont string) ([]int, string, error) {
		pages++
		return page, "more", nil // never runs out of pages
	}
	items, err := paginate(endless)
	if !errors.Is(err, ErrListTruncated) {
		t.Fatalf("err = %v, want ErrListTruncated", err)
	}
	if len(items) != maxListItems {
		t.Fatalf("truncated paginate returned %d items, want exactly the documented cap %d", len(items), maxListItems)
	}
	if pages > maxListItems/listPageSize+1 {
		t.Fatalf("paginate kept fetching after the cap: %d pages", pages)
	}

	// Pages smaller than listPageSize land past the cap mid-page.
	shortPage := make([]int, listPageSize-1)
	shortEndless := func(cont string) ([]int, string, error) {
		return shortPage, "more", nil
	}
	items, err = paginate(shortEndless)
	if !errors.Is(err, ErrListTruncated) {
		t.Fatalf("err = %v, want ErrListTruncated", err)
	}
	if len(items) != maxListItems {
		t.Fatalf("partial pages overshot the cap: %d items, want %d", len(items), maxListItems)
	}

	// Exactly maxListItems with no continue token: complete, not truncated.
	served := 0
	bounded := func(cont string) ([]int, string, error) {
		served += listPageSize
		next := "more"
		if served >= maxListItems {
			next = ""
		}
		return page, next, nil
	}
	if _, err := paginate(bounded); err != nil {
		t.Fatalf("a list ending exactly at the cap must not report truncation: %v", err)
	}
}

// fleetList must treat ErrListTruncated as a warning, not a failure.
func TestFleetListKeepsTruncatedRowsAndWarns(t *testing.T) {
	f := newFleetWithServices(map[string]*Service{"ctx-a": {}}, map[string]string{"ctx-a": "cluster-a"})
	items, errs := fleetList(f, context.Background(), []string{"ctx-a"},
		func(*Service, context.Context) ([]string, error) {
			return []string{"row-1", "row-2"}, ErrListTruncated
		},
		func(*string, string, string) {})
	if len(items) != 2 {
		t.Fatalf("truncated rows must be kept, got %v", items)
	}
	if len(errs) != 1 || errs[0].Context != "ctx-a" || !strings.Contains(errs[0].Error, "truncated") {
		t.Fatalf("expected a per-context truncation notice, got %+v", errs)
	}
}

func mustTime(s string) time.Time {
	parsed, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return parsed
}
