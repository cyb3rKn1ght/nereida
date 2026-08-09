package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"nereida/core"
	"nereida/internal/awslogin"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App exposes the Kubernetes core to the Wails frontend.
//
// Other front ends can reuse core.Fleet.
type App struct {
	ctx context.Context

	fleet *core.Fleet

	// sessions tracks the in-flight log/exec streams (see app_streams.go).
	mu       sync.Mutex
	sessions map[string]*session

	// assistant holds the lazily-created in-app AI assistant.
	assistant assistantState

	// awsLogins tracks in-flight and completed Keycloak sign-ins (see app_aws.go).
	awsLogins *awslogin.Manager

	emitEvent func(event, data string)
}

func NewApp() *App {
	a := &App{sessions: make(map[string]*session), awsLogins: awslogin.NewManager()}
	a.emitEvent = func(event, data string) { wruntime.EventsEmit(a.ctx, event, data) }
	return a
}

const requestTimeout = 15 * time.Second

func (a *App) requestContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(a.ctx, requestTimeout)
}

// requireFleet guards every bound method against an uninitialised client.
func (a *App) requireFleet() (*core.Fleet, error) {
	if a.fleet == nil {
		return nil, errors.New("kubernetes client not initialised")
	}
	return a.fleet, nil
}

func (a *App) clusterService(contextName string) (*core.Service, error) {
	fleet, err := a.requireFleet()
	if err != nil {
		return nil, err
	}
	return fleet.Service(contextName)
}

// onFleet is the shared spine of every read method: it guards against an
// uninitialised client, then runs fn against the multi-cluster aggregator under
// a request-scoped context.
func onFleet[T any](a *App, fn func(context.Context, *core.Fleet) (T, error)) (T, error) {
	var zero T
	fleet, err := a.requireFleet()
	if err != nil {
		return zero, err
	}
	ctx, cancel := a.requestContext()
	defer cancel()
	return fn(ctx, fleet)
}

// onService is the shared spine of every value-returning action method: it
// resolves the per-context client, then runs fn under a request-scoped context.
func onService[T any](a *App, contextName string, fn func(context.Context, *core.Service) (T, error)) (T, error) {
	var zero T
	svc, err := a.clusterService(contextName)
	if err != nil {
		return zero, err
	}
	ctx, cancel := a.requestContext()
	defer cancel()
	return fn(ctx, svc)
}

// onServiceErr is onService for the action methods that return only an error.
func onServiceErr(a *App, contextName string, fn func(context.Context, *core.Service) error) error {
	_, err := onService(a, contextName, func(ctx context.Context, svc *core.Service) (struct{}, error) {
		return struct{}{}, fn(ctx, svc)
	})
	return err
}

// startup runs once the Wails runtime is ready.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	// Open maximised (fills the screen) as a normal desktop window.
	wruntime.WindowMaximise(ctx)
	useWindowedZoom()
	a.fleet = core.NewFleet()
}

// Read methods merge results across selected contexts.

// GetPods lists pods across the given contexts, merged and tagged by cluster.
func (a *App) GetPods(contexts []string, namespace string) (core.PodsResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.PodsResult, error) {
		return fleet.Pods(ctx, contexts, namespace), nil
	})
}

func (a *App) GetDeployments(contexts []string, namespace string) (core.DeploymentsResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.DeploymentsResult, error) {
		return fleet.Deployments(ctx, contexts, namespace), nil
	})
}

func (a *App) GetStatefulSets(contexts []string, namespace string) (core.StatefulSetsResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.StatefulSetsResult, error) {
		return fleet.StatefulSets(ctx, contexts, namespace), nil
	})
}

func (a *App) GetDaemonSets(contexts []string, namespace string) (core.DaemonSetsResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.DaemonSetsResult, error) {
		return fleet.DaemonSets(ctx, contexts, namespace), nil
	})
}

func (a *App) GetJobs(contexts []string, namespace string) (core.JobsResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.JobsResult, error) {
		return fleet.Jobs(ctx, contexts, namespace), nil
	})
}

func (a *App) GetCronJobs(contexts []string, namespace string) (core.CronJobsResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.CronJobsResult, error) {
		return fleet.CronJobs(ctx, contexts, namespace), nil
	})
}

func (a *App) GetPersistentVolumeClaims(contexts []string, namespace string) (core.PVCsResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.PVCsResult, error) {
		return fleet.PersistentVolumeClaims(ctx, contexts, namespace), nil
	})
}

func (a *App) GetIngresses(contexts []string, namespace string) (core.IngressesResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.IngressesResult, error) {
		return fleet.Ingresses(ctx, contexts, namespace), nil
	})
}

