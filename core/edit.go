package core

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"
)

// serverManagedPaths are dot-paths the API server owns and rewrites on every write.
var serverManagedPaths = map[string]bool{
	"apiVersion":               true,
	"kind":                     true,
	"metadata.resourceVersion": true,
	"metadata.generation":      true,
	"metadata.managedFields":   true,
	"status":                   true,
}

// ApplyResourceYAML is the write half of the per-kind *YAML getters in describe.go.
//
// It returns the dot-paths of fields the submission set but the server did not honor.
//
// kind selects the typed client; name/namespace are the identity the UI opened the editor on.
func (s *Service) ApplyResourceYAML(ctx context.Context, kind, namespace, name, yamlText string) ([]string, error) {
	// Parse the submission once as a free-form tree for the post-apply diff.
	var submitted map[string]any
	if err := yaml.Unmarshal([]byte(yamlText), &submitted); err != nil {
		return nil, fmt.Errorf("parse YAML: %w", err)
	}
	// The `kind` argument picks the typed client.
	if err := validateSubmittedGVK(kind, submitted); err != nil {
		return nil, err
	}
	// The served YAML carries the object's resourceVersion and uid (identity).
	if err := validateEditGuards(submitted); err != nil {
		return nil, err
	}

	var updated any
	var err error
	switch parseResourceKind(kind) {
	case KindSecret:
		updated, err = s.applySecretManifest(ctx, yamlText, namespace, name)
	case KindNode:
		updated, err = s.applyNodeManifest(ctx, yamlText, name)
	case KindPod:
		updated, err = applyManifest(ctx, s.clientset.CoreV1().Pods, yamlText, namespace, name)
	case KindDeployment:
		updated, err = applyManifest(ctx, s.clientset.AppsV1().Deployments, yamlText, namespace, name)
	case KindStatefulSet:
		updated, err = applyManifest(ctx, s.clientset.AppsV1().StatefulSets, yamlText, namespace, name)
	case KindDaemonSet:
		updated, err = applyManifest(ctx, s.clientset.AppsV1().DaemonSets, yamlText, namespace, name)
	case KindConfigMap:
		updated, err = applyManifest(ctx, s.clientset.CoreV1().ConfigMaps, yamlText, namespace, name)
	case KindJob:
		updated, err = applyManifest(ctx, s.clientset.BatchV1().Jobs, yamlText, namespace, name)
	case KindCronJob:
		updated, err = applyManifest(ctx, s.clientset.BatchV1().CronJobs, yamlText, namespace, name)
	case KindPVC:
		updated, err = applyManifest(ctx, s.clientset.CoreV1().PersistentVolumeClaims, yamlText, namespace, name)
	case KindIngress:
		updated, err = applyManifest(ctx, s.clientset.NetworkingV1().Ingresses, yamlText, namespace, name)
	case KindHPA:
		updated, err = applyManifest(ctx, s.clientset.AutoscalingV2().HorizontalPodAutoscalers, yamlText, namespace, name)
	case KindService:
		updated, err = applyManifest(ctx, s.clientset.CoreV1().Services, yamlText, namespace, name)
	default:
		return nil, fmt.Errorf("editing kind %q is not supported", kind)
	}
	if err != nil {
		return nil, err
	}

	// Re-marshal the server's returned object into the same free-form shape.
	result, err := toTree(updated)
	if err != nil {
		return nil, err
	}
	return ignoredPaths(submitted, result), nil
}

// namespacedUpdater is the Update half of a typed namespaced client — the value
// an accessor like s.clientset.AppsV1().Deployments returns for a namespace.
type namespacedUpdater[PT any] interface {
	Update(context.Context, PT, metav1.UpdateOptions) (PT, error)
}

// applyManifest is the shared body of ApplyResourceYAML's per-kind cases for
// namespaced, normally-editable kinds: decode the manifest into a fresh T,
// verify its identity against name/namespace, and Update it through the typed
// client clientFor selects. Each case contributes only the object type and the
// clientset accessor (e.g. s.clientset.AppsV1().Deployments).
func applyManifest[T any, PT interface {
	*T
	metav1.Object
}, C namespacedUpdater[PT]](ctx context.Context, clientFor func(string) C, yamlText, namespace, name string) (PT, error) {
	obj := PT(new(T))
	if err := decodeManifest(yamlText, obj, namespace, name); err != nil {
		return nil, err
	}
	return clientFor(namespace).Update(ctx, obj, metav1.UpdateOptions{})
}

// applySecretManifest is ApplyResourceYAML's Secret case. The editor loads
// unredacted YAML so real values are in hand; this additionally rejects a
// manifest still carrying the redaction placeholder, which would clobber data
// if the read-only (redacted) YAML were submitted instead.
func (s *Service) applySecretManifest(ctx context.Context, yamlText, namespace, name string) (*corev1.Secret, error) {
	var obj corev1.Secret
	if err := decodeManifest(yamlText, &obj, namespace, name); err != nil {
		return nil, err
	}
	if err := rejectRedactedSecret(&obj); err != nil {
		return nil, err
	}
	return s.clientset.CoreV1().Secrets(namespace).Update(ctx, &obj, metav1.UpdateOptions{})
}

