package core

import (
	"context"
	"errors"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"
)

// CreateResourceYAML is the create counterpart of ApplyResourceYAML in edit.go:
// it submits a brand-new manifest instead of updating a served one.
//
// It returns the created object's name (the server fills it in when the
// manifest uses metadata.generateName).
//
// kind selects the typed client; namespace is the UI's active namespace and
// fills in metadata.namespace when the manifest leaves it blank.
func (s *Service) CreateResourceYAML(ctx context.Context, kind, namespace, yamlText string) (string, error) {
	var submitted map[string]any
	if err := yaml.Unmarshal([]byte(yamlText), &submitted); err != nil {
		return "", fmt.Errorf("parse YAML: %w", err)
	}
	if err := validateSubmittedGVK(kind, submitted); err != nil {
		return "", err
	}
	// The mirror image of validateEditGuards: server-assigned identity on a
	// create means the manifest was copied from a live object.
	if err := validateCreateGuards(submitted); err != nil {
		return "", err
	}

	var created metav1.Object
	var err error
	switch parseResourceKind(kind) {
	// Secrets are creatable: a brand-new value has nothing to redact.
	case KindSecret:
		created, err = createManifest(ctx, s.clientset.CoreV1().Secrets, yamlText, namespace)
	case KindPod:
		created, err = createManifest(ctx, s.clientset.CoreV1().Pods, yamlText, namespace)
	case KindDeployment:
		created, err = createManifest(ctx, s.clientset.AppsV1().Deployments, yamlText, namespace)
	case KindStatefulSet:
		created, err = createManifest(ctx, s.clientset.AppsV1().StatefulSets, yamlText, namespace)
	case KindDaemonSet:
		created, err = createManifest(ctx, s.clientset.AppsV1().DaemonSets, yamlText, namespace)
	case KindJob:
		created, err = createManifest(ctx, s.clientset.BatchV1().Jobs, yamlText, namespace)
	case KindCronJob:
		created, err = createManifest(ctx, s.clientset.BatchV1().CronJobs, yamlText, namespace)
	case KindPVC:
		created, err = createManifest(ctx, s.clientset.CoreV1().PersistentVolumeClaims, yamlText, namespace)
	case KindIngress:
		created, err = createManifest(ctx, s.clientset.NetworkingV1().Ingresses, yamlText, namespace)
	case KindHPA:
		created, err = createManifest(ctx, s.clientset.AutoscalingV2().HorizontalPodAutoscalers, yamlText, namespace)
	case KindService:
		created, err = createManifest(ctx, s.clientset.CoreV1().Services, yamlText, namespace)
	case KindConfigMap:
		created, err = createManifest(ctx, s.clientset.CoreV1().ConfigMaps, yamlText, namespace)
	default:
		return "", fmt.Errorf("creating kind %q is not supported", kind)
	}
	if err != nil {
		return "", err
	}
	return created.GetName(), nil
}

// namespacedCreator is the Create half of a typed namespaced client — the value
// an accessor like s.clientset.AppsV1().Deployments returns for a namespace.
type namespacedCreator[PT any] interface {
	Create(context.Context, PT, metav1.CreateOptions) (PT, error)
}

// createManifest is the shared body of CreateResourceYAML's per-kind cases:
// decode the new manifest into a fresh T, resolve its target namespace, and
// Create it through the typed client. decodeNewManifest may fill the namespace
// in from the dialog, so the client is selected on the resolved obj namespace
// rather than the raw argument.
func createManifest[T any, PT interface {
	*T
	metav1.Object
}, C namespacedCreator[PT]](ctx context.Context, clientFor func(string) C, yamlText, namespace string) (PT, error) {
	obj := PT(new(T))
	if err := decodeNewManifest(yamlText, obj, namespace); err != nil {
		return nil, err
	}
	return clientFor(obj.GetNamespace()).Create(ctx, obj, metav1.CreateOptions{})
}

// validateCreateGuards rejects a manifest that carries server-assigned identity.
func validateCreateGuards(submitted map[string]any) error {
	present := func(v any) bool {
		if s, ok := v.(string); ok {
			return s != ""
		}
		return v != nil
	}
	md, _ := submitted["metadata"].(map[string]any)
	if present(md["resourceVersion"]) || present(md["uid"]) {
		return errors.New("manifest carries metadata.resourceVersion or metadata.uid — it looks copied from a live object; remove server-assigned metadata before creating")
	}
	return nil
}

func decodeNewManifest(yamlText string, obj metav1.Object, namespace string) error {
	if err := yaml.Unmarshal([]byte(yamlText), obj); err != nil {
		return fmt.Errorf("parse YAML: %w", err)
	}
	if obj.GetName() == "" && obj.GetGenerateName() == "" {
		return errors.New("manifest must set metadata.name (or metadata.generateName)")
	}
	// An explicit namespace that disagrees with the dialog's target is a
	// mistake on one side or the other — don't guess which.
	if namespace != "" && obj.GetNamespace() != "" && obj.GetNamespace() != namespace {
		return fmt.Errorf("metadata.namespace %q does not match the selected namespace %q", obj.GetNamespace(), namespace)
	}
	if obj.GetNamespace() == "" {
		obj.SetNamespace(namespace)
	}
	if obj.GetNamespace() == "" {
		return errors.New("no target namespace: select one or set metadata.namespace")
	}
	return nil
}
