package core

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/yaml"
)

// kindSeeds is one live object per registry kind, named "x" in namespace "prod"
// (nodes are cluster-scoped). The completeness test below fails if the registry
// grows a kind without a seed here, so the registry can't outrun its coverage.
func kindSeeds() map[ResourceKind]runtime.Object {
	meta := metav1.ObjectMeta{Name: "x", Namespace: "prod"}
	return map[ResourceKind]runtime.Object{
		KindPod:         &corev1.Pod{ObjectMeta: meta},
		KindDeployment:  &appsv1.Deployment{ObjectMeta: meta},
		KindStatefulSet: &appsv1.StatefulSet{ObjectMeta: meta},
		KindDaemonSet:   &appsv1.DaemonSet{ObjectMeta: meta},
		KindJob:         &batchv1.Job{ObjectMeta: meta},
		KindCronJob:     &batchv1.CronJob{ObjectMeta: meta},
		KindPVC:         &corev1.PersistentVolumeClaim{ObjectMeta: meta},
		KindIngress:     &networkingv1.Ingress{ObjectMeta: meta},
		KindHPA:         &autoscalingv2.HorizontalPodAutoscaler{ObjectMeta: meta},
		KindConfigMap:   &corev1.ConfigMap{ObjectMeta: meta},
		KindService:     &corev1.Service{ObjectMeta: meta},
		KindNode:        &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "x"}},
		KindSecret: &corev1.Secret{
			ObjectMeta: meta,
			Data:       map[string][]byte{"token": []byte("s3cr3t-value")},
		},
	}
}

func gvkServiceFromSeeds(t *testing.T) (*Service, map[ResourceKind]runtime.Object) {
	t.Helper()
	seeds := kindSeeds()
	objs := make([]runtime.Object, 0, len(seeds))
	for _, o := range seeds {
		objs = append(objs, o)
	}
	return testService(objs...), seeds
}

// Every registry entry's YAML getter must serve a manifest that declares the
// same GVK the entry records — i.e. the getter wiring can't drift from the GVK
// the edit guard enforces. Iterating the registry also means a newly added kind
// is exercised automatically.
func TestResourceYAMLServesRegistryGVK(t *testing.T) {
	svc, seeds := gvkServiceFromSeeds(t)
	ctx := context.Background()

	for _, info := range kindRegistry {
		if _, ok := seeds[info.kind]; !ok {
			t.Errorf("registry kind %q has no test seed in kindSeeds() — add one", info.kind)
			continue
		}
		manifest, err := svc.ResourceYAML(ctx, string(info.kind), "prod", "x")
		if err != nil {
			t.Errorf("ResourceYAML(%q): %v", info.kind, err)
			continue
		}
		var tm struct {
			APIVersion string `json:"apiVersion"`
			Kind       string `json:"kind"`
		}
		if err := yaml.Unmarshal([]byte(manifest), &tm); err != nil {
			t.Errorf("ResourceYAML(%q): parse served YAML: %v", info.kind, err)
			continue
		}
		if tm.APIVersion != info.apiVersion || tm.Kind != info.k8sKind {
			t.Errorf("ResourceYAML(%q) served %s/%s, registry declares %s/%s",
				info.kind, tm.APIVersion, tm.Kind, info.apiVersion, info.k8sKind)
		}
	}
}

// The MCP surface routes through ResourceYAML, so a Secret served here must
// stay redacted. See nereida's secret policy and SecretYAMLUnredacted's warning.
func TestResourceYAMLRedactsSecrets(t *testing.T) {
	svc, _ := gvkServiceFromSeeds(t)

	manifest, err := svc.ResourceYAML(context.Background(), "secret", "prod", "x")
	if err != nil {
		t.Fatalf("ResourceYAML(secret): %v", err)
	}
	// Decode the served manifest so the check sees the real value, not its
	// base64 wire form under data:.
	var got corev1.Secret
	if err := yaml.Unmarshal([]byte(manifest), &got); err != nil {
		t.Fatalf("parse served secret: %v", err)
	}
	if v := string(got.Data["token"]); v != secretRedactionMarker {
		t.Fatalf("ResourceYAML(secret) data[token] = %q, want it redacted to %q", v, secretRedactionMarker)
	}
}