// applyNodeManifest is ApplyResourceYAML's Node case: nodes are cluster-scoped,
// so the client takes no namespace and the identity check uses "".
func (s *Service) applyNodeManifest(ctx context.Context, yamlText, name string) (*corev1.Node, error) {
	var obj corev1.Node
	if err := decodeManifest(yamlText, &obj, "", name); err != nil {
		return nil, err
	}
	return s.clientset.CoreV1().Nodes().Update(ctx, &obj, metav1.UpdateOptions{})
}

// secretRedactionMarker is the placeholder SecretYAML substitutes for every
// value. It must never be written back to the cluster.
const secretRedactionMarker = "<redacted>"

// rejectRedactedSecret blocks an apply that still carries the redaction
// placeholder, which would happen if the read-only (redacted) YAML were
// submitted instead of the unredacted manifest the editor loads for humans.
func rejectRedactedSecret(sec *corev1.Secret) error {
	for k, v := range sec.Data {
		if string(v) == secretRedactionMarker {
			return fmt.Errorf("secret value for key %q is still the %q placeholder — re-open the editor to load real values before applying", k, secretRedactionMarker)
		}
	}
	for k, v := range sec.StringData {
		if v == secretRedactionMarker {
			return fmt.Errorf("secret value for key %q is still the %q placeholder — re-open the editor to load real values before applying", k, secretRedactionMarker)
		}
	}
	for k, v := range sec.Annotations {
		if v == secretRedactionMarker {
			return fmt.Errorf("annotation %q is still the %q placeholder — re-open the editor to load real values before applying", k, secretRedactionMarker)
		}
	}
	return nil
}

// validateSubmittedGVK enforces the edited resource's GVK against the kind
// registry (registry.go) — the single source of truth shared with the MCP
// get_yaml tool. Kinds outside the registry are not GVK-guarded here; the
// per-kind apply/create switches below decide which kinds they actually accept.
func validateSubmittedGVK(kind string, submitted map[string]any) error {
	want, ok := kindByResourceKind[parseResourceKind(kind)]
	if !ok {
		return nil
	}
	apiVersion, _ := submitted["apiVersion"].(string)
	gotKind, _ := submitted["kind"].(string)
	if apiVersion == "" || gotKind == "" {
		return fmt.Errorf("manifest must declare apiVersion and kind (expected %s / %s)", want.apiVersion, want.k8sKind)
	}
	if apiVersion != want.apiVersion || gotKind != want.k8sKind {
		return fmt.Errorf("manifest declares %s/%s but this editor applies %s/%s — changing apiVersion or kind is not supported",
			apiVersion, gotKind, want.apiVersion, want.k8sKind)
	}
	return nil
}

// validateEditGuards rejects a manifest whose metadata.resourceVersion or metadata.uid is missing.
func validateEditGuards(submitted map[string]any) error {
	// An unquoted numeric resourceVersion parses as a number, not a string.
	present := func(v any) bool {
		if s, ok := v.(string); ok {
			return s != ""
		}
		return v != nil
	}
	md, _ := submitted["metadata"].(map[string]any)
	if !present(md["resourceVersion"]) || !present(md["uid"]) {
		return errors.New("manifest must keep metadata.resourceVersion and metadata.uid from the served YAML — they let the server reject an edit made against a stale or replaced object; re-open the editor and re-apply")
	}
	return nil
}

func decodeManifest(yamlText string, obj metav1.Object, namespace, name string) error {
	if err := yaml.Unmarshal([]byte(yamlText), obj); err != nil {
		return fmt.Errorf("parse YAML: %w", err)
	}
	if obj.GetName() != name {
		return fmt.Errorf("metadata.name %q does not match %q — renaming is not supported", obj.GetName(), name)
	}
	// Namespaced kinds: a different explicit namespace would move the object.
	if namespace != "" && obj.GetNamespace() != "" && obj.GetNamespace() != namespace {
		return fmt.Errorf("metadata.namespace %q does not match %q — moving namespaces is not supported", obj.GetNamespace(), namespace)
	}
	// A blank namespace in the manifest is allowed.
	if namespace != "" && obj.GetNamespace() == "" {
		obj.SetNamespace(namespace)
	}
	return nil
}

func toTree(obj any) (map[string]any, error) {
	b, err := yaml.Marshal(obj)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := yaml.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// ignoredPaths returns edits the server dropped.
func ignoredPaths(submitted, result map[string]any) []string {
	var out []string
	var walk func(prefix string, sub, res any)
	walk = func(prefix string, sub, res any) {
		if serverManagedPaths[prefix] {
			return
		}
		switch s := sub.(type) {
		case map[string]any:
			rm, _ := res.(map[string]any)
			for k, v := range s {
				child := k
				if prefix != "" {
					child = prefix + "." + k
				}
				var rv any
				if rm != nil {
					rv = rm[k]
				}
				walk(child, v, rv)
			}
		case []any:
			rs, _ := res.([]any)
			for i, v := range s {
				var rv any
				if i < len(rs) {
					rv = rs[i]
				}
				walk(fmt.Sprintf("%s[%d]", prefix, i), v, rv)
			}
		default:
			if !reflect.DeepEqual(sub, res) {
				out = append(out, prefix)
			}
		}
	}
	walk("", submitted, result)
	sort.Strings(out)
	return out
}
