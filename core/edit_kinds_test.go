package core

import (
	"context"
	"strings"
	"testing"

	autoscalingv2 "k8s.io/api/autoscaling/v2"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
)

// ApplyResourceYAML now accepts the kinds that were previously view-only. Each
// case seeds an object with label env=old and applies a manifest that flips it
// to env=new, proving the new typed-client branch updates the right object.
func TestApplyResourceYAMLSupportsNewKinds(t *testing.T) {
	withLabel := func(env string) map[string]string { return map[string]string{"env": env} }
	cases := []struct {
		name   string
		kind   string
		object runtime.Object
		yaml   string
		label  func(s *Service) (string, error)
	}{
		{
			name: "cronjob",
			kind: "cronjob",
			object: &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{
				Name: "nightly", Namespace: "prod", UID: "cj-uid", ResourceVersion: "1", Labels: withLabel("old"),
			}},
			yaml: "apiVersion: batch/v1\nkind: CronJob\nmetadata:\n  name: nightly\n  namespace: prod\n  uid: cj-uid\n  resourceVersion: \"1\"\n  labels:\n    env: new\nspec:\n  schedule: \"0 3 * * *\"\n",
			label: func(s *Service) (string, error) {
				o, err := s.clientset.BatchV1().CronJobs("prod").Get(context.Background(), "nightly", metav1.GetOptions{})
				if err != nil {
					return "", err
				}
				return o.Labels["env"], nil
			},
		},
		{
			name: "pvc",
			kind: "pvc",
			object: &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{
				Name: "data", Namespace: "prod", UID: "pvc-uid", ResourceVersion: "1", Labels: withLabel("old"),
			}},
			yaml: "apiVersion: v1\nkind: PersistentVolumeClaim\nmetadata:\n  name: data\n  namespace: prod\n  uid: pvc-uid\n  resourceVersion: \"1\"\n  labels:\n    env: new\n",
			label: func(s *Service) (string, error) {
				o, err := s.clientset.CoreV1().PersistentVolumeClaims("prod").Get(context.Background(), "data", metav1.GetOptions{})
				if err != nil {
					return "", err
				}
				return o.Labels["env"], nil
			},
		},
		{
			name: "ingress",
			kind: "ingress",
			object: &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{
				Name: "web", Namespace: "prod", UID: "ing-uid", ResourceVersion: "1", Labels: withLabel("old"),
			}},
			yaml: "apiVersion: networking.k8s.io/v1\nkind: Ingress\nmetadata:\n  name: web\n  namespace: prod\n  uid: ing-uid\n  resourceVersion: \"1\"\n  labels:\n    env: new\n",
			label: func(s *Service) (string, error) {
				o, err := s.clientset.NetworkingV1().Ingresses("prod").Get(context.Background(), "web", metav1.GetOptions{})
				if err != nil {
					return "", err
				}
				return o.Labels["env"], nil
			},
		},
		{
			name: "hpa",
			kind: "hpa",
			object: &autoscalingv2.HorizontalPodAutoscaler{ObjectMeta: metav1.ObjectMeta{
				Name: "api", Namespace: "prod", UID: "hpa-uid", ResourceVersion: "1", Labels: withLabel("old"),
			}},
			yaml: "apiVersion: autoscaling/v2\nkind: HorizontalPodAutoscaler\nmetadata:\n  name: api\n  namespace: prod\n  uid: hpa-uid\n  resourceVersion: \"1\"\n  labels:\n    env: new\nspec:\n  scaleTargetRef:\n    apiVersion: apps/v1\n    kind: Deployment\n    name: api\n  maxReplicas: 5\n",
			label: func(s *Service) (string, error) {
				o, err := s.clientset.AutoscalingV2().HorizontalPodAutoscalers("prod").Get(context.Background(), "api", metav1.GetOptions{})
				if err != nil {
					return "", err
				}
				return o.Labels["env"], nil
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &Service{clientset: fake.NewSimpleClientset(tc.object)}
			if _, err := svc.ApplyResourceYAML(context.Background(), tc.kind, "prod", objName(tc.kind), tc.yaml); err != nil {
				t.Fatalf("apply returned error: %v", err)
			}
			got, err := tc.label(svc)
			if err != nil {
				t.Fatalf("re-get after apply: %v", err)
			}
			if got != "new" {
				t.Fatalf("label env = %q, want \"new\" (edit not applied)", got)
			}
		})
	}
}

