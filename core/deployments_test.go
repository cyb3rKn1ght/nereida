package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

// rollbackPodTemplate builds a minimal rollback template.
func rollbackPodTemplate(image, hash string) corev1.PodTemplateSpec {
	labels := map[string]string{"app": "api"}
	if hash != "" {
		labels[appsv1.DefaultDeploymentUniqueLabelKey] = hash
	}
	return corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{Labels: labels},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "api", Image: image}}},
	}
}

// rollbackFixture seeds a Deployment at revision 2 plus its two ReplicaSets.
func rollbackFixture() (*fake.Clientset, *Service) {
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api", Namespace: "prod", UID: "dep-uid",
			Annotations: map[string]string{revisionAnnotation: "2"},
		},
		Spec: appsv1.DeploymentSpec{Template: rollbackPodTemplate("api:v2", "")},
	}
	controller := true
	ownerRef := metav1.OwnerReference{
		APIVersion: "apps/v1", Kind: "Deployment",
		Name: "api", UID: "dep-uid", Controller: &controller,
	}
	rs1 := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api-1", Namespace: "prod",
			Annotations:     map[string]string{revisionAnnotation: "1"},
			OwnerReferences: []metav1.OwnerReference{ownerRef},
		},
		Spec: appsv1.ReplicaSetSpec{Template: rollbackPodTemplate("api:v1", "hash1")},
	}
	rs2 := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api-2", Namespace: "prod",
			Annotations:     map[string]string{revisionAnnotation: "2"},
			OwnerReferences: []metav1.OwnerReference{ownerRef},
		},
		Spec: appsv1.ReplicaSetSpec{Template: rollbackPodTemplate("api:v2", "hash2")},
	}
	client := fake.NewSimpleClientset(dep, rs1, rs2)
	return client, &Service{clientset: client}
}

