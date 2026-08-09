package core

import (
	"context"
	"fmt"
)

// kindInfo is the single source of truth for the per-kind facts that were
// previously re-enumerated across edit.go's GVK guard and the MCP get_yaml
// switch: the canonical GVK a submitted manifest must declare, the extra kind
// spellings the MCP tools accept, and the getter that serves the live manifest.
//
// The typed-client apply/create switches in edit.go/create.go still carry their
// own per-kind case, because Go generics can't dispatch a typed client off a
// runtime kind — but their accepted set is validated against this registry's
// GVK, so the two can't silently drift.
type kindInfo struct {
	kind       ResourceKind
	apiVersion string // TypeMeta.APIVersion, e.g. "apps/v1"
	k8sKind    string // TypeMeta.Kind, e.g. "Deployment"
	// aliases are the extra spellings (plurals, long forms) the MCP tools accept
	// for this kind. The canonical ResourceKind string is always accepted too.
	aliases []string
	// yaml serves the kind's live manifest as YAML. On the LLM-reachable surface
	// (the MCP server, via ResourceYAML) this is always the *redacted* getter for
	// Secrets — never SecretYAMLUnredacted. See nereida's secret policy.
	yaml func(s *Service, ctx context.Context, namespace, name string) (string, error)
}

// kindRegistry lists every kind the YAML editor's GVK guard and the MCP
// get_yaml tool understand. Adding a kind here wires up both at once.
var kindRegistry = []kindInfo{
	{kind: KindPod, apiVersion: apiVersionCore, k8sKind: k8sKindPod, aliases: []string{"pods"},
		yaml: func(s *Service, ctx context.Context, ns, name string) (string, error) { return s.PodYAML(ctx, ns, name) }},
	{kind: KindDeployment, apiVersion: apiVersionApps, k8sKind: k8sKindDeployment, aliases: []string{"deployments"},
		yaml: func(s *Service, ctx context.Context, ns, name string) (string, error) { return s.DeploymentYAML(ctx, ns, name) }},
	{kind: KindStatefulSet, apiVersion: apiVersionApps, k8sKind: k8sKindStatefulSet, aliases: []string{"statefulsets"},
		yaml: func(s *Service, ctx context.Context, ns, name string) (string, error) { return s.StatefulSetYAML(ctx, ns, name) }},
	{kind: KindDaemonSet, apiVersion: apiVersionApps, k8sKind: k8sKindDaemonSet, aliases: []string{"daemonsets"},
		yaml: func(s *Service, ctx context.Context, ns, name string) (string, error) { return s.DaemonSetYAML(ctx, ns, name) }},
	{kind: KindJob, apiVersion: apiVersionBatch, k8sKind: k8sKindJob, aliases: []string{"jobs"},
		yaml: func(s *Service, ctx context.Context, ns, name string) (string, error) { return s.JobYAML(ctx, ns, name) }},
	{kind: KindCronJob, apiVersion: apiVersionBatch, k8sKind: k8sKindCronJob, aliases: []string{"cronjobs"},
		yaml: func(s *Service, ctx context.Context, ns, name string) (string, error) { return s.CronJobYAML(ctx, ns, name) }},
	{kind: KindPVC, apiVersion: apiVersionCore, k8sKind: k8sKindPersistentVolumeClaim, aliases: []string{"pvcs", "persistentvolumeclaim", "persistentvolumeclaims"},
		yaml: func(s *Service, ctx context.Context, ns, name string) (string, error) { return s.PVCYAML(ctx, ns, name) }},
	{kind: KindIngress, apiVersion: apiVersionNetworking, k8sKind: k8sKindIngress, aliases: []string{"ingresses"},
		yaml: func(s *Service, ctx context.Context, ns, name string) (string, error) { return s.IngressYAML(ctx, ns, name) }},
	{kind: KindHPA, apiVersion: apiVersionAutoscaling, k8sKind: k8sKindHPA, aliases: []string{"hpas", "horizontalpodautoscaler", "horizontalpodautoscalers"},
		yaml: func(s *Service, ctx context.Context, ns, name string) (string, error) { return s.HPAYAML(ctx, ns, name) }},
	{kind: KindConfigMap, apiVersion: apiVersionCore, k8sKind: k8sKindConfigMap, aliases: []string{"configmaps"},
		yaml: func(s *Service, ctx context.Context, ns, name string) (string, error) { return s.ConfigMapYAML(ctx, ns, name) }},
	{kind: KindSecret, apiVersion: apiVersionCore, k8sKind: k8sKindSecret, aliases: []string{"secrets"},
		// Redacted on purpose: the MCP surface must never serve secret values.
		yaml: func(s *Service, ctx context.Context, ns, name string) (string, error) { return s.SecretYAML(ctx, ns, name) }},
	{kind: KindService, apiVersion: apiVersionCore, k8sKind: k8sKindService, aliases: []string{"services"},
		yaml: func(s *Service, ctx context.Context, ns, name string) (string, error) { return s.ServiceYAML(ctx, ns, name) }},
	{kind: KindNode, apiVersion: apiVersionCore, k8sKind: k8sKindNode, aliases: []string{"nodes"},
		// Nodes are cluster-scoped: the namespace is ignored.
		yaml: func(s *Service, ctx context.Context, _ string, name string) (string, error) { return s.NodeYAML(ctx, name) }},
}

// kindByResourceKind indexes the registry by canonical ResourceKind; kindByAlias
// indexes it by every accepted spelling (canonical + aliases), all lowercase, for
// the MCP tools' free-form kind argument.
var (
	kindByResourceKind = func() map[ResourceKind]kindInfo {
		m := make(map[ResourceKind]kindInfo, len(kindRegistry))
		for _, info := range kindRegistry {
			m[info.kind] = info
		}
		return m
	}()
	kindByAlias = func() map[string]kindInfo {
		m := make(map[string]kindInfo, len(kindRegistry)*2)
		for _, info := range kindRegistry {
			m[string(info.kind)] = info
			for _, a := range info.aliases {
				m[a] = info
			}
		}
		return m
	}()
)

// ResourceYAML serves the live manifest of (kind, namespace, name) as YAML.
//
// kind accepts the canonical short form plus the plural/long aliases in the
// registry. Secret values are redacted — this is the getter the LLM-reachable
// MCP get_yaml tool dispatches through, so it must never expose them. Returns an
// error for an unknown kind.
func (s *Service) ResourceYAML(ctx context.Context, kind, namespace, name string) (string, error) {
	info, ok := kindByAlias[string(parseResourceKind(kind))]
	if !ok {
		return "", fmt.Errorf("unsupported kind %q", kind)
	}
	return info.yaml(s, ctx, namespace, name)
}
