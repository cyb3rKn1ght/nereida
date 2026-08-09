package core

import "context"

// The delete half for kinds whose row menu now offers removal. Each one is a
// thin wrapper that pins the delete to the row's UID (deleteOptionsForUID), so
// a name reuse between refresh and click can't delete the wrong object. The
// workload deletes (Pod/Deployment/StatefulSet/Job) live next to their other
// operations; these are the remaining namespaced/cluster kinds.

// DeleteDaemonSet deletes a DaemonSet and its managed pods (cascading).
func (s *Service) DeleteDaemonSet(ctx context.Context, namespace, name, uid string) error {
	return s.clientset.AppsV1().DaemonSets(namespace).Delete(ctx, name, deleteOptionsForUID(uid))
}

// DeleteCronJob deletes a CronJob (its Jobs and their pods are cascaded).
func (s *Service) DeleteCronJob(ctx context.Context, namespace, name, uid string) error {
	return s.clientset.BatchV1().CronJobs(namespace).Delete(ctx, name, deleteOptionsForUID(uid))
}

func (s *Service) DeleteService(ctx context.Context, namespace, name, uid string) error {
	return s.clientset.CoreV1().Services(namespace).Delete(ctx, name, deleteOptionsForUID(uid))
}

func (s *Service) DeleteConfigMap(ctx context.Context, namespace, name, uid string) error {
	return s.clientset.CoreV1().ConfigMaps(namespace).Delete(ctx, name, deleteOptionsForUID(uid))
}

func (s *Service) DeleteSecret(ctx context.Context, namespace, name, uid string) error {
	return s.clientset.CoreV1().Secrets(namespace).Delete(ctx, name, deleteOptionsForUID(uid))
}

// DeletePersistentVolumeClaim deletes a PVC. The bound PersistentVolume's fate
// follows its reclaim policy — deleting the claim does not force-delete data.
func (s *Service) DeletePersistentVolumeClaim(ctx context.Context, namespace, name, uid string) error {
	return s.clientset.CoreV1().PersistentVolumeClaims(namespace).Delete(ctx, name, deleteOptionsForUID(uid))
}

func (s *Service) DeleteIngress(ctx context.Context, namespace, name, uid string) error {
	return s.clientset.NetworkingV1().Ingresses(namespace).Delete(ctx, name, deleteOptionsForUID(uid))
}

// DeleteHorizontalPodAutoscaler deletes an HPA (the target workload is left running).
func (s *Service) DeleteHorizontalPodAutoscaler(ctx context.Context, namespace, name, uid string) error {
	return s.clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).Delete(ctx, name, deleteOptionsForUID(uid))
}
