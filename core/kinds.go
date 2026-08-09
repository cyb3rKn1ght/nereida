package core

import "strings"

// ResourceKind is the UI's short identifier for a Kubernetes resource type
// (e.g. "pod", "deployment"). It selects the typed client path in the
// create/edit/logs services.
//
// The frontend passes it as a free-form string, so callers normalize incoming
// values with parseResourceKind before switching on them. It is distinct from
// the canonical Kubernetes Kind strings below (e.g. KindPod "pod" vs the API's
// "Pod"): this is the lowercase shorthand the UI speaks.
type ResourceKind string

const (
	KindPod         ResourceKind = "pod"
	KindDeployment  ResourceKind = "deployment"
	KindStatefulSet ResourceKind = "statefulset"
	KindDaemonSet   ResourceKind = "daemonset"
	KindJob         ResourceKind = "job"
	KindCronJob     ResourceKind = "cronjob"
	KindPVC         ResourceKind = "pvc"
	KindIngress     ResourceKind = "ingress"
	KindHPA         ResourceKind = "hpa"
	KindConfigMap   ResourceKind = "configmap"
	KindSecret      ResourceKind = "secret"
	KindService     ResourceKind = "service"
	KindNode        ResourceKind = "node"
)

// parseResourceKind normalizes a UI kind string (any case, surrounding space)
// into a ResourceKind for switch matching.
func parseResourceKind(kind string) ResourceKind {
	return ResourceKind(strings.ToLower(strings.TrimSpace(kind)))
}

// Canonical Kubernetes apiVersion strings, as they appear in TypeMeta.APIVersion.
const (
	apiVersionCore        = "v1"
	apiVersionApps        = "apps/v1"
	apiVersionBatch       = "batch/v1"
	apiVersionNetworking  = "networking.k8s.io/v1"
	apiVersionAutoscaling = "autoscaling/v2"
)

// Canonical Kubernetes Kind strings, as they appear in TypeMeta.Kind and
// OwnerReference.Kind. Distinct from ResourceKind, which is the UI's lowercase
// shorthand.
const (
	k8sKindPod                   = "Pod"
	k8sKindDeployment            = "Deployment"
	k8sKindReplicaSet            = "ReplicaSet"
	k8sKindStatefulSet           = "StatefulSet"
	k8sKindDaemonSet             = "DaemonSet"
	k8sKindJob                   = "Job"
	k8sKindCronJob               = "CronJob"
	k8sKindConfigMap             = "ConfigMap"
	k8sKindSecret                = "Secret"
	k8sKindService               = "Service"
	k8sKindNode                  = "Node"
	k8sKindIngress               = "Ingress"
	k8sKindPersistentVolumeClaim = "PersistentVolumeClaim"
	k8sKindHPA                   = "HorizontalPodAutoscaler"
)

// ContainerKind labels which container list a PodLogContainer came from.
const (
	containerKindStandard  = "container"
	containerKindInit      = "init"
	containerKindEphemeral = "ephemeral"
)
