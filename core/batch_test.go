package core

import (
	"context"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestJobsMapStatusCompletionsAndDuration(t *testing.T) {
	start := metav1.NewTime(time.Now().Add(-10 * time.Minute))
	done := metav1.NewTime(start.Add(5 * time.Minute))
	svc := testService(
		&batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{Name: "backup", Namespace: "prod", UID: "uid-backup"},
			Spec:       batchv1.JobSpec{Completions: new(int32(1))},
			Status: batchv1.JobStatus{
				Succeeded:      1,
				StartTime:      &start,
				CompletionTime: &done,
				Conditions:     []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}},
			},
		},
		&batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{Name: "migrate", Namespace: "prod"},
			Spec:       batchv1.JobSpec{Completions: new(int32(3))},
			Status: batchv1.JobStatus{
				Succeeded:  1,
				StartTime:  &start,
				Conditions: []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue}},
			},
		},
		&batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{Name: "paused", Namespace: "prod"},
			Spec:       batchv1.JobSpec{Suspend: new(true)},
		},
	)

	jobs, err := svc.Jobs(context.Background(), "prod")
	if err != nil {
		t.Fatalf("Jobs returned error: %v", err)
	}
	if len(jobs) != 3 {
		t.Fatalf("Jobs returned %d items, want 3", len(jobs))
	}
	byName := make(map[string]JobInfo, len(jobs))
	for _, j := range jobs {
		byName[j.Name] = j
	}

	if j := byName["backup"]; j.Status != "Complete" || j.Completions != "1/1" || j.Duration != "5m" || j.UID != "uid-backup" {
		t.Errorf("unexpected completed job row: %#v", j)
	}
	// A running-then-failed Job has no completion time; duration runs to now.
	if j := byName["migrate"]; j.Status != "Failed" || j.Completions != "1/3" || j.Duration != "10m" {
		t.Errorf("unexpected failed job row: %#v", j)
	}
	// Never started: empty duration, and the suspend flag wins over "Running".
	if j := byName["paused"]; j.Status != "Suspended" || j.Completions != "0/1" || j.Duration != "" {
		t.Errorf("unexpected suspended job row: %#v", j)
	}
}

func TestCronJobsMapScheduleSuspendActiveAndLastSchedule(t *testing.T) {
	last := metav1.NewTime(time.Now().Add(-30 * time.Minute))
	svc := testService(
		&batchv1.CronJob{
			ObjectMeta: metav1.ObjectMeta{Name: "nightly", Namespace: "prod", UID: "uid-nightly"},
			Spec:       batchv1.CronJobSpec{Schedule: "0 2 * * *", Suspend: new(true)},
			Status: batchv1.CronJobStatus{
				Active:           []corev1.ObjectReference{{Name: "nightly-123"}},
				LastScheduleTime: &last,
			},
		},
		&batchv1.CronJob{
			ObjectMeta: metav1.ObjectMeta{Name: "fresh", Namespace: "prod"},
			Spec:       batchv1.CronJobSpec{Schedule: "*/5 * * * *"},
		},
	)

	cronJobs, err := svc.CronJobs(context.Background(), "prod")
	if err != nil {
		t.Fatalf("CronJobs returned error: %v", err)
	}
	if len(cronJobs) != 2 {
		t.Fatalf("CronJobs returned %d items, want 2", len(cronJobs))
	}
	byName := make(map[string]CronJobInfo, len(cronJobs))
	for _, cj := range cronJobs {
		byName[cj.Name] = cj
	}

	if cj := byName["nightly"]; cj.Schedule != "0 2 * * *" || !cj.Suspend || cj.Active != 1 || cj.LastSchedule != "30m" {
		t.Errorf("unexpected cronjob row: %#v", cj)
	}
	// Never scheduled: LastSchedule stays empty rather than rendering a zero time.
	if cj := byName["fresh"]; cj.Suspend || cj.Active != 0 || cj.LastSchedule != "" {
		t.Errorf("unexpected never-run cronjob row: %#v", cj)
	}
}

