// Package core implements Kubernetes operations independently of any UI.
//
// Its services and DTOs can be shared by desktop, CLI, or other frontends.
package core

import (
	"fmt"
	"time"
)

// PodInfo is the UI-agnostic view of a Kubernetes pod that every front end consumes.
//
// The json tags exist purely so the Wails adapter can serialize it across the Go<->JS boundary.
type PodInfo struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	UID       string `json:"uid"`
	Status    string `json:"status"`
	Ready     string `json:"ready"`
	Restarts  int32  `json:"restarts"`
	// LastState summarizes the most recent prior container termination, e.g.
	// "OOMKilled (5m ago)". Empty when no container has terminated before.
	LastState string `json:"lastState"`
	// LastStateAgeSeconds is how long ago that termination finished, so UIs can
	// de-emphasize stale crashes. 0 when LastState is empty or undated.
	LastStateAgeSeconds int64 `json:"lastStateAgeSeconds"`
	Age       string `json:"age"`
	NodeName  string `json:"nodeName"`
	PodIP     string `json:"podIP"`
	// Effective pod-level resource limits, summed from spec.containers[].resources.
	CPULimitMilli int64 `json:"cpuLimitMilli"`
	MemLimitBytes int64 `json:"memLimitBytes"`
	// Context/Cluster identify which cluster this row came from in a merged multi-cluster view.
	Context string `json:"context"`
	Cluster string `json:"cluster"`
}

type ContainerResources struct {
	Name            string `json:"name"`
	CPURequestMilli int64  `json:"cpuRequestMilli"`
	CPULimitMilli   int64  `json:"cpuLimitMilli"`
	MemRequestBytes int64  `json:"memRequestBytes"`
	MemLimitBytes   int64  `json:"memLimitBytes"`
}

// ContextInfo is one kubeconfig context the UI can switch to.
type ContextInfo struct {
	Name      string `json:"name"`
	Cluster   string `json:"cluster"`
	Namespace string `json:"namespace"`
	Current   bool   `json:"current"`
}

// formatAge renders a pod's age the way kubectl does (e.g. "3d", "5h", "12m").
func formatAge(t time.Time) string {
	return formatDuration(time.Since(t))
}

// formatDuration renders an elapsed duration in kubectl's single-unit style.
func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d.Hours() >= 24:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	case d.Hours() >= 1:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d.Minutes() >= 1:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%ds", int(d.Seconds()))
}