// patchedTemplate returns the rollback pod template.
func patchedTemplate(t *testing.T, client *fake.Clientset) corev1.PodTemplateSpec {
	t.Helper()
	actions := client.Actions()
	if len(actions) == 0 {
		t.Fatal("no client actions recorded")
	}
	patch, ok := actions[len(actions)-1].(ktesting.PatchAction)
	if !ok {
		t.Fatalf("last action is %T, want PatchAction", actions[len(actions)-1])
	}
	var ops []struct {
		Op    string          `json:"op"`
		Path  string          `json:"path"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(patch.GetPatch(), &ops); err != nil {
		t.Fatalf("rollback patch is not a JSON patch array: %v\n%s", err, patch.GetPatch())
	}
	for _, op := range ops {
		if op.Op == "replace" && op.Path == "/spec/template" {
			var tmpl corev1.PodTemplateSpec
			if err := json.Unmarshal(op.Value, &tmpl); err != nil {
				t.Fatalf("decode patched template: %v", err)
			}
			return tmpl
		}
	}
	t.Fatalf("rollback patch did not replace /spec/template: %s", patch.GetPatch())
	return corev1.PodTemplateSpec{}
}

func TestDeploymentRevisionsListsHistoryNewestFirst(t *testing.T) {
	_, svc := rollbackFixture() // revision 2 (api:v2, current) + revision 1 (api:v1)

	revs, err := svc.DeploymentRevisions(context.Background(), "prod", "api")
	if err != nil {
		t.Fatalf("DeploymentRevisions returned error: %v", err)
	}
	if len(revs) != 2 {
		t.Fatalf("got %d revisions, want 2: %+v", len(revs), revs)
	}
	// Newest first.
	if revs[0].Revision != 2 || revs[1].Revision != 1 {
		t.Fatalf("revisions not newest-first: %+v", revs)
	}
	if !revs[0].Current {
		t.Fatalf("revision 2 should be marked current: %+v", revs[0])
	}
	if revs[1].Current {
		t.Fatalf("revision 1 should not be current: %+v", revs[1])
	}
	if revs[0].Image != "api:v2" || revs[1].Image != "api:v1" {
		t.Fatalf("revision images wrong: %+v", revs)
	}
	// The pod-template-hash distinguishes revisions even when images match.
	if revs[0].PodTemplateHash != "hash2" || revs[1].PodTemplateHash != "hash1" {
		t.Fatalf("pod-template-hash not surfaced per revision: %+v", revs)
	}
}

func TestSetDeploymentPausedChecksUIDAndUpdates(t *testing.T) {
	client := fake.NewSimpleClientset(&appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "prod", UID: "dep-uid"},
	})
	svc := &Service{clientset: client}

	if err := svc.SetDeploymentPaused(context.Background(), "prod", "api", "dep-uid", true); err != nil {
		t.Fatalf("SetDeploymentPaused returned error: %v", err)
	}
	got, err := client.AppsV1().Deployments("prod").Get(context.Background(), "api", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get updated Deployment: %v", err)
	}
	if !got.Spec.Paused {
		t.Fatal("spec.paused = false, want true")
	}
	if err := svc.SetDeploymentPaused(context.Background(), "prod", "api", "stale-uid", false); err == nil {
		t.Fatal("SetDeploymentPaused accepted a stale UID")
	}
}

func TestDeploymentRevisionsIgnoresUnownedReplicaSet(t *testing.T) {
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api", Namespace: "prod", UID: "dep-uid",
			Annotations: map[string]string{revisionAnnotation: "1"},
		},
		Spec: appsv1.DeploymentSpec{Template: rollbackPodTemplate("api:v1", "")},
	}
	controller := true
	owned := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api-1", Namespace: "prod",
			Annotations: map[string]string{revisionAnnotation: "1"},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "apps/v1", Kind: "Deployment",
				Name: "api", UID: "dep-uid", Controller: &controller,
			}},
		},
		Spec: appsv1.ReplicaSetSpec{Template: rollbackPodTemplate("api:v1", "hash1")},
	}
	foreign := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: "other-9", Namespace: "prod",
			Annotations: map[string]string{revisionAnnotation: "9"},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "apps/v1", Kind: "Deployment",
				Name: "other", UID: "other-uid", Controller: &controller,
			}},
		},
		Spec: appsv1.ReplicaSetSpec{Template: rollbackPodTemplate("other:v9", "hashX")},
	}
	client := fake.NewSimpleClientset(dep, owned, foreign)
	svc := &Service{clientset: client}

	revs, err := svc.DeploymentRevisions(context.Background(), "prod", "api")
	if err != nil {
		t.Fatalf("DeploymentRevisions returned error: %v", err)
	}
	if len(revs) != 1 || revs[0].Revision != 1 {
		t.Fatalf("foreign ReplicaSet leaked into history: %+v", revs)
	}
}

func TestDeploymentRevisionsMarksCurrentByTemplateNotHighestNumber(t *testing.T) {
	// Regression: the Deployment is *running* the older template (v1).
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api", Namespace: "prod", UID: "dep-uid",
			Annotations: map[string]string{revisionAnnotation: "2"},
		},
		Spec: appsv1.DeploymentSpec{Template: rollbackPodTemplate("api:v1", "")}, // live = v1
	}
	controller := true
	ownerRef := metav1.OwnerReference{
		APIVersion: "apps/v1", Kind: "Deployment",
		Name: "api", UID: "dep-uid", Controller: &controller,
	}
	rs1 := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api-1", Namespace: "prod",
			Annotations:     map[string]string{revisionAnnotation: "1"},
			OwnerReferences: []metav1.OwnerReference{ownerRef},
		},
		Spec: appsv1.ReplicaSetSpec{Template: rollbackPodTemplate("api:v1", "hash1")},
	}
	rs2 := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api-2", Namespace: "prod",
			Annotations:     map[string]string{revisionAnnotation: "2"},
			OwnerReferences: []metav1.OwnerReference{ownerRef},
		},
		Spec: appsv1.ReplicaSetSpec{Template: rollbackPodTemplate("api:v2", "hash2")},
	}
	client := fake.NewSimpleClientset(dep, rs1, rs2)
	svc := &Service{clientset: client}

	revs, err := svc.DeploymentRevisions(context.Background(), "prod", "api")
	if err != nil {
		t.Fatalf("DeploymentRevisions returned error: %v", err)
	}
	if len(revs) != 2 || revs[0].Revision != 2 || revs[1].Revision != 1 {
		t.Fatalf("unexpected revisions: %+v", revs)
	}
	if revs[0].Current {
		t.Fatalf("revision 2 (api:v2) must not be current while v1 is live: %+v", revs[0])
	}
	if !revs[1].Current {
		t.Fatalf("revision 1 (api:v1) is what's running and must be current: %+v", revs[1])
	}

	// And rolling forward to the highest revision (2) must actually work.
	if err := svc.RollbackDeployment(context.Background(), "prod", "api", "dep-uid", 2); err != nil {
		t.Fatalf("rolling forward to revision 2 failed: %v", err)
	}
	if got := patchedTemplate(t, client).Spec.Containers[0].Image; got != "api:v2" {
		t.Fatalf("rolled forward to image %q, want api:v2", got)
	}
}

func TestRollbackDeploymentRestoresPreviousRevision(t *testing.T) {
	client, svc := rollbackFixture()

	if err := svc.RollbackDeployment(context.Background(), "prod", "api", "dep-uid", 0); err != nil {
		t.Fatalf("RollbackDeployment returned error: %v", err)
	}

	tmpl := patchedTemplate(t, client)
	if got := tmpl.Spec.Containers[0].Image; got != "api:v1" {
		t.Fatalf("rolled back to image %q, want api:v1", got)
	}
	// The controller-managed hash label must be stripped before patching back.
	if _, ok := tmpl.Labels[appsv1.DefaultDeploymentUniqueLabelKey]; ok {
		t.Fatalf("rolled-back template still carries %s label", appsv1.DefaultDeploymentUniqueLabelKey)
	}
}

func TestRollbackDeploymentToSpecificRevision(t *testing.T) {
	client, svc := rollbackFixture()

	if err := svc.RollbackDeployment(context.Background(), "prod", "api", "dep-uid", 1); err != nil {
		t.Fatalf("RollbackDeployment(toRevision=1) returned error: %v", err)
	}
	if got := patchedTemplate(t, client).Spec.Containers[0].Image; got != "api:v1" {
		t.Fatalf("rolled back to image %q, want api:v1", got)
	}
}

func TestRollbackDeploymentRejectsUIDMismatch(t *testing.T) {
	client, svc := rollbackFixture()

	err := svc.RollbackDeployment(context.Background(), "prod", "api", "stale-uid", 0)
	if err == nil {
		t.Fatal("RollbackDeployment with a stale uid did not error")
	}
	if !strings.Contains(err.Error(), "identity changed") {
		t.Fatalf("error %q does not mention the identity guard", err)
	}
	// A failed precondition must not reach a write.
	for _, a := range client.Actions() {
		if a.GetVerb() == "patch" {
			t.Fatal("RollbackDeployment patched despite a uid mismatch")
		}
	}
}

func TestRollbackDeploymentNoPreviousRevision(t *testing.T) {
	// Deployment at revision 1 with only its current ReplicaSet — nothing to undo.
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api", Namespace: "prod", UID: "dep-uid",
			Annotations: map[string]string{revisionAnnotation: "1"},
		},
		Spec: appsv1.DeploymentSpec{Template: rollbackPodTemplate("api:v1", "")},
	}
	controller := true
	rs1 := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api-1", Namespace: "prod",
			Annotations: map[string]string{revisionAnnotation: "1"},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "apps/v1", Kind: "Deployment",
				Name: "api", UID: "dep-uid", Controller: &controller,
			}},
		},
		Spec: appsv1.ReplicaSetSpec{Template: rollbackPodTemplate("api:v1", "hash1")},
	}
	client := fake.NewSimpleClientset(dep, rs1)
	svc := &Service{clientset: client}

	err := svc.RollbackDeployment(context.Background(), "prod", "api", "dep-uid", 0)
	if err == nil || !strings.Contains(err.Error(), "no previous revision") {
		t.Fatalf("got %v, want a no-previous-revision error", err)
	}
}

func TestRollbackDeploymentSkipsWhenAlreadyAtRevision(t *testing.T) {
	client, svc := rollbackFixture()

	// Revision 2's template already matches the live Deployment.
	err := svc.RollbackDeployment(context.Background(), "prod", "api", "dep-uid", 2)
	if err == nil || !strings.Contains(err.Error(), "nothing to roll back") {
		t.Fatalf("got %v, want a nothing-to-roll-back error", err)
	}
	for _, a := range client.Actions() {
		if a.GetVerb() == "patch" {
			t.Fatal("RollbackDeployment patched even though the template already matched")
		}
	}
}

func TestRollbackDeploymentIgnoresUnownedReplicaSet(t *testing.T) {
	// A revision-1 ReplicaSet exists, but it belongs to a different controller.
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api", Namespace: "prod", UID: "dep-uid",
			Annotations: map[string]string{revisionAnnotation: "2"},
		},
		Spec: appsv1.DeploymentSpec{Template: rollbackPodTemplate("api:v2", "")},
	}
	controller := true
	current := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api-2", Namespace: "prod",
			Annotations: map[string]string{revisionAnnotation: "2"},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "apps/v1", Kind: "Deployment",
				Name: "api", UID: "dep-uid", Controller: &controller,
			}},
		},
		Spec: appsv1.ReplicaSetSpec{Template: rollbackPodTemplate("api:v2", "hash2")},
	}
	foreign := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: "other-1", Namespace: "prod",
			Annotations: map[string]string{revisionAnnotation: "1"},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "apps/v1", Kind: "Deployment",
				Name: "other", UID: "other-uid", Controller: &controller,
			}},
		},
		Spec: appsv1.ReplicaSetSpec{Template: rollbackPodTemplate("other:v1", "hashX")},
	}
	client := fake.NewSimpleClientset(dep, current, foreign)
	svc := &Service{clientset: client}

	err := svc.RollbackDeployment(context.Background(), "prod", "api", "dep-uid", 0)
	if err == nil || !strings.Contains(err.Error(), "no previous revision") {
		t.Fatalf("got %v, want a no-previous-revision error (foreign ReplicaSet must be ignored)", err)
	}
}

func TestRollbackDeploymentRejectsPaused(t *testing.T) {
	client, svc := rollbackFixture()
	// Pause the seeded Deployment.
	dep, err := client.AppsV1().Deployments("prod").Get(context.Background(), "api", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get seeded deployment: %v", err)
	}
	dep.Spec.Paused = true
	if _, err = client.AppsV1().Deployments("prod").Update(context.Background(), dep, metav1.UpdateOptions{}); err != nil {
		t.Fatalf("pause deployment: %v", err)
	}

	err = svc.RollbackDeployment(context.Background(), "prod", "api", "dep-uid", 0)
	if err == nil || !strings.Contains(err.Error(), "paused") {
		t.Fatalf("got %v, want a paused-deployment error", err)
	}
}

// TestWorkloadYAMLRestoreTypeMeta covers the workload manifest getters, whose
// typed Gets clear TypeMeta that cleanYAML must restore for the YAML tab.
func TestWorkloadYAMLRestoreTypeMeta(t *testing.T) {
	svc := testService(
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "prod"}},
		&appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "prod"}},
		&appsv1.DaemonSet{ObjectMeta: metav1.ObjectMeta{Name: "agent", Namespace: "prod"}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"}},
	)

	cases := []struct {
		name       string
		fetch      func() (string, error)
		apiVersion string
		kind       string
	}{
		{"Deployment", func() (string, error) { return svc.DeploymentYAML(context.Background(), "prod", "api") }, "apps/v1", "Deployment"},
		{"StatefulSet", func() (string, error) { return svc.StatefulSetYAML(context.Background(), "prod", "db") }, "apps/v1", "StatefulSet"},
		{"DaemonSet", func() (string, error) { return svc.DaemonSetYAML(context.Background(), "prod", "agent") }, "apps/v1", "DaemonSet"},
		{"Service", func() (string, error) { return svc.ServiceYAML(context.Background(), "prod", "web") }, "v1", "Service"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := tc.fetch()
			if err != nil {
				t.Fatalf("%s YAML returned error: %v", tc.name, err)
			}
			if !strings.Contains(out, "apiVersion: "+tc.apiVersion) || !strings.Contains(out, "kind: "+tc.kind) {
				t.Errorf("%s YAML missing restored TypeMeta:\n%s", tc.name, out)
			}
		})
	}

	t.Run("NotFound", func(t *testing.T) {
		if _, err := svc.DeploymentYAML(context.Background(), "prod", "missing"); err == nil {
			t.Fatal("DeploymentYAML for a missing object: got nil error, want not-found")
		}
	})
}
