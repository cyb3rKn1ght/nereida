package core

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// This file holds Jobs and CronJobs.

type JobInfo struct {
	Name        string `json:"name"`
	Namespace   string `json:"namespace"`
	UID         string `json:"uid"`
	Status      string `json:"status"`      // Complete | Failed | Suspended | Running
	Completions string `json:"completions"` // succeeded/desired, e.g. "1/1"
	Duration    string `json:"duration"`    // start to completion, or to now while running
	Age         string `json:"age"`
	Suspend     bool   `json:"suspend"` // spec.suspend — drives the suspend/resume toggle
	Context     string `json:"context"`
	Cluster     string `json:"cluster"`
}

// Jobs lists Jobs in the given namespace ("" = all namespaces).
func (s *Service) Jobs(ctx context.Context, namespace string) ([]JobInfo, error) {
	return listMapped(func(cont string) ([]batchv1.Job, string, error) {
		list, err := s.clientset.BatchV1().Jobs(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(j batchv1.Job) JobInfo {
		return JobInfo{
			Name:        j.Name,
			Namespace:   j.Namespace,
			UID:         string(j.UID),
			Status:      string(jobStatus(j)),
			Completions: jobCompletions(j),
			Duration:    jobDuration(j),
			Age:         formatAge(j.CreationTimestamp.Time),
			Suspend:     j.Spec.Suspend != nil && *j.Spec.Suspend,
		}
	})
}

// jobStatus renders the STATUS column.
func jobStatus(j batchv1.Job) JobStatus {
	for _, c := range j.Status.Conditions {
		if c.Status != corev1.ConditionTrue {
			continue
		}
		switch c.Type {
		case batchv1.JobComplete:
			return JobStatusComplete
		case batchv1.JobFailed:
			return JobStatusFailed
		case batchv1.JobSuspended, batchv1.JobFailureTarget, batchv1.JobSuccessCriteriaMet:
			// Intermediate conditions; the STATUS column reflects them via Spec.Suspend or Running.
		}
	}
	if j.Spec.Suspend != nil && *j.Spec.Suspend {
		return JobStatusSuspended
	}
	return JobStatusRunning
}

// jobCompletions renders the COMPLETIONS column as succeeded/desired.
func jobCompletions(j batchv1.Job) string {
	desired := int32(1)
	if j.Spec.Completions != nil {
		desired = *j.Spec.Completions
	}
	return fmt.Sprintf("%d/%d", j.Status.Succeeded, desired)
}

// jobDuration renders the DURATION column.
func jobDuration(j batchv1.Job) string {
	if j.Status.StartTime == nil {
		return ""
	}
	end := time.Now()
	if j.Status.CompletionTime != nil {
		end = j.Status.CompletionTime.Time
	}
	return formatDuration(end.Sub(j.Status.StartTime.Time))
}

type CronJobInfo struct {
	Name         string `json:"name"`
	Namespace    string `json:"namespace"`
	UID          string `json:"uid"`
	Schedule     string `json:"schedule"`
	Suspend      bool   `json:"suspend"`
	Active       int    `json:"active"`       // currently running Jobs it owns
	LastSchedule string `json:"lastSchedule"` // age of the last scheduled run, "" if never
	Age          string `json:"age"`
	Context      string `json:"context"`
	Cluster      string `json:"cluster"`
}

// CronJobs lists CronJobs in the given namespace ("" = all namespaces).
func (s *Service) CronJobs(ctx context.Context, namespace string) ([]CronJobInfo, error) {
	return listMapped(func(cont string) ([]batchv1.CronJob, string, error) {
		list, err := s.clientset.BatchV1().CronJobs(namespace).List(ctx, listPageOptions(cont))
		if err != nil {
			return nil, "", err
		}
		return list.Items, list.Continue, nil
	}, func(cj batchv1.CronJob) CronJobInfo {
		lastSchedule := ""
		if cj.Status.LastScheduleTime != nil {
			lastSchedule = formatAge(cj.Status.LastScheduleTime.Time)
		}
		return CronJobInfo{
			Name:         cj.Name,
			Namespace:    cj.Namespace,
			UID:          string(cj.UID),
			Schedule:     cj.Spec.Schedule,
			Suspend:      cj.Spec.Suspend != nil && *cj.Spec.Suspend,
			Active:       len(cj.Status.Active),
			LastSchedule: lastSchedule,
			Age:          formatAge(cj.CreationTimestamp.Time),
		}
	})
}

// DeleteJob deletes a Job and its managed pods.
func (s *Service) DeleteJob(ctx context.Context, namespace, name, uid string) error {
	return s.clientset.BatchV1().Jobs(namespace).Delete(ctx, name, deleteOptionsForUID(uid))
}

// SetCronJobSuspended updates spec.suspend after verifying the row still identifies the live object.
func (s *Service) SetCronJobSuspended(ctx context.Context, namespace, name, uid string, suspended bool) error {
	cj, err := s.clientset.BatchV1().CronJobs(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if err = ensureUID("cronjob", name, uid, string(cj.UID)); err != nil {
		return err
	}
	currentlySuspended := cj.Spec.Suspend != nil && *cj.Spec.Suspend
	if currentlySuspended == suspended {
		return nil
	}
	cj = cj.DeepCopy()
	suspendValue := suspended
	cj.Spec.Suspend = &suspendValue
	_, err = s.clientset.BatchV1().CronJobs(namespace).Update(ctx, cj, metav1.UpdateOptions{})
	return err
}

// SetJobSuspended sets spec.suspend on a Job (kept since Kubernetes 1.21).
// Suspending a running Job deletes its active pods; resuming recreates them.
func (s *Service) SetJobSuspended(ctx context.Context, namespace, name, uid string, suspended bool) error {
	j, err := s.clientset.BatchV1().Jobs(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	if err = ensureUID("job", name, uid, string(j.UID)); err != nil {
		return err
	}
	currentlySuspended := j.Spec.Suspend != nil && *j.Spec.Suspend
	if currentlySuspended == suspended {
		return nil
	}
	j = j.DeepCopy()
	suspendValue := suspended
	j.Spec.Suspend = &suspendValue
	_, err = s.clientset.BatchV1().Jobs(namespace).Update(ctx, j, metav1.UpdateOptions{})
	return err
}

// TriggerCronJob creates a standalone Job from the CronJob's current job template.
func (s *Service) TriggerCronJob(ctx context.Context, namespace, name, uid string) (string, error) {
	cj, err := s.clientset.BatchV1().CronJobs(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	if err = ensureUID("cronjob", name, uid, string(cj.UID)); err != nil {
		return "", err
	}
	prefix := cj.Name + "-manual-"
	// Generated names append five random characters and must fit the DNS label limit.
	if len(prefix) > 58 {
		prefix = strings.TrimRight(prefix[:57], "-") + "-"
	}
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: prefix,
			Namespace:    cj.Namespace,
			Labels:       copyStringMap(cj.Spec.JobTemplate.Labels),
			Annotations:  copyStringMap(cj.Spec.JobTemplate.Annotations),
		},
		Spec: *cj.Spec.JobTemplate.Spec.DeepCopy(),
	}
	created, err := s.clientset.BatchV1().Jobs(namespace).Create(ctx, job, metav1.CreateOptions{})
	if err != nil {
		return "", err
	}
	return created.Name, nil
}

func copyStringMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	maps.Copy(out, in)
	return out
}