func (a *App) GetHorizontalPodAutoscalers(contexts []string, namespace string) (core.HPAsResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.HPAsResult, error) {
		return fleet.HorizontalPodAutoscalers(ctx, contexts, namespace), nil
	})
}

// GetSecrets lists Secrets (metadata + key counts only) across the given contexts.
func (a *App) GetSecrets(contexts []string, namespace string) (core.SecretsResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.SecretsResult, error) {
		return fleet.Secrets(ctx, contexts, namespace), nil
	})
}

func (a *App) GetServices(contexts []string, namespace string) (core.ServicesResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.ServicesResult, error) {
		return fleet.Services(ctx, contexts, namespace), nil
	})
}

func (a *App) GetConfigMaps(contexts []string, namespace string) (core.ConfigMapsResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.ConfigMapsResult, error) {
		return fleet.ConfigMaps(ctx, contexts, namespace), nil
	})
}

// GetEventFeed returns the events feed across the given contexts ("" = all ns).
func (a *App) GetEventFeed(contexts []string, namespace string) (core.EventsResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.EventsResult, error) {
		return fleet.EventFeed(ctx, contexts, namespace), nil
	})
}

func (a *App) GetNodes(contexts []string) (core.NodesResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.NodesResult, error) {
		return fleet.Nodes(ctx, contexts), nil
	})
}

func (a *App) GetPodMetrics(contexts []string, namespace string) (core.PodMetricsResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.PodMetricsResult, error) {
		return fleet.PodMetrics(ctx, contexts, namespace), nil
	})
}

func (a *App) GetNodeMetrics(contexts []string) (core.NodeMetricsResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.NodeMetricsResult, error) {
		return fleet.NodeMetrics(ctx, contexts), nil
	})
}

func (a *App) GetNamespaces(contexts []string) (core.NamespacesResult, error) {
	return onFleet(a, func(ctx context.Context, fleet *core.Fleet) (core.NamespacesResult, error) {
		names, errs := fleet.Namespaces(ctx, contexts)
		return core.NamespacesResult{Items: names, Errors: errs}, nil
	})
}

// Context methods manage kubeconfig selections.

// GetContexts lists kubeconfig contexts plus any AWS-discovered clusters
// connected via AWSConnectKeycloakClusters, for the multi-select picker.
func (a *App) GetContexts() ([]core.ContextInfo, error) {
	contexts, err := core.KubeContexts()
	if err != nil {
		return nil, err
	}
	if a.fleet != nil {
		contexts = append(contexts, a.fleet.RegisteredContexts()...)
	}
	return contexts, nil
}

func (a *App) GetDefaultNamespace(contextName string) (string, error) {
	contexts, err := core.KubeContexts()
	if err != nil {
		return "", err
	}
	for _, c := range contexts {
		if c.Name == contextName {
			return c.Namespace, nil
		}
	}
	return "", nil
}

// DisconnectContexts drops the cached clients for contexts the user just deselected.
func (a *App) DisconnectContexts(contexts []string) {
	if a.fleet == nil {
		return
	}
	for _, name := range contexts {
		a.fleet.Disconnect(name)
	}
}

// Action methods route writes to one context.

func (a *App) GetPodContainers(contextName, namespace, pod string) ([]string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) ([]string, error) {
		return svc.PodContainers(ctx, namespace, pod)
	})
}

// GetPodLogContainers lists regular, init, and ephemeral log sources.
func (a *App) GetPodLogContainers(contextName, namespace, pod string) ([]core.PodLogContainer, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) ([]core.PodLogContainer, error) {
		return svc.PodLogContainers(ctx, namespace, pod)
	})
}

func (a *App) GetPodResources(contextName, namespace, pod string) ([]core.ContainerResources, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) ([]core.ContainerResources, error) {
		return svc.PodResources(ctx, namespace, pod)
	})
}

// GetPodPorts lists a pod's declared container ports as hints for port-forward.
func (a *App) GetPodPorts(contextName, namespace, pod string) ([]core.PodPortInfo, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) ([]core.PodPortInfo, error) {
		return svc.PodPorts(ctx, namespace, pod)
	})
}

// DeletePod deletes a pod, using uid as an optional identity precondition.
func (a *App) DeletePod(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.DeletePod(ctx, namespace, name, uid)
	})
}

// validReplicas rejects a replica count outside int32 before the cast below.
func validReplicas(replicas int) error {
	if replicas < 0 || replicas > math.MaxInt32 {
		return fmt.Errorf("replica count must be between 0 and %d, got %d", math.MaxInt32, replicas)
	}
	return nil
}

