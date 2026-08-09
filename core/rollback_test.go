package core

import (
	"context"
	"encoding/json"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
)

// podTemplate is a minimal template whose only varying field is the image.
func podTemplate(image string) corev1.PodTemplateSpec {
	return corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "app", Image: image}},
		},
	}
}

// controllerRevision builds a ControllerRevision owned by `owner`, storing the
// {"spec":{"template":…}} patch the apps controllers write.
func controllerRevision(name string, rev int64, ownerKind string, owner types.UID, tmpl corev1.PodTemplateSpec) *appsv1.ControllerRevision {
	raw, err := json.Marshal(map[string]any{"spec": map[string]any{"template": tmpl}})
	if err != nil {
		panic(err)
	}
	return &appsv1.ControllerRevision{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: "prod",
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "apps/v1",
				Kind:       ownerKind,
				Name:       "db",
				UID:        owner,
				Controller: new(true),
			}},
		},
		Revision: rev,
		Data:     runtime.RawExtension{Raw: raw},
	}
}

func TestStatefulSetRevisionsAndRollback(t *testing.T) {
	sts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "prod", UID: "sts-uid"},
		Spec:       appsv1.StatefulSetSpec{Template: podTemplate("app:v2")},
	}
	client := fake.NewSimpleClientset(
		sts,
		controllerRevision("db-1", 1, "StatefulSet", "sts-uid", podTemplate("app:v1")),
		controllerRevision("db-2", 2, "StatefulSet", "sts-uid", podTemplate("app:v2")),
		// A revision owned by a different workload must be ignored.
		controllerRevision("other-9", 9, "StatefulSet", "someone-else", podTemplate("app:v9")),
	)
	svc := &Service{clientset: client}

	revs, err := svc.StatefulSetRevisions(context.Background(), "prod", "db")
	if err != nil {
		t.Fatalf("StatefulSetRevisions: %v", err)
	}
	if len(revs) != 2 {
		t.Fatalf("got %d revisions, want 2 (foreign revision must be excluded): %#v", len(revs), revs)
	}
	// Newest first, and revision 2 (matching the live template) is current.
	if revs[0].Revision != 2 || !revs[0].Current {
		t.Errorf("revision 2 should be first and current: %#v", revs[0])
	}
	if revs[1].Revision != 1 || revs[1].Current {
		t.Errorf("revision 1 should be second and not current: %#v", revs[1])
	}

	// Roll back to the previous revision (0) → template returns to app:v1.
	if err = svc.RollbackStatefulSet(context.Background(), "prod", "db", "sts-uid", 0); err != nil {
		t.Fatalf("RollbackStatefulSet: %v", err)
	}
	got, err := client.AppsV1().StatefulSets("prod").Get(context.Background(), "db", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get statefulset: %v", err)
	}
	if img := got.Spec.Template.Spec.Containers[0].Image; img != "app:v1" {
		t.Fatalf("after rollback image = %q, want app:v1", img)
	}

	// A stale row UID must be rejected.
	if err := svc.RollbackStatefulSet(context.Background(), "prod", "db", "stale", 0); err == nil {
		t.Fatal("RollbackStatefulSet accepted a stale UID")
	}
}

func TestDaemonSetRollbackToExplicitRevision(t *testing.T) {
	ds := &appsv1.DaemonSet{
		ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "prod", UID: "ds-uid"},
		Spec:       appsv1.DaemonSetSpec{Template: podTemplate("agent:v2")},
	}
	client := fake.NewSimpleClientset(
		ds,
		controllerRevision("db-1", 1, "DaemonSet", "ds-uid", podTemplate("agent:v1")),
		controllerRevision("db-2", 2, "DaemonSet", "ds-uid", podTemplate("agent:v2")),
	)
	svc := &Service{clientset: client}

	// Explicit revision 1.
	if err := svc.RollbackDaemonSet(context.Background(), "prod", "db", "ds-uid", 1); err != nil {
		t.Fatalf("RollbackDaemonSet: %v", err)
	}
	got, err := client.AppsV1().DaemonSets("prod").Get(context.Background(), "db", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get daemonset: %v", err)
	}
	if img := got.Spec.Template.Spec.Containers[0].Image; img != "agent:v1" {
		t.Fatalf("after rollback image = %q, want agent:v1", img)
	}

	// The template now matches revision 1, so targeting it again is a no-op
	// error rather than a silent write.
	if err := svc.RollbackDaemonSet(context.Background(), "prod", "db", "ds-uid", 1); err == nil {
		t.Fatal("expected error rolling back to the already-current revision")
	}
}