func TestResourceYAMLResolvesAliasesAndRejectsUnknown(t *testing.T) {
	svc, _ := gvkServiceFromSeeds(t)
	ctx := context.Background()

	// Canonical, plural, long forms, and surrounding case/space all resolve.
	for _, alias := range []string{"pvc", "pvcs", "persistentvolumeclaim", "persistentvolumeclaims", "  PVC ", "PersistentVolumeClaims"} {
		manifest, err := svc.ResourceYAML(ctx, alias, "prod", "x")
		if err != nil {
			t.Errorf("ResourceYAML(%q): %v", alias, err)
			continue
		}
		if !strings.Contains(manifest, "kind: PersistentVolumeClaim") {
			t.Errorf("ResourceYAML(%q) did not resolve to a PVC:\n%s", alias, manifest)
		}
	}

	if _, err := svc.ResourceYAML(ctx, "widget", "prod", "x"); err == nil {
		t.Fatal("ResourceYAML(widget) must reject an unknown kind")
	}
}

// The two registry indexes must stay in sync with the registry slice: every
// canonical kind and alias resolves to its own entry, with no collisions.
func TestKindRegistryIndexesAreConsistent(t *testing.T) {
	if len(kindByResourceKind) != len(kindRegistry) {
		t.Fatalf("kindByResourceKind has %d entries, registry has %d — duplicate ResourceKind?",
			len(kindByResourceKind), len(kindRegistry))
	}
	seen := map[string]ResourceKind{}
	for _, info := range kindRegistry {
		for _, spelling := range append([]string{string(info.kind)}, info.aliases...) {
			if prev, dup := seen[spelling]; dup {
				t.Errorf("spelling %q maps to both %q and %q", spelling, prev, info.kind)
			}
			seen[spelling] = info.kind
			got, ok := kindByAlias[spelling]
			if !ok || got.kind != info.kind {
				t.Errorf("kindByAlias[%q] = %q (ok=%v), want %q", spelling, got.kind, ok, info.kind)
			}
		}
	}
}

// frontendKindsPath is the frontend's detail/edit/create registry, the single
// source of truth for the kinds the GUI can open a detail/YAML view for.
const frontendKindsPath = "../frontend/src/lib/kinds.js"

// Each kinds.js catalog entry carries a `kind: "<name>"` property. The
// capitalized, unquoted `kind: Pod` lines inside the entries' YAML skeletons
// don't match this lowercase-quoted form, and the leading word boundary keeps
// it from matching a longer property like `someKind:`, so it captures exactly
// the entry kinds regardless of how prettier wraps each object.
var frontendKindRe = regexp.MustCompile(`\bkind:\s*"([a-z]+)"`)

// TestKindRegistryMatchesFrontend locks the one cross-language seam the per-side
// registry tests can't reach: the set of kinds the Go core serves YAML for
// (kindRegistry) must equal the set the frontend's detail/edit/create registry
// (frontend/src/lib/kinds.js) knows how to fetch and render.
//
// Each side is already guarded internally — the GVK/seed/index checks above
// here, and frontend/src/lib/registryConsistency.test.js for the kinds.js <->
// resources.js / App.svelte / OverviewTab seams on its side. But nothing forces
// the two languages into agreement: a kind added to kindRegistry but forgotten
// in kinds.js ships a resource the GUI can't open a detail or YAML view for, and
// a kinds.js entry with no Go getter fails only at call time. kinds.js is the
// sufficient frontend anchor because registryConsistency.test.js already ties it
// to every other frontend layer, so locking Go <-> kinds.js transitively locks
// the Go core to the whole frontend.
//
// The frontend can't be imported from Go, so we read its source and extract the
// kind tokens by regex — the same approach registryConsistency.test.js takes for
// the Svelte components on its side.
func TestKindRegistryMatchesFrontend(t *testing.T) {
	src, err := os.ReadFile(frontendKindsPath)
	if err != nil {
		t.Fatalf("read frontend kind registry %s: %v", frontendKindsPath, err)
	}

	matches := frontendKindRe.FindAllStringSubmatch(string(src), -1)
	if len(matches) == 0 {
		t.Fatalf("no kind entries found in %s — did its format change? update the extraction regex", frontendKindsPath)
	}
	frontend := make(map[string]bool, len(matches))
	for _, m := range matches {
		frontend[m[1]] = true
	}

	backend := make(map[string]bool, len(kindRegistry))
	for _, info := range kindRegistry {
		backend[string(info.kind)] = true
	}

	for kind := range backend {
		if !frontend[kind] {
			t.Errorf("kind %q is in the Go kindRegistry but missing from %s — add a kinds.js entry or the GUI can't render its detail/YAML view", kind, frontendKindsPath)
		}
	}
	for kind := range frontend {
		if !backend[kind] {
			t.Errorf("kind %q is in %s but missing from the Go kindRegistry — its fetchYaml getter has no backend dispatch", kind, frontendKindsPath)
		}
	}
}