// objName maps a kind to the name used in TestApplyResourceYAMLSupportsNewKinds.
func objName(kind string) string {
	switch kind {
	case "cronjob":
		return "nightly"
	case "pvc":
		return "data"
	case "ingress":
		return "web"
	case "hpa":
		return "api"
	}
	return ""
}

// A human editing a Secret loads unredacted YAML, so a real-valued apply must
// succeed (it was previously disabled outright).
func TestApplyResourceYAMLSecretAppliesRealValues(t *testing.T) {
	svc := &Service{clientset: fake.NewSimpleClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "creds", Namespace: "prod", UID: "sec-uid", ResourceVersion: "1", Labels: map[string]string{"env": "old"}},
		Data:       map[string][]byte{"password": []byte("s3cret")},
	})}
	y := "apiVersion: v1\nkind: Secret\nmetadata:\n  name: creds\n  namespace: prod\n  uid: sec-uid\n  resourceVersion: \"1\"\n  labels:\n    env: new\ntype: Opaque\nstringData:\n  password: rotated\n"
	if _, err := svc.ApplyResourceYAML(context.Background(), "secret", "prod", "creds", y); err != nil {
		t.Fatalf("secret apply with real values should succeed: %v", err)
	}
	got, err := svc.clientset.CoreV1().Secrets("prod").Get(context.Background(), "creds", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("re-get secret: %v", err)
	}
	if got.Labels["env"] != "new" {
		t.Fatalf("label env = %q, want \"new\"", got.Labels["env"])
	}
}

// Submitting the read-only (redacted) YAML must be blocked so the placeholder
// never overwrites real secret values. Covers the data, stringData, and
// annotation carriers of the marker.
func TestApplyResourceYAMLSecretRejectsRedactionPlaceholder(t *testing.T) {
	base := "apiVersion: v1\nkind: Secret\nmetadata:\n  name: creds\n  namespace: prod\n  uid: sec-uid\n  resourceVersion: \"1\"\n"
	cases := map[string]string{
		// base64("<redacted>") == "PHJlZGFjdGVkPg=="
		"data":       base + "data:\n  password: PHJlZGFjdGVkPg==\n",
		"stringData": base + "stringData:\n  password: \"<redacted>\"\n",
		"annotation": "apiVersion: v1\nkind: Secret\nmetadata:\n  name: creds\n  namespace: prod\n  uid: sec-uid\n  resourceVersion: \"1\"\n  annotations:\n    note: \"<redacted>\"\n",
	}
	for name, y := range cases {
		t.Run(name, func(t *testing.T) {
			svc := &Service{clientset: fake.NewSimpleClientset(&corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: "creds", Namespace: "prod", UID: "sec-uid", ResourceVersion: "1"},
				Data:       map[string][]byte{"password": []byte("s3cret")},
			})}
			_, err := svc.ApplyResourceYAML(context.Background(), "secret", "prod", "creds", y)
			if err == nil || !strings.Contains(err.Error(), "placeholder") {
				t.Fatalf("expected redaction-placeholder rejection, got %v", err)
			}
			// The live value must be untouched.
			got, gerr := svc.clientset.CoreV1().Secrets("prod").Get(context.Background(), "creds", metav1.GetOptions{})
			if gerr != nil {
				t.Fatalf("re-get secret: %v", gerr)
			}
			if string(got.Data["password"]) != "s3cret" {
				t.Fatalf("secret value was modified to %q despite rejection", got.Data["password"])
			}
		})
	}
}
