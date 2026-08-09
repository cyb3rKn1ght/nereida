package core

// JobStatus is the value rendered into JobInfo.Status. Unlike a pod's status —
// which can surface arbitrary Kubernetes phase and container-reason strings —
// a Job's STATUS column is a closed set, so it gets a real enum.
type JobStatus string

const (
	JobStatusComplete  JobStatus = "Complete"
	JobStatusFailed    JobStatus = "Failed"
	JobStatusSuspended JobStatus = "Suspended"
	JobStatusRunning   JobStatus = "Running"
)

// NodeStatus is the kubectl-style base of NodeInfo.Status. nodeStatus may append
// a ",SchedulingDisabled" suffix for a cordoned node, so the rendered column is
// not always one of these values verbatim.
type NodeStatus string

const (
	NodeStatusReady    NodeStatus = "Ready"
	NodeStatusNotReady NodeStatus = "NotReady"
	NodeStatusUnknown  NodeStatus = "Unknown"
	// NodeStatusSchedulingDisabled is appended (not a base value) for a cordoned node.
	NodeStatusSchedulingDisabled NodeStatus = "SchedulingDisabled"
)

// podStatusTerminating is the one fixed token podDisplayStatus emits. Its other
// values come straight from the Kubernetes API (pod phase, container waiting and
// terminated reasons) and are intentionally open-ended, so they are not enumerated.
const podStatusTerminating = "Terminating"