// ScaleDeployment sets replicas, using uid as an optional identity guard.
func (a *App) ScaleDeployment(contextName, namespace, name, uid string, replicas int) error {
	if err := validReplicas(replicas); err != nil {
		return err
	}
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		//nolint:gosec // validReplicas bounds replicas to [0, MaxInt32]
		return svc.ScaleDeployment(ctx, namespace, name, uid, int32(replicas))
	})
}

func (a *App) RestartDeployment(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.RestartDeployment(ctx, namespace, name, uid)
	})
}

func (a *App) GetDeploymentRevisions(contextName, namespace, name string) ([]core.RevisionInfo, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) ([]core.RevisionInfo, error) {
		return svc.DeploymentRevisions(ctx, namespace, name)
	})
}

// GetPodRolloutHistory returns the rollout history of the workload that owns a pod.
func (a *App) GetPodRolloutHistory(contextName, namespace, pod string) (core.PodRollout, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (core.PodRollout, error) {
		return svc.RolloutHistory(ctx, namespace, pod)
	})
}

func (a *App) RollbackDeployment(contextName, namespace, name, uid string, toRevision int) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.RollbackDeployment(ctx, namespace, name, uid, int64(toRevision))
	})
}

// DeleteDeployment deletes a Deployment and its managed pods (cascading).
func (a *App) DeleteDeployment(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.DeleteDeployment(ctx, namespace, name, uid)
	})
}

func (a *App) SetDeploymentPaused(contextName, namespace, name, uid string, paused bool) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.SetDeploymentPaused(ctx, namespace, name, uid, paused)
	})
}

// DeleteJob deletes a Job and its managed pods.
func (a *App) DeleteJob(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.DeleteJob(ctx, namespace, name, uid)
	})
}

func (a *App) SetCronJobSuspended(contextName, namespace, name, uid string, suspended bool) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.SetCronJobSuspended(ctx, namespace, name, uid, suspended)
	})
}

// TriggerCronJob creates a one-off Job from a CronJob's current template.
func (a *App) TriggerCronJob(contextName, namespace, name, uid string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.TriggerCronJob(ctx, namespace, name, uid)
	})
}

func (a *App) SetNodeUnschedulable(contextName, name, uid string, unschedulable bool) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.SetNodeUnschedulable(ctx, name, uid, unschedulable)
	})
}

// ScaleStatefulSet sets a StatefulSet's replica count (0 stops it).
func (a *App) ScaleStatefulSet(contextName, namespace, name, uid string, replicas int) error {
	if err := validReplicas(replicas); err != nil {
		return err
	}
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		//nolint:gosec // validReplicas bounds replicas to [0, MaxInt32]
		return svc.ScaleStatefulSet(ctx, namespace, name, uid, int32(replicas))
	})
}

func (a *App) RestartStatefulSet(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.RestartStatefulSet(ctx, namespace, name, uid)
	})
}

// DeleteStatefulSet deletes a StatefulSet and its managed pods (cascading).
func (a *App) DeleteStatefulSet(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.DeleteStatefulSet(ctx, namespace, name, uid)
	})
}

func (a *App) RestartDaemonSet(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.RestartDaemonSet(ctx, namespace, name, uid)
	})
}

// DeleteDaemonSet deletes a DaemonSet and its managed pods (cascading).
func (a *App) DeleteDaemonSet(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.DeleteDaemonSet(ctx, namespace, name, uid)
	})
}

// SetJobSuspended suspends or resumes a Job (spec.suspend).
func (a *App) SetJobSuspended(contextName, namespace, name, uid string, suspended bool) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.SetJobSuspended(ctx, namespace, name, uid, suspended)
	})
}

// DeleteCronJob deletes a CronJob and its Jobs (cascading).
func (a *App) DeleteCronJob(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.DeleteCronJob(ctx, namespace, name, uid)
	})
}

func (a *App) DeleteService(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.DeleteService(ctx, namespace, name, uid)
	})
}

func (a *App) DeleteConfigMap(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.DeleteConfigMap(ctx, namespace, name, uid)
	})
}

func (a *App) DeleteSecret(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.DeleteSecret(ctx, namespace, name, uid)
	})
}

// DeletePersistentVolumeClaim deletes a PVC (bound volume follows its reclaim policy).
func (a *App) DeletePersistentVolumeClaim(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.DeletePersistentVolumeClaim(ctx, namespace, name, uid)
	})
}

func (a *App) DeleteIngress(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.DeleteIngress(ctx, namespace, name, uid)
	})
}

