package core

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
)

// Each new Delete wrapper removes the named object. The table seeds one object
// per kind, calls the wrapper, and asserts a follow-up Get reports NotFound.
func TestDeleteWrappersRemoveTheObject(t *testing.T) {
	const ns = "prod"
	cases := []struct {
		name   string
		object runtime.Object
		del    func(s *Service) error
		get    func(s *Service) error
	}{
		{
			name:   "daemonset",
			object: &appsv1.DaemonSet{ObjectMeta: metav1.ObjectMeta{Name: "fluentd", Namespace: ns, UID: "ds-uid"}},
			del:    func(s *Service) error { return s.DeleteDaemonSet(context.Background(), ns, "fluentd", "ds-uid") },
			get: func(s *Service) error {
				_, err := s.clientset.AppsV1().DaemonSets(ns).Get(context.Background(), "fluentd", metav1.GetOptions{})
				return err
			},
		},
		{
			name:   "cronjob",
			object: &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: "nightly", Namespace: ns, UID: "cj-uid"}},
			del:    func(s *Service) error { return s.DeleteCronJob(context.Background(), ns, "nightly", "cj-uid") },
			get: func(s *Service) error {
				_, err := s.clientset.BatchV1().CronJobs(ns).Get(context.Background(), "nightly", metav1.GetOptions{})
				return err
			},
		},
		{
			name:   "service",
			object: &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: ns, UID: "svc-uid"}},
			del:    func(s *Service) error { return s.DeleteService(context.Background(), ns, "web", "svc-uid") },
			get: func(s *Service) error {
				_, err := s.clientset.CoreV1().Services(ns).Get(context.Background(), "web", metav1.GetOptions{})
				return err
			},
		},
		{
			name:   "configmap",
			object: &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "cfg", Namespace: ns, UID: "cm-uid"}},
			del:    func(s *Service) error { return s.DeleteConfigMap(context.Background(), ns, "cfg", "cm-uid") },
			get: func(s *Service) error {
				_, err := s.clientset.CoreV1().ConfigMaps(ns).Get(context.Background(), "cfg", metav1.GetOptions{})
				return err
			},
		},
		{
			name:   "secret",
			object: &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "creds", Namespace: ns, UID: "sec-uid"}},
			del:    func(s *Service) error { return s.DeleteSecret(context.Background(), ns, "creds", "sec-uid") },
			get: func(s *Service) error {
				_, err := s.clientset.CoreV1().Secrets(ns).Get(context.Background(), "creds", metav1.GetOptions{})
				return err
			},
		},
		{
			name:   "pvc",
			object: &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "data", Namespace: ns, UID: "pvc-uid"}},
			del: func(s *Service) error {
				return s.DeletePersistentVolumeClaim(context.Background(), ns, "data", "pvc-uid")
			},
			get: func(s *Service) error {
				_, err := s.clientset.CoreV1().PersistentVolumeClaims(ns).Get(context.Background(), "data", metav1.GetOptions{})
				return err
			},
		},
		{
			name:   "ingress",
			object: &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: ns, UID: "ing-uid"}},
			del:    func(s *Service) error { return s.DeleteIngress(context.Background(), ns, "web", "ing-uid") },
			get: func(s *Service) error {
				_, err := s.clientset.NetworkingV1().Ingresses(ns).Get(context.Background(), "web", metav1.GetOptions{})
				return err
			},
		},
		{
			name:   "hpa",
			object: &autoscalingv2.HorizontalPodAutoscaler{ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: ns, UID: "hpa-uid"}},
			del: func(s *Service) error {
				return s.DeleteHorizontalPodAutoscaler(context.Background(), ns, "api", "hpa-uid")
			},
			get: func(s *Service) error {
				_, err := s.clientset.AutoscalingV2().HorizontalPodAutoscalers(ns).Get(context.Background(), "api", metav1.GetOptions{})
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &Service{clientset: fake.NewSimpleClientset(tc.object)}
			if err := tc.del(svc); err != nil {
				t.Fatalf("delete returned error: %v", err)
			}
			if err := tc.get(svc); !apierrors.IsNotFound(err) {
				t.Fatalf("expected NotFound after delete, got %v", err)
			}
		})
	}
}

func TestSetJobSuspendedChecksUIDAndUpdates(t *testing.T) {
	client := fake.NewSimpleClientset(&batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: "backup", Namespace: "prod", UID: "job-uid"},
	})
	svc := &Service{clientset: client}

	if err := svc.SetJobSuspended(context.Background(), "prod", "backup", "job-uid", true); err != nil {
		t.Fatalf("SetJobSuspended returned error: %v", err)
	}
	got, err := client.BatchV1().Jobs("prod").Get(context.Background(), "backup", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get updated Job: %v", err)
	}
	if got.Spec.Suspend == nil || !*got.Spec.Suspend {
		t.Fatalf("spec.suspend = %v, want true", got.Spec.Suspend)
	}

	// A stale row UID must be rejected before any write.
	if err := svc.SetJobSuspended(context.Background(), "prod", "backup", "stale-uid", false); err == nil {
		t.Fatal("SetJobSuspended accepted a stale UID")
	}
}
