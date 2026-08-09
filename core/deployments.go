package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

type DeploymentInfo struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	UID       string `json:"uid"`
	Ready     string `json:"ready"`     // readyReplicas/desired, e.g. "2/3"
	UpToDate  int32  `json:"upToDate"`  // replicas updated to the latest spec
	Available int32  `json:"available"` // replicas available to serve
	Replicas  int32  `json:"replicas"`  // desired replica count
	Paused    bool   `json:"paused"`
	Age       string `json:"age"`
	Image     string `json:"image"` // first container image (quick reference)
	Context   string `json:"context"`
	Cluster   string `json:"cluster"`
}

// Deployments lists Deployments in the given namespace ("" = all namespaces).
func (s *Service) Deployments(ctx context.Context, namespace string) ([]DeploymentInfo, error) {
	return listMapped(func(cont string) ([]appsv1.Deployment, string, error) {
		list, err := s.clientset.AppsV1().Deployments(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(d appsv1.Deployment) DeploymentInfo {
		var desired int32
		if d.Spec.Replicas != nil {
			desired = *d.Spec.Replicas
		}
		image := ""
		if len(d.Spec.Template.Spec.Containers) > 0 {
			image = d.Spec.Template.Spec.Containers[0].Image
		}
		return DeploymentInfo{
			Name:      d.Name,
			Namespace: d.Namespace,
			UID:       string(d.UID),
			Ready:     fmt.Sprintf("%d/%d", d.Status.ReadyReplicas, desired),
			UpToDate:  d.Status.UpdatedReplicas,
			Available: d.Status.AvailableReplicas,
			Replicas:  desired,
			Paused:    d.Spec.Paused,
			Age:       formatAge(d.CreationTimestamp.Time),
			Image:     image,
		}
	})
}

func (s *Service) SetDeploymentPaused(ctx context.Context, namespace, name, uid string, paused bool) error {
	d, err := s.clientset.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if err = ensureUID("deployment", name, uid, string(d.UID)); err != nil {
		return err
	}
	if d.Spec.Paused == paused {
		return nil
	}
	d = d.DeepCopy()
	d.Spec.Paused = paused
	_, err = s.clientset.AppsV1().Deployments(namespace).Update(ctx, d, metav1.UpdateOptions{})
	return err
}

// ScaleDeployment sets a Deployment's desired replica count (0 = "stop").
func (s *Service) ScaleDeployment(ctx context.Context, namespace, name, uid string, replicas int32) error {
	if replicas < 0 {
		return fmt.Errorf("replica count must be 0 or greater, got %d", replicas)
	}
	scale, err := s.clientset.AppsV1().Deployments(namespace).GetScale(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if err = ensureUID("deployment", name, uid, string(scale.UID)); err != nil {
		return err
	}
	scale.Spec.Replicas = replicas
	_, err = s.clientset.AppsV1().Deployments(namespace).UpdateScale(ctx, name, scale, metav1.UpdateOptions{})
	return err
}

func (s *Service) DeleteDeployment(ctx context.Context, namespace, name, uid string) error {
	return s.clientset.AppsV1().Deployments(namespace).Delete(ctx, name, deleteOptionsForUID(uid))
}

// RestartDeployment triggers a rolling restart, exactly like `kubectl rollout restart`.
func (s *Service) RestartDeployment(ctx context.Context, namespace, name, uid string) error {
	if uid != "" {
		d, err := s.clientset.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		if err = ensureUID("deployment", name, uid, string(d.UID)); err != nil {
			return err
		}
	}
	patch := fmt.Sprintf(
		`{"spec":{"template":{"metadata":{"annotations":{"kubectl.kubernetes.io/restartedAt":%q}}}}}`,
		time.Now().Format(time.RFC3339),
	)
	_, err := s.clientset.AppsV1().Deployments(namespace).Patch(
		ctx, name, types.StrategicMergePatchType, []byte(patch), metav1.PatchOptions{},
	)
	return err
}

// Deployment controller annotation keys.
const (
	revisionAnnotation        = "deployment.kubernetes.io/revision"
	revisionHistoryAnnotation = "deployment.kubernetes.io/revision-history"
	desiredReplicasAnnotation = "deployment.kubernetes.io/desired-replicas"
	maxReplicasAnnotation     = "deployment.kubernetes.io/max-replicas"
	// changeCauseAnnotation records why a revision was created. kubectl shows it in `rollout history`.
	changeCauseAnnotation = "kubernetes.io/change-cause"
)

// rollbackAnnotationsToSkip excludes revision metadata.
var rollbackAnnotationsToSkip = map[string]bool{
	corev1.LastAppliedConfigAnnotation: true,
	revisionAnnotation:                 true,
	revisionHistoryAnnotation:          true,
	desiredReplicasAnnotation:          true,
	maxReplicasAnnotation:              true,
	appsv1.DeprecatedRollbackTo:        true,
}

// RevisionInfo describes one entry in a Deployment's rollout history.
type RevisionInfo struct {
	Revision int64 `json:"revision"`
	// Image is the revision's container images, comma-joined.
	Image string `json:"image"`
	// PodTemplateHash is the deployment-assigned pod-template-hash for this revision.
	PodTemplateHash string `json:"podTemplateHash"`
	// Age is when this revision's ReplicaSet was created.
	Age         string `json:"age"`
	ChangeCause string `json:"changeCause"` // kubernetes.io/change-cause, if recorded
	Current     bool   `json:"current"`     // the revision the Deployment is on now
}

func (s *Service) DeploymentRevisions(ctx context.Context, namespace, name string) ([]RevisionInfo, error) {
	d, err := s.clientset.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	owned, err := s.ownedReplicaSets(ctx, d)
	if err != nil {
		return nil, err
	}

	out := make([]RevisionInfo, 0, len(owned))
	for i := range owned {
		rs := &owned[i]
		rev, ok := replicaSetRevision(rs)
		if !ok {
			continue
		}
		images := make([]string, 0, len(rs.Spec.Template.Spec.Containers))
		for _, c := range rs.Spec.Template.Spec.Containers {
			images = append(images, c.Image)
		}
		out = append(out, RevisionInfo{
			Revision: rev,
			Image:    strings.Join(images, ", "),
			// The pod-template-hash lives on the ReplicaSet's template labels in real clusters.
			PodTemplateHash: rs.Spec.Template.Labels[appsv1.DefaultDeploymentUniqueLabelKey],
			Age:             formatAge(rs.CreationTimestamp.Time),
			ChangeCause:     rs.Annotations[changeCauseAnnotation],
			// "Current" = this revision's template is what the Deployment is actually running.
			Current: equalIgnorePodTemplateHash(&d.Spec.Template, &rs.Spec.Template),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Revision > out[j].Revision })
	return out, nil
}

// RollbackDeployment rolls a Deployment's pod template back to a previous revision.
//
// It restores the target ReplicaSet template.
func (s *Service) RollbackDeployment(ctx context.Context, namespace, name, uid string, toRevision int64) error {
	if toRevision < 0 {
		return fmt.Errorf("revision must be 0 (previous) or positive, got %d", toRevision)
	}
	d, err := s.clientset.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if err = ensureUID("deployment", name, uid, string(d.UID)); err != nil {
		return err
	}
	if d.Spec.Paused {
		return fmt.Errorf("deployment %q is paused; resume it before rolling back", name)
	}

	target, targetRev, err := s.replicaSetForRollback(ctx, d, toRevision)
	if err != nil {
		return err
	}
	// Already there: don't issue a write that changes nothing.
	if equalIgnorePodTemplateHash(&d.Spec.Template, &target.Spec.Template) {
		return fmt.Errorf("deployment %q already matches revision %d — nothing to roll back", name, targetRev)
	}

	// Restore the template, dropping the controller-managed hash label.
	template := target.Spec.Template.DeepCopy()
	delete(template.Labels, appsv1.DefaultDeploymentUniqueLabelKey)

	// Keep the Deployment's own skip-listed annotations.
	annotations := map[string]string{}
	for k := range rollbackAnnotationsToSkip {
		if v, ok := d.Annotations[k]; ok {
			annotations[k] = v
		}
	}
	for k, v := range target.Annotations {
		if !rollbackAnnotationsToSkip[k] {
			annotations[k] = v
		}
	}

	patch, err := json.Marshal([]map[string]any{
		{"op": "replace", "path": "/spec/template", "value": template},
		{"op": "replace", "path": "/metadata/annotations", "value": annotations},
	})
	if err != nil {
		return fmt.Errorf("build rollback patch: %w", err)
	}
	if _, err := s.clientset.AppsV1().Deployments(namespace).Patch(
		ctx, name, types.JSONPatchType, patch, metav1.PatchOptions{},
	); err != nil {
		return fmt.Errorf("roll back deployment %q to revision %d: %w", name, targetRev, err)
	}
	return nil
}

func (s *Service) replicaSetForRollback(ctx context.Context, d *appsv1.Deployment, toRevision int64) (*appsv1.ReplicaSet, int64, error) {
	owned, err := s.ownedReplicaSets(ctx, d)
	if err != nil {
		return nil, 0, err
	}

	var (
		latest, previous       *appsv1.ReplicaSet
		latestRev, previousRev int64 = -1, -1
	)
	for i := range owned {
		rs := &owned[i]
		rev, ok := replicaSetRevision(rs)
		if !ok {
			continue
		}
		if toRevision == rev {
			return rs, rev, nil
		}
		if toRevision == 0 {
			switch {
			case rev > latestRev:
				latest, latestRev, previous, previousRev = rs, rev, latest, latestRev
			case rev > previousRev:
				previous, previousRev = rs, rev
			}
		}
	}

	if toRevision > 0 {
		return nil, 0, fmt.Errorf("revision %d not found in deployment %q history", toRevision, d.Name)
	}
	if previous == nil {
		return nil, 0, fmt.Errorf("no previous revision found for deployment %q", d.Name)
	}
	return previous, previousRev, nil
}

func (s *Service) ownedReplicaSets(ctx context.Context, d *appsv1.Deployment) ([]appsv1.ReplicaSet, error) {
	// Truncation is swallowed: a namespace with more than maxListItems ReplicaSets is pathological.
	items, err := paginate(func(cont string) ([]appsv1.ReplicaSet, string, error) {
		list, err := s.clientset.AppsV1().ReplicaSets(d.Namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	})
	if err != nil && !errors.Is(err, ErrListTruncated) {
		return nil, err
	}
	owned := make([]appsv1.ReplicaSet, 0, len(items))
	for i := range items {
		if ref := metav1.GetControllerOf(&items[i]); ref != nil && ref.UID == d.UID {
			owned = append(owned, items[i])
		}
	}
	return owned, nil
}

func replicaSetRevision(rs *appsv1.ReplicaSet) (int64, bool) {
	v, ok := rs.Annotations[revisionAnnotation]
	if !ok {
		return 0, false
	}
	rev, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, false
	}
	return rev, true
}

// equalIgnorePodTemplateHash compares templates without their hash.
func equalIgnorePodTemplateHash(a, b *corev1.PodTemplateSpec) bool {
	ac, bc := a.DeepCopy(), b.DeepCopy()
	delete(ac.Labels, appsv1.DefaultDeploymentUniqueLabelKey)
	delete(bc.Labels, appsv1.DefaultDeploymentUniqueLabelKey)
	return apiequality.Semantic.DeepEqual(ac, bc)
}