func TestJobAndCronJobYAMLRestoreTypeMeta(t *testing.T) {
	svc := testService(
		&batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: "backup", Namespace: "prod"}},
		&batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: "nightly", Namespace: "prod"}},
	)

	jobYAML, err := svc.JobYAML(context.Background(), "prod", "backup")
	if err != nil {
		t.Fatalf("JobYAML returned error: %v", err)
	}
	if !strings.Contains(jobYAML, "apiVersion: batch/v1") || !strings.Contains(jobYAML, "kind: Job") {
		t.Errorf("Job YAML missing restored TypeMeta:\n%s", jobYAML)
	}

	cronJobYAML, err := svc.CronJobYAML(context.Background(), "prod", "nightly")
	if err != nil {
		t.Fatalf("CronJobYAML returned error: %v", err)
	}
	if !strings.Contains(cronJobYAML, "apiVersion: batch/v1") || !strings.Contains(cronJobYAML, "kind: CronJob") {
		t.Errorf("CronJob YAML missing restored TypeMeta:\n%s", cronJobYAML)
	}
}

func TestSetCronJobSuspendedChecksUIDAndUpdates(t *testing.T) {
	client := fake.NewSimpleClientset(&batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{Name: "nightly", Namespace: "prod", UID: "cron-uid"},
		Spec:       batchv1.CronJobSpec{Schedule: "0 2 * * *"},
	})
	svc := &Service{clientset: client}

	if err := svc.SetCronJobSuspended(context.Background(), "prod", "nightly", "cron-uid", true); err != nil {
		t.Fatalf("SetCronJobSuspended returned error: %v", err)
	}
	got, err := client.BatchV1().CronJobs("prod").Get(context.Background(), "nightly", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get updated CronJob: %v", err)
	}
	if got.Spec.Suspend == nil || !*got.Spec.Suspend {
		t.Fatalf("spec.suspend = %v, want true", got.Spec.Suspend)
	}

	if err := svc.SetCronJobSuspended(context.Background(), "prod", "nightly", "stale-uid", false); err == nil {
		t.Fatal("SetCronJobSuspended accepted a stale UID")
	}
}

func TestTriggerCronJobCreatesJobFromTemplate(t *testing.T) {
	client := fake.NewSimpleClientset(&batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "nightly",
			Namespace: "prod",
			UID:       "cron-uid",
		},
		Spec: batchv1.CronJobSpec{
			Schedule: "0 2 * * *",
			JobTemplate: batchv1.JobTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels:      map[string]string{"job": "nightly"},
					Annotations: map[string]string{"owner": "ops"},
				},
				Spec: batchv1.JobSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							RestartPolicy: corev1.RestartPolicyNever,
							Containers:    []corev1.Container{{Name: "backup", Image: "backup:v1"}},
						},
					},
				},
			},
		},
	})
	client.PrependReactor("create", "jobs", func(action ktesting.Action) (bool, runtime.Object, error) {
		job := action.(ktesting.CreateAction).GetObject().(*batchv1.Job).DeepCopy()
		job.Name = job.GenerateName + "abcde"
		job.UID = types.UID("job-uid")
		return true, job, nil
	})
	svc := &Service{clientset: client}

	name, err := svc.TriggerCronJob(context.Background(), "prod", "nightly", "cron-uid")
	if err != nil {
		t.Fatalf("TriggerCronJob returned error: %v", err)
	}
	if name != "nightly-manual-abcde" {
		t.Fatalf("created name = %q, want nightly-manual-abcde", name)
	}
	action := client.Actions()[1].(ktesting.CreateAction)
	job := action.GetObject().(*batchv1.Job)
	if job.GenerateName != "nightly-manual-" || job.Labels["job"] != "nightly" || job.Annotations["owner"] != "ops" {
		t.Fatalf("unexpected created Job metadata: %#v", job.ObjectMeta)
	}
	if len(job.Spec.Template.Spec.Containers) != 1 || job.Spec.Template.Spec.Containers[0].Image != "backup:v1" {
		t.Fatalf("CronJob template was not copied: %#v", job.Spec)
	}
}

func TestDeleteJobSetsUIDPrecondition(t *testing.T) {
	client := fake.NewSimpleClientset(&batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: "backup", Namespace: "prod", UID: "job-uid"},
	})
	var seen *metav1.Preconditions
	client.PrependReactor("delete", "jobs", func(action ktesting.Action) (bool, runtime.Object, error) {
		seen = action.(ktesting.DeleteAction).GetDeleteOptions().Preconditions
		return true, nil, nil
	})
	svc := &Service{clientset: client}

	if err := svc.DeleteJob(context.Background(), "prod", "backup", "job-uid"); err != nil {
		t.Fatalf("DeleteJob returned error: %v", err)
	}
	if seen == nil || seen.UID == nil || string(*seen.UID) != "job-uid" {
		t.Fatalf("delete preconditions = %#v, want UID job-uid", seen)
	}
}