// ownedBy builds a controller owner reference for a fixture object.
func ownedBy(kind, name string, uid types.UID) metav1.OwnerReference {
	controller := true
	return metav1.OwnerReference{
		APIVersion: "apps/v1", Kind: kind, Name: name, UID: uid, Controller: &controller,
	}
}

func TestRolloutHistoryResolvesDeploymentThroughReplicaSet(t *testing.T) {
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api", Namespace: "prod", UID: "dep-uid",
			Annotations: map[string]string{revisionAnnotation: "2"},
		},
		Spec: appsv1.DeploymentSpec{Template: rollbackPodTemplate("api:v2", "")},
	}
	rs1 := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api-1", Namespace: "prod", UID: "rs1-uid",
			Annotations:     map[string]string{revisionAnnotation: "1"},
			OwnerReferences: []metav1.OwnerReference{ownedBy("Deployment", "api", "dep-uid")},
		},
		Spec: appsv1.ReplicaSetSpec{Template: rollbackPodTemplate("api:v1", "hash1")},
	}
	rs2 := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api-2", Namespace: "prod", UID: "rs2-uid",
			Annotations:     map[string]string{revisionAnnotation: "2"},
			OwnerReferences: []metav1.OwnerReference{ownedBy("Deployment", "api", "dep-uid")},
		},
		Spec: appsv1.ReplicaSetSpec{Template: rollbackPodTemplate("api:v2", "hash2")},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api-2-abcde", Namespace: "prod",
			OwnerReferences: []metav1.OwnerReference{ownedBy("ReplicaSet", "api-2", "rs2-uid")},
		},
	}
	svc := &Service{clientset: fake.NewSimpleClientset(dep, rs1, rs2, pod)}

	got, err := svc.RolloutHistory(context.Background(), "prod", "api-2-abcde")
	if err != nil {
		t.Fatalf("RolloutHistory: %v", err)
	}
	if got.WorkloadKind != "Deployment" || got.WorkloadName != "api" {
		t.Fatalf("resolved owner = %s/%s, want Deployment/api", got.WorkloadKind, got.WorkloadName)
	}
	if len(got.Revisions) != 2 {
		t.Fatalf("got %d revisions, want 2: %#v", len(got.Revisions), got.Revisions)
	}
	if got.Revisions[0].Revision != 2 || !got.Revisions[0].Current {
		t.Errorf("revision 2 should be first and current: %#v", got.Revisions[0])
	}
}

func TestRolloutHistoryResolvesStatefulSet(t *testing.T) {
	sts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "prod", UID: "sts-uid"},
		Spec:       appsv1.StatefulSetSpec{Template: podTemplate("app:v1")},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "db-0", Namespace: "prod",
			OwnerReferences: []metav1.OwnerReference{ownedBy("StatefulSet", "db", "sts-uid")},
		},
	}
	svc := &Service{clientset: fake.NewSimpleClientset(
		sts, pod,
		controllerRevision("db-1", 1, "StatefulSet", "sts-uid", podTemplate("app:v1")),
	)}

	got, err := svc.RolloutHistory(context.Background(), "prod", "db-0")
	if err != nil {
		t.Fatalf("RolloutHistory: %v", err)
	}
	if got.WorkloadKind != "StatefulSet" || got.WorkloadName != "db" {
		t.Fatalf("resolved owner = %s/%s, want StatefulSet/db", got.WorkloadKind, got.WorkloadName)
	}
	if len(got.Revisions) != 1 {
		t.Fatalf("got %d revisions, want 1: %#v", len(got.Revisions), got.Revisions)
	}
}

func TestRolloutHistoryWithoutRolloutOwnerIsEmpty(t *testing.T) {
	// A bare pod and a Job-owned pod both have no rollout history — and neither
	// is an error.
	bare := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "loner", Namespace: "prod"}}
	jobPod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "batch-xyz", Namespace: "prod",
			OwnerReferences: []metav1.OwnerReference{ownedBy("Job", "batch", "job-uid")},
		},
	}
	svc := &Service{clientset: fake.NewSimpleClientset(bare, jobPod)}

	for _, name := range []string{"loner", "batch-xyz"} {
		got, err := svc.RolloutHistory(context.Background(), "prod", name)
		if err != nil {
			t.Fatalf("RolloutHistory(%s): %v", name, err)
		}
		if got.WorkloadKind != "" || len(got.Revisions) != 0 {
			t.Errorf("pod %q should have no rollout history, got %#v", name, got)
		}
	}
}
