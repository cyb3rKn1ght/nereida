//go:build integration

package integration

// API-server integration tests.
//
// Black-box tests use only exported core APIs.
//
// Excluded from the default suite by the `integration` build tag.
//
// Setup envtest, then export KUBEBUILDER_ASSETS.
//
// Run `make test-integration`.

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/yaml"

	"nereida/core"
)

// envtestEnv boots a real API server + etcd and returns the core.Service under test.
func envtestEnv(t *testing.T) (*core.Service, *kubernetes.Clientset, func()) {
	t.Helper()
	env := &envtest.Environment{}
	cfg, err := env.Start()
	if err != nil {
		t.Skipf("envtest unavailable — run `setup-envtest use` and export KUBEBUILDER_ASSETS: %v", err)
	}
	stop := func() { _ = env.Stop() }

	svc, err := core.NewServiceForConfig(cfg)
	if err != nil {
		stop()
		t.Fatalf("core.NewServiceForConfig: %v", err)
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		stop()
		t.Fatalf("build clientset: %v", err)
	}
	return svc, cs, stop
}

func mustYAML(t *testing.T, obj any) string {
	t.Helper()
	b, err := yaml.Marshal(obj)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	return string(b)
}

// A stale resourceVersion must lose to a concurrent write.
func TestApplyResourceYAML_StaleResourceVersionConflicts(t *testing.T) {
	svc, cs, stop := envtestEnv(t)
	defer stop()
	ctx := context.Background()

	created, err := cs.CoreV1().ConfigMaps("default").Create(ctx,
		&corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: "cfg", Namespace: "default"},
			Data:       map[string]string{"k": "v1"},
		}, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("create configmap: %v", err)
	}

	// A manifest pinned to the *original* resourceVersion.
	staleYAML := mustYAML(t, &corev1.ConfigMap{
		TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "ConfigMap"},
		ObjectMeta: metav1.ObjectMeta{
			Name: "cfg", Namespace: "default", UID: created.UID, ResourceVersion: created.ResourceVersion,
		},
		Data: map[string]string{"k": "from-stale-editor"},
	})

	// Someone else writes first, bumping the live resourceVersion.
	created.Data["k"] = "from-other-writer"
	if _, err := cs.CoreV1().ConfigMaps("default").Update(ctx, created, metav1.UpdateOptions{}); err != nil {
		t.Fatalf("out-of-band update: %v", err)
	}

	_, err = svc.ApplyResourceYAML(ctx, "configmap", "default", "cfg", staleYAML)
	if err == nil {
		t.Fatal("applying a stale resourceVersion must conflict, not silently clobber")
	}
	if !apierrors.IsConflict(err) && !strings.Contains(strings.ToLower(err.Error()), "conflict") {
		t.Fatalf("want a conflict error, got: %v", err)
	}
}

// The API server — not our code — rejects an immutable change.
func TestApplyResourceYAML_ImmutableFieldRejected(t *testing.T) {
	svc, cs, stop := envtestEnv(t)
	defer stop()
	ctx := context.Background()

	created, err := cs.CoreV1().Pods("default").Create(ctx,
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
			Spec: corev1.PodSpec{Containers: []corev1.Container{
				{Name: "app", Image: "busybox:1.36"},
			}},
		}, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("create pod: %v", err)
	}

	mutated := created.DeepCopy()
	mutated.TypeMeta = metav1.TypeMeta{APIVersion: "v1", Kind: "Pod"}
	mutated.Spec.Containers[0].Name = "renamed" // forbidden on update

	if _, err := svc.ApplyResourceYAML(ctx, "pod", "default", "web", mustYAML(t, mutated)); err == nil {
		t.Fatal("renaming a pod container must be rejected by the API server")
	}
}

// The delete UID precondition is enforced by the server.
func TestDeletePod_UIDPreconditionHonored(t *testing.T) {
	svc, cs, stop := envtestEnv(t)
	defer stop()
	ctx := context.Background()

	created, err := cs.CoreV1().Pods("default").Create(ctx,
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
			Spec: corev1.PodSpec{Containers: []corev1.Container{
				{Name: "app", Image: "busybox:1.36"},
			}},
		}, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("create pod: %v", err)
	}

	const wrongUID = "00000000-0000-0000-0000-000000000000"
	if err := svc.DeletePod(ctx, "default", "web", wrongUID); err == nil {
		t.Fatal("delete with a mismatched UID precondition must fail")
	}
	if _, err := cs.CoreV1().Pods("default").Get(ctx, "web", metav1.GetOptions{}); err != nil {
		t.Fatalf("pod must survive a failed-precondition delete: %v", err)
	}

	if err := svc.DeletePod(ctx, "default", "web", string(created.UID)); err != nil {
		t.Fatalf("delete with the correct UID should succeed: %v", err)
	}
}
