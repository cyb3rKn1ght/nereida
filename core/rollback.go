package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// StatefulSets and DaemonSets keep their rollout history as ControllerRevisions
// (unlike Deployments, which use ReplicaSets — see deployments.go). Each
// ControllerRevision's Data is the strategic-merge patch that recreates that
// revision's pod template, so a rollback is `kubectl rollout undo`'s exact
// move: PATCH the workload with the chosen revision's Data.

// StatefulSetRevisions returns a StatefulSet's rollout history, newest first.
func (s *Service) StatefulSetRevisions(ctx context.Context, namespace, name string) ([]RevisionInfo, error) {
	sts, err := s.clientset.AppsV1().StatefulSets(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	owned, err := s.ownedControllerRevisions(ctx, namespace, sts.UID)
	if err != nil {
		return nil, err
	}
	return controllerRevisionInfos(owned, &sts.Spec.Template), nil
}

// DaemonSetRevisions returns a DaemonSet's rollout history, newest first.
func (s *Service) DaemonSetRevisions(ctx context.Context, namespace, name string) ([]RevisionInfo, error) {
	ds, err := s.clientset.AppsV1().DaemonSets(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	owned, err := s.ownedControllerRevisions(ctx, namespace, ds.UID)
	if err != nil {
		return nil, err
	}
	return controllerRevisionInfos(owned, &ds.Spec.Template), nil
}

// RollbackStatefulSet rolls a StatefulSet's pod template to a previous revision
// (toRevision 0 = the most recent revision that isn't the current one).
func (s *Service) RollbackStatefulSet(ctx context.Context, namespace, name, uid string, toRevision int64) error {
	sts, err := s.clientset.AppsV1().StatefulSets(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if err = ensureUID("statefulset", name, uid, string(sts.UID)); err != nil {
		return err
	}
	owned, err := s.ownedControllerRevisions(ctx, namespace, sts.UID)
	if err != nil {
		return err
	}
	target, targetRev, err := pickControllerRevision(owned, toRevision, &sts.Spec.Template)
	if err != nil {
		return fmt.Errorf("statefulset %q: %w", name, err)
	}
	if _, err := s.clientset.AppsV1().StatefulSets(namespace).Patch(
		ctx, name, types.StrategicMergePatchType, target.Data.Raw, metav1.PatchOptions{},
	); err != nil {
		return fmt.Errorf("roll back statefulset %q to revision %d: %w", name, targetRev, err)
	}
	return nil
}

// RollbackDaemonSet rolls a DaemonSet's pod template to a previous revision
// (toRevision 0 = the most recent revision that isn't the current one).
func (s *Service) RollbackDaemonSet(ctx context.Context, namespace, name, uid string, toRevision int64) error {
	ds, err := s.clientset.AppsV1().DaemonSets(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if err = ensureUID("daemonset", name, uid, string(ds.UID)); err != nil {
		return err
	}
	owned, err := s.ownedControllerRevisions(ctx, namespace, ds.UID)
	if err != nil {
		return err
	}
	target, targetRev, err := pickControllerRevision(owned, toRevision, &ds.Spec.Template)
	if err != nil {
		return fmt.Errorf("daemonset %q: %w", name, err)
	}
	if _, err := s.clientset.AppsV1().DaemonSets(namespace).Patch(
		ctx, name, types.StrategicMergePatchType, target.Data.Raw, metav1.PatchOptions{},
	); err != nil {
		return fmt.Errorf("roll back daemonset %q to revision %d: %w", name, targetRev, err)
	}
	return nil
}

// PodRollout is the workload that owns a pod paired with that workload's rollout
// history. Revisions is empty and WorkloadKind/Name are blank when the pod has no
// rollout-bearing owner — a bare pod, or one owned only by a Job.
type PodRollout struct {
	WorkloadKind string         `json:"workloadKind"` // Deployment | StatefulSet | DaemonSet, or ""
	WorkloadName string         `json:"workloadName"`
	Revisions    []RevisionInfo `json:"revisions"` // newest first
}

// RolloutHistory resolves the workload that owns a pod and returns that workload's
// rollout history, newest first. The owner chain is Pod → ReplicaSet → Deployment,
// or Pod → StatefulSet/DaemonSet directly. Pods owned by a Job — or by nothing —
// have no rollout history and yield a zero PodRollout with a nil error.
func (s *Service) RolloutHistory(ctx context.Context, namespace, pod string) (PodRollout, error) {
	p, err := s.clientset.CoreV1().Pods(namespace).Get(ctx, pod, metav1.GetOptions{})
	if err != nil {
		return PodRollout{}, err
	}
	ref := metav1.GetControllerOf(p)
	if ref == nil {
		return PodRollout{}, nil
	}
	switch ref.Kind {
	case k8sKindReplicaSet:
		rs, err := s.clientset.AppsV1().ReplicaSets(namespace).Get(ctx, ref.Name, metav1.GetOptions{})
		if err != nil {
			return PodRollout{}, err
		}
		owner := metav1.GetControllerOf(rs)
		if owner == nil || owner.Kind != k8sKindDeployment {
			// A bare ReplicaSet with no Deployment above it has no rollout history.
			return PodRollout{}, nil
		}
		revs, err := s.DeploymentRevisions(ctx, namespace, owner.Name)
		if err != nil {
			return PodRollout{}, err
		}
		return PodRollout{WorkloadKind: k8sKindDeployment, WorkloadName: owner.Name, Revisions: revs}, nil
	case k8sKindStatefulSet:
		revs, err := s.StatefulSetRevisions(ctx, namespace, ref.Name)
		if err != nil {
			return PodRollout{}, err
		}
		return PodRollout{WorkloadKind: k8sKindStatefulSet, WorkloadName: ref.Name, Revisions: revs}, nil
	case k8sKindDaemonSet:
		revs, err := s.DaemonSetRevisions(ctx, namespace, ref.Name)
		if err != nil {
			return PodRollout{}, err
		}
		return PodRollout{WorkloadKind: k8sKindDaemonSet, WorkloadName: ref.Name, Revisions: revs}, nil
	default:
		// Jobs and other controllers don't keep a rollout history.
		return PodRollout{}, nil
	}
}

// ownedControllerRevisions lists the ControllerRevisions in a namespace that the
// workload (identified by UID) controls. Mirrors ownedReplicaSets.
func (s *Service) ownedControllerRevisions(ctx context.Context, namespace string, owner types.UID) ([]appsv1.ControllerRevision, error) {
	items, err := paginate(func(cont string) ([]appsv1.ControllerRevision, string, error) {
		list, err := s.clientset.AppsV1().ControllerRevisions(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	})
	if err != nil && !errors.Is(err, ErrListTruncated) {
		return nil, err
	}
	owned := make([]appsv1.ControllerRevision, 0, len(items))
	for i := range items {
		if ref := metav1.GetControllerOf(&items[i]); ref != nil && ref.UID == owner {
			owned = append(owned, items[i])
		}
	}
	return owned, nil
}

// controllerRevisionInfos renders ControllerRevisions as RevisionInfo rows,
// newest first, flagging the one whose template matches what's running now.
func controllerRevisionInfos(owned []appsv1.ControllerRevision, current *corev1.PodTemplateSpec) []RevisionInfo {
	out := make([]RevisionInfo, 0, len(owned))
	for i := range owned {
		cr := &owned[i]
		tmpl, ok := controllerRevisionTemplate(cr)
		image := ""
		if ok {
			images := make([]string, 0, len(tmpl.Spec.Containers))
			for _, c := range tmpl.Spec.Containers {
				images = append(images, c.Image)
			}
			image = strings.Join(images, ", ")
		}
		out = append(out, RevisionInfo{
			Revision:        cr.Revision,
			Image:           image,
			PodTemplateHash: cr.Labels[appsv1.ControllerRevisionHashLabelKey],
			Age:             formatAge(cr.CreationTimestamp.Time),
			ChangeCause:     cr.Annotations[changeCauseAnnotation],
			Current:         ok && templatesEqualIgnoringHashLabels(tmpl, current),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Revision > out[j].Revision })
	return out
}

// pickControllerRevision selects the rollback target. toRevision > 0 matches an
// exact revision; 0 picks the highest-numbered revision that isn't current.
func pickControllerRevision(owned []appsv1.ControllerRevision, toRevision int64, current *corev1.PodTemplateSpec) (*appsv1.ControllerRevision, int64, error) {
	if toRevision < 0 {
		return nil, 0, fmt.Errorf("revision must be 0 (previous) or positive, got %d", toRevision)
	}
	var previous *appsv1.ControllerRevision
	var previousRev int64 = -1
	for i := range owned {
		cr := &owned[i]
		if toRevision == cr.Revision {
			if tmpl, ok := controllerRevisionTemplate(cr); ok && templatesEqualIgnoringHashLabels(tmpl, current) {
				return nil, 0, fmt.Errorf("already at revision %d — nothing to roll back", cr.Revision)
			}
			return cr, cr.Revision, nil
		}
		if toRevision == 0 {
			// Skip the revision matching the current template; among the rest
			// keep the highest-numbered one.
			if tmpl, ok := controllerRevisionTemplate(cr); ok && templatesEqualIgnoringHashLabels(tmpl, current) {
				continue
			}
			if cr.Revision > previousRev {
				previous, previousRev = cr, cr.Revision
			}
		}
	}
	if toRevision > 0 {
		return nil, 0, fmt.Errorf("revision %d not found in history", toRevision)
	}
	if previous == nil {
		return nil, 0, errors.New("no previous revision to roll back to")
	}
	return previous, previousRev, nil
}

// controllerRevisionTemplate extracts the pod template from a ControllerRevision's
// stored patch, which is shaped {"spec":{"template":{...}}} for StatefulSets and
// DaemonSets.
func controllerRevisionTemplate(cr *appsv1.ControllerRevision) (*corev1.PodTemplateSpec, bool) {
	if len(cr.Data.Raw) == 0 {
		return nil, false
	}
	var wrapper struct {
		Spec struct {
			Template corev1.PodTemplateSpec `json:"template"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(cr.Data.Raw, &wrapper); err != nil {
		return nil, false
	}
	return &wrapper.Spec.Template, true
}

// templatesEqualIgnoringHashLabels compares two pod templates, ignoring the
// controller-managed hash/generation labels that differ per revision.
func templatesEqualIgnoringHashLabels(a, b *corev1.PodTemplateSpec) bool {
	ac, bc := a.DeepCopy(), b.DeepCopy()
	for _, label := range []string{
		appsv1.DefaultDeploymentUniqueLabelKey, // pod-template-hash
		appsv1.ControllerRevisionHashLabelKey,  // controller-revision-hash
		"pod-template-generation",              // DaemonSet legacy label
	} {
		delete(ac.Labels, label)
		delete(bc.Labels, label)
	}
	return apiequality.Semantic.DeepEqual(ac, bc)
}
