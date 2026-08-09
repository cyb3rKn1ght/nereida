package core

import (
	"context"
	"errors"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
)

// DrainResult summarizes a drain so the UI can report what happened.
type DrainResult struct {
	Evicted  int      `json:"evicted"`  // pods an eviction was requested for
	Skipped  int      `json:"skipped"`  // DaemonSet/mirror/already-terminal pods left in place
	Failures []string `json:"failures"` // "namespace/pod: reason" for evictions the API refused
}

// DrainNode cordons a node and evicts its pods, like `kubectl drain
// --ignore-daemonsets`. DaemonSet-managed pods, static (mirror) pods, and pods
// that already finished are left alone. Eviction (not delete) is used so
// PodDisruptionBudgets are honored. It issues the evictions and reports the
// outcome; it does not block waiting for pods to fully terminate.
func (s *Service) DrainNode(ctx context.Context, name, uid string) (DrainResult, error) {
	var res DrainResult

	node, err := s.clientset.CoreV1().Nodes().Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return res, err
	}
	if err = ensureUID("node", name, uid, string(node.UID)); err != nil {
		return res, err
	}

	// Cordon first so nothing new schedules here mid-drain.
	if !node.Spec.Unschedulable {
		node = node.DeepCopy()
		node.Spec.Unschedulable = true
		if _, err = s.clientset.CoreV1().Nodes().Update(ctx, node, metav1.UpdateOptions{}); err != nil {
			return res, fmt.Errorf("cordon node %q: %w", name, err)
		}
	}

	// All pods bound to this node, across namespaces.
	onNode := fields.OneTermEqualSelector("spec.nodeName", name).String()
	pods, err := paginate(func(cont string) ([]corev1.Pod, string, error) {
		opts := listPageOptions(cont)
		opts.FieldSelector = onNode
		list, lerr := s.clientset.CoreV1().Pods("").List(ctx, opts)
		if lerr != nil {
			return nil, "", lerr
		}
		return list.Items, list.Continue, nil
	})
	if err != nil && !errors.Is(err, ErrListTruncated) {
		return res, fmt.Errorf("list pods on node %q: %w", name, err)
	}

	for i := range pods {
		pod := &pods[i]
		// Defensive: the field selector may be ignored by some clients, so
		// re-check the binding before evicting anything.
		if pod.Spec.NodeName != name {
			continue
		}
		if isDaemonSetPod(pod) || isMirrorPod(pod) || isTerminalPod(pod) {
			res.Skipped++
			continue
		}
		eviction := &policyv1.Eviction{
			ObjectMeta: metav1.ObjectMeta{Name: pod.Name, Namespace: pod.Namespace},
		}
		if err := s.clientset.PolicyV1().Evictions(pod.Namespace).Evict(ctx, eviction); err != nil {
			res.Failures = append(res.Failures, fmt.Sprintf("%s/%s: %v", pod.Namespace, pod.Name, err))
			continue
		}
		res.Evicted++
	}
	return res, nil
}

// isDaemonSetPod reports whether a pod is managed by a DaemonSet (those are
// recreated immediately, so drain leaves them running).
func isDaemonSetPod(pod *corev1.Pod) bool {
	if ref := metav1.GetControllerOf(pod); ref != nil {
		return ref.Kind == k8sKindDaemonSet
	}
	return false
}

// isMirrorPod reports whether a pod is a static (mirror) pod, which can't be evicted.
func isMirrorPod(pod *corev1.Pod) bool {
	_, ok := pod.Annotations[corev1.MirrorPodAnnotationKey]
	return ok
}

// isTerminalPod reports whether a pod has already finished.
func isTerminalPod(pod *corev1.Pod) bool {
	return pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed
}
