package core

import (
	"context"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// The kind argument selects the typed client, and the manifest must agree.
func TestCreateResourceYAMLValidatesGVK(t *testing.T) {
	svc := testService()
	bad := map[string]string{
		"wrong kind":          "apiVersion: v1\nkind: Secret\nmetadata:\n  name: cfg\n  namespace: prod\n",
		"wrong group/version": "apiVersion: v2\nkind: ConfigMap\nmetadata:\n  name: cfg\n  namespace: prod\n",
		"missing type meta":   "metadata:\n  name: cfg\n  namespace: prod\n",
		"kind case":           "apiVersion: v1\nkind: configmap\nmetadata:\n  name: cfg\n  namespace: prod\n",
	}
	for name, y := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := svc.CreateResourceYAML(context.Background(), "configmap", "prod", y); err == nil {
				t.Error("expected GVK validation error, got nil")
			}
		})
	}
}

// A create manifest must not carry server-assigned identity.
func TestCreateResourceYAMLRejectsServerAssignedMetadata(t *testing.T) {
	svc := testService()
	cases := map[string]string{
		"resourceVersion": "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n  namespace: prod\n  resourceVersion: \"1\"\n",
		"uid":             "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n  namespace: prod\n  uid: cfg-uid\n",
	}
	for name, y := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := svc.CreateResourceYAML(context.Background(), "configmap", "prod", y)
			if err == nil || !strings.Contains(err.Error(), "copied from a live object") {
				t.Errorf("expected a server-assigned-metadata guard error, got %v", err)
			}
		})
	}
}

func TestCreateResourceYAMLRequiresName(t *testing.T) {
	svc := testService()
	y := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  namespace: prod\n"
	if _, err := svc.CreateResourceYAML(context.Background(), "configmap", "prod", y); err == nil ||
		!strings.Contains(err.Error(), "metadata.name") {
		t.Errorf("expected a missing-name error, got %v", err)
	}
}

func TestCreateResourceYAMLNamespaceResolution(t *testing.T) {
	t.Run("conflict rejected", func(t *testing.T) {
		svc := testService()
		y := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n  namespace: staging\n"
		if _, err := svc.CreateResourceYAML(context.Background(), "configmap", "prod", y); err == nil ||
			!strings.Contains(err.Error(), "does not match") {
			t.Errorf("expected a namespace conflict error, got %v", err)
		}
	})
	t.Run("blank manifest namespace takes the selected one", func(t *testing.T) {
		svc := testService()
		y := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\ndata:\n  k: v\n"
		if _, err := svc.CreateResourceYAML(context.Background(), "configmap", "prod", y); err != nil {
			t.Fatalf("create: %v", err)
		}
		got, err := svc.clientset.CoreV1().ConfigMaps("prod").Get(context.Background(), "cfg", metav1.GetOptions{})
		if err != nil {
			t.Fatalf("created object not found in selected namespace: %v", err)
		}
		if got.Data["k"] != "v" {
			t.Errorf("created object lost data: %+v", got.Data)
		}
	})
	t.Run("no namespace anywhere rejected", func(t *testing.T) {
		svc := testService()
		y := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n"
		if _, err := svc.CreateResourceYAML(context.Background(), "configmap", "", y); err == nil ||
			!strings.Contains(err.Error(), "namespace") {
			t.Errorf("expected a no-namespace error, got %v", err)
		}
	})
}