// DeleteHorizontalPodAutoscaler deletes an HPA (its target workload keeps running).
func (a *App) DeleteHorizontalPodAutoscaler(contextName, namespace, name, uid string) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.DeleteHorizontalPodAutoscaler(ctx, namespace, name, uid)
	})
}

func (a *App) GetStatefulSetRevisions(contextName, namespace, name string) ([]core.RevisionInfo, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) ([]core.RevisionInfo, error) {
		return svc.StatefulSetRevisions(ctx, namespace, name)
	})
}

func (a *App) RollbackStatefulSet(contextName, namespace, name, uid string, toRevision int) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.RollbackStatefulSet(ctx, namespace, name, uid, int64(toRevision))
	})
}

func (a *App) GetDaemonSetRevisions(contextName, namespace, name string) ([]core.RevisionInfo, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) ([]core.RevisionInfo, error) {
		return svc.DaemonSetRevisions(ctx, namespace, name)
	})
}

func (a *App) RollbackDaemonSet(contextName, namespace, name, uid string, toRevision int) error {
	return onServiceErr(a, contextName, func(ctx context.Context, svc *core.Service) error {
		return svc.RollbackDaemonSet(ctx, namespace, name, uid, int64(toRevision))
	})
}

// DrainNode cordons a node and evicts its pods (DaemonSet/mirror pods are kept).
func (a *App) DrainNode(contextName, name, uid string) (core.DrainResult, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (core.DrainResult, error) {
		return svc.DrainNode(ctx, name, uid)
	})
}

// GetEvents returns the events for a single object (used by the detail view).
func (a *App) GetEvents(contextName, namespace, name, kind, uid string) ([]core.EventInfo, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) ([]core.EventInfo, error) {
		return svc.Events(ctx, namespace, name, kind, uid)
	})
}

func (a *App) GetServiceEndpoints(contextName, namespace, name string) ([]core.EndpointInfo, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) ([]core.EndpointInfo, error) {
		return svc.ServiceEndpoints(ctx, namespace, name)
	})
}

func (a *App) GetPodYAML(contextName, namespace, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.PodYAML(ctx, namespace, name)
	})
}

func (a *App) GetDeploymentYAML(contextName, namespace, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.DeploymentYAML(ctx, namespace, name)
	})
}

func (a *App) GetStatefulSetYAML(contextName, namespace, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.StatefulSetYAML(ctx, namespace, name)
	})
}

func (a *App) GetConfigMapYAML(contextName, namespace, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.ConfigMapYAML(ctx, namespace, name)
	})
}

func (a *App) GetDaemonSetYAML(contextName, namespace, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.DaemonSetYAML(ctx, namespace, name)
	})
}

func (a *App) GetJobYAML(contextName, namespace, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.JobYAML(ctx, namespace, name)
	})
}

func (a *App) GetCronJobYAML(contextName, namespace, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.CronJobYAML(ctx, namespace, name)
	})
}

func (a *App) GetPVCYAML(contextName, namespace, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.PVCYAML(ctx, namespace, name)
	})
}

func (a *App) GetIngressYAML(contextName, namespace, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.IngressYAML(ctx, namespace, name)
	})
}

func (a *App) GetHPAYAML(contextName, namespace, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.HPAYAML(ctx, namespace, name)
	})
}

func (a *App) GetServiceYAML(contextName, namespace, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.ServiceYAML(ctx, namespace, name)
	})
}

// GetNodeYAML returns a node's manifest as YAML (cluster-scoped, no namespace).
func (a *App) GetNodeYAML(contextName, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.NodeYAML(ctx, name)
	})
}

// GetSecretYAML returns a secret's manifest as YAML, with data values redacted.
func (a *App) GetSecretYAML(contextName, namespace, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.SecretYAML(ctx, namespace, name)
	})
}

// GetSecretYAMLUnredacted returns a secret's manifest as YAML with values in
// the clear. GUI-only: the assistant and MCP server must never gain a path to
// this method — they read secrets through the redacting SecretYAML.
func (a *App) GetSecretYAMLUnredacted(contextName, namespace, name string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.SecretYAMLUnredacted(ctx, namespace, name)
	})
}

func (a *App) CreateResourceYAML(contextName, kind, namespace, yamlText string) (string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) (string, error) {
		return svc.CreateResourceYAML(ctx, kind, namespace, yamlText)
	})
}

func (a *App) ApplyResourceYAML(contextName, kind, namespace, name, yamlText string) ([]string, error) {
	return onService(a, contextName, func(ctx context.Context, svc *core.Service) ([]string, error) {
		return svc.ApplyResourceYAML(ctx, kind, namespace, name, yamlText)
	})
}