// Each supported kind round-trips through its typed client.
func TestCreateResourceYAMLSupportedKinds(t *testing.T) {
	//nolint:gosec // fixture manifests; the "secret" entry holds a dummy token, not a real credential
	manifests := map[string]string{
		"pod": "apiVersion: v1\nkind: Pod\nmetadata:\n  name: web\nspec:\n  containers:\n  - name: web\n    image: nginx\n",
		"deployment": "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: api\nspec:\n  selector:\n    matchLabels:\n      app: api\n  template:\n    metadata:\n      labels:\n        app: api\n    spec:\n      containers:\n      - name: api\n        image: api:1\n",
		"statefulset": "apiVersion: apps/v1\nkind: StatefulSet\nmetadata:\n  name: db\nspec:\n  selector:\n    matchLabels:\n      app: db\n  serviceName: db\n  template:\n    metadata:\n      labels:\n        app: db\n    spec:\n      containers:\n      - name: db\n        image: db:1\n",
		"daemonset": "apiVersion: apps/v1\nkind: DaemonSet\nmetadata:\n  name: agent\nspec:\n  selector:\n    matchLabels:\n      app: agent\n  template:\n    metadata:\n      labels:\n        app: agent\n    spec:\n      containers:\n      - name: agent\n        image: agent:1\n",
		"job": "apiVersion: batch/v1\nkind: Job\nmetadata:\n  name: backfill\nspec:\n  template:\n    spec:\n      restartPolicy: Never\n      containers:\n      - name: backfill\n        image: backfill:1\n",
		"cronjob": "apiVersion: batch/v1\nkind: CronJob\nmetadata:\n  name: nightly\nspec:\n  schedule: \"0 2 * * *\"\n  jobTemplate:\n    spec:\n      template:\n        spec:\n          restartPolicy: Never\n          containers:\n          - name: nightly\n            image: nightly:1\n",
		"pvc": "apiVersion: v1\nkind: PersistentVolumeClaim\nmetadata:\n  name: data\nspec:\n  accessModes: [ReadWriteOnce]\n  resources:\n    requests:\n      storage: 1Gi\n",
		"ingress": "apiVersion: networking.k8s.io/v1\nkind: Ingress\nmetadata:\n  name: web\nspec:\n  rules:\n  - host: example.com\n",
		"hpa": "apiVersion: autoscaling/v2\nkind: HorizontalPodAutoscaler\nmetadata:\n  name: api\nspec:\n  maxReplicas: 5\n  scaleTargetRef:\n    apiVersion: apps/v1\n    kind: Deployment\n    name: api\n",
		"service": "apiVersion: v1\nkind: Service\nmetadata:\n  name: api\nspec:\n  ports:\n  - port: 80\n",
		"configmap": "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\ndata:\n  k: v\n",
		"secret": "apiVersion: v1\nkind: Secret\nmetadata:\n  name: creds\ntype: Opaque\nstringData:\n  token: hunter2\n",
	}
	for kind, y := range manifests {
		t.Run(kind, func(t *testing.T) {
			svc := testService()
			name, err := svc.CreateResourceYAML(context.Background(), kind, "prod", y)
			if err != nil {
				t.Fatalf("create %s: %v", kind, err)
			}
			if name == "" {
				t.Error("expected the created object's name, got empty string")
			}
		})
	}
}

// Secrets are creatable even though editing and unredacted listing stay off.
func TestCreateResourceYAMLSecretKeepsValues(t *testing.T) {
	svc := testService()
	y := "apiVersion: v1\nkind: Secret\nmetadata:\n  name: creds\ntype: Opaque\nstringData:\n  token: hunter2\n"
	if _, err := svc.CreateResourceYAML(context.Background(), "secret", "prod", y); err != nil {
		t.Fatalf("create secret: %v", err)
	}
	got, err := svc.clientset.CoreV1().Secrets("prod").Get(context.Background(), "creds", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("created secret not found: %v", err)
	}
	// The fake clientset stores stringData as submitted (a real API server
	// folds it into data); either location must carry the value through.
	if got.StringData["token"] != "hunter2" && string(got.Data["token"]) != "hunter2" {
		t.Errorf("secret lost its value: stringData=%v data=%v", got.StringData, got.Data)
	}
}

func TestCreateResourceYAMLUnsupportedKinds(t *testing.T) {
	svc := testService()
	for kind, y := range map[string]string{
		"node":  "apiVersion: v1\nkind: Node\nmetadata:\n  name: n1\n",
		"event": "apiVersion: v1\nkind: Event\nmetadata:\n  name: e\n  namespace: prod\n",
	} {
		t.Run(kind, func(t *testing.T) {
			if _, err := svc.CreateResourceYAML(context.Background(), kind, "prod", y); err == nil ||
				!strings.Contains(err.Error(), "not supported") {
				t.Errorf("expected an unsupported-kind error, got %v", err)
			}
		})
	}
}
