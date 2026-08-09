package core

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv1 "k8s.io/api/autoscaling/v1"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/metadata"
	metadatafake "k8s.io/client-go/metadata/fake"
	ktesting "k8s.io/client-go/testing"
)

func testService(objects ...runtime.Object) *Service {
	return &Service{
		clientset:        fake.NewSimpleClientset(objects...),
		metadataClient:   fakeMetadataClient(objects...),
		defaultNamespace: "prod",
	}
}

// fakeMetadataClient seeds metadata-only Secrets.
func fakeMetadataClient(objects ...runtime.Object) metadata.Interface {
	scheme := runtime.NewScheme()
	_ = metav1.AddMetaToScheme(scheme)
	var metaObjs []runtime.Object
	for _, o := range objects {
		if sec, ok := o.(*corev1.Secret); ok {
			metaObjs = append(metaObjs, &metav1.PartialObjectMetadata{
				TypeMeta:   metav1.TypeMeta{APIVersion: "v1", Kind: "Secret"},
				ObjectMeta: *sec.ObjectMeta.DeepCopy(),
			})
		}
	}
	return metadatafake.NewSimpleMetadataClient(scheme, metaObjs...)
}

func TestPodsMapsContainerReadinessRestartsAndDisplayStatus(t *testing.T) {
	now := time.Now()
	svc := testService(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "web",
			Namespace:         "prod",
			UID:               types.UID("pod-uid"),
			CreationTimestamp: metav1.NewTime(now.Add(-5 * time.Minute)),
		},
		Spec: corev1.PodSpec{
			NodeName: "worker-1",
			Containers: []corev1.Container{
				{Name: "app"},
				{Name: "sidecar"},
			},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			PodIP: "10.0.0.12",
			ContainerStatuses: []corev1.ContainerStatus{
				{Name: "app", Ready: true, RestartCount: 2},
				{
					Name:         "sidecar",
					Ready:        false,
					RestartCount: 1,
					State: corev1.ContainerState{
						Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"},
					},
				},
			},
		},
	})

	pods, err := svc.Pods(context.Background(), "prod")
	if err != nil {
		t.Fatalf("Pods returned error: %v", err)
	}
	if len(pods) != 1 {
		t.Fatalf("Pods returned %d items, want 1", len(pods))
	}

	got := pods[0]
	if got.Name != "web" || got.Namespace != "prod" || got.UID != "pod-uid" {
		t.Fatalf("unexpected pod identity: %#v", got)
	}
	if got.Ready != "1/2" {
		t.Fatalf("Ready = %q, want 1/2", got.Ready)
	}
	if got.Restarts != 3 {
		t.Fatalf("Restarts = %d, want 3", got.Restarts)
	}
	if got.Status != "CrashLoopBackOff" {
		t.Fatalf("Status = %q, want CrashLoopBackOff", got.Status)
	}
	if got.NodeName != "worker-1" || got.PodIP != "10.0.0.12" {
		t.Fatalf("unexpected placement fields: %#v", got)
	}
}

func TestPodLastStateShowsMostRecentTermination(t *testing.T) {
	now := time.Now()
	svc := testService(
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "recovered", Namespace: "prod"},
			Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app"}, {Name: "sidecar"}}},
			Status: corev1.PodStatus{
				Phase: corev1.PodRunning,
				ContainerStatuses: []corev1.ContainerStatus{
					{
						// Older crash: plain non-zero exit.
						Name: "sidecar", Ready: true, RestartCount: 1,
						State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
						LastTerminationState: corev1.ContainerState{
							Terminated: &corev1.ContainerStateTerminated{
								ExitCode:   1,
								FinishedAt: metav1.NewTime(now.Add(-30 * time.Minute)),
							},
						},
					},
					{
						// Most recent crash wins: OOMKilled 5 minutes ago.
						Name: "app", Ready: true, RestartCount: 2,
						State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
						LastTerminationState: corev1.ContainerState{
							Terminated: &corev1.ContainerStateTerminated{
								Reason:     "OOMKilled",
								ExitCode:   137,
								FinishedAt: metav1.NewTime(now.Add(-5 * time.Minute)),
							},
						},
					},
				},
			},
		},
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "healthy", Namespace: "prod"},
			Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app"}}},
			Status: corev1.PodStatus{
				Phase: corev1.PodRunning,
				ContainerStatuses: []corev1.ContainerStatus{
					{Name: "app", Ready: true},
				},
			},
		},
	)

	pods, err := svc.Pods(context.Background(), "prod")
	if err != nil {
		t.Fatalf("Pods returned error: %v", err)
	}
	byName := map[string]PodInfo{}
	for _, p := range pods {
		byName[p.Name] = p
	}
	// The recovered pod still reads Running, so LastState is the only row-level
	// trace of the crash.
	if byName["recovered"].Status != "Running" {
		t.Fatalf("recovered Status = %q, want Running", byName["recovered"].Status)
	}
	if got := byName["recovered"].LastState; got != "OOMKilled (5m ago)" {
		t.Fatalf("recovered LastState = %q, want OOMKilled (5m ago)", got)
	}
	if got := byName["recovered"].LastStateAgeSeconds; got < 295 || got > 310 {
		t.Fatalf("recovered LastStateAgeSeconds = %d, want ~300", got)
	}
	if got := byName["healthy"].LastState; got != "" {
		t.Fatalf("healthy LastState = %q, want empty", got)
	}
	if got := byName["healthy"].LastStateAgeSeconds; got != 0 {
		t.Fatalf("healthy LastStateAgeSeconds = %d, want 0", got)
	}
}

func TestPodLastStateFallsBackToSignalAndExitCode(t *testing.T) {
	now := metav1.NewTime(time.Now().Add(-2 * time.Minute))
	cases := []struct {
		name string
		term corev1.ContainerStateTerminated
		want string
	}{
		{"signal", corev1.ContainerStateTerminated{Signal: 9, FinishedAt: now}, "Signal:9 (2m ago)"},
		{"exitCode", corev1.ContainerStateTerminated{ExitCode: 1, FinishedAt: now}, "ExitCode:1 (2m ago)"},
		{"noTimestamp", corev1.ContainerStateTerminated{Reason: "Error"}, "Error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			term := tc.term
			pod := corev1.Pod{
				Status: corev1.PodStatus{
					ContainerStatuses: []corev1.ContainerStatus{
						{Name: "app", LastTerminationState: corev1.ContainerState{Terminated: &term}},
					},
				},
			}
			got, age := podLastState(pod)
			if got != tc.want {
				t.Fatalf("podLastState = %q, want %q", got, tc.want)
			}
			// Only the undated case carries no age.
			if tc.name == "noTimestamp" && age != 0 {
				t.Fatalf("podLastState age = %d, want 0 for undated termination", age)
			}
			if tc.name != "noTimestamp" && age <= 0 {
				t.Fatalf("podLastState age = %d, want > 0", age)
			}
		})
	}
}

func TestPodLogContainersIncludesRegularInitAndEphemeral(t *testing.T) {
	svc := testService(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"},
		Spec: corev1.PodSpec{
			Containers:     []corev1.Container{{Name: "app"}, {Name: "sidecar"}},
			InitContainers: []corev1.Container{{Name: "migrate"}},
			EphemeralContainers: []corev1.EphemeralContainer{{
				EphemeralContainerCommon: corev1.EphemeralContainerCommon{Name: "debugger"},
			}},
		},
	})

	got, err := svc.PodLogContainers(context.Background(), "prod", "web")
	if err != nil {
		t.Fatalf("PodLogContainers returned error: %v", err)
	}
	want := []PodLogContainer{
		{Name: "app", Kind: "container"},
		{Name: "sidecar", Kind: "container"},
		{Name: "migrate", Kind: "init"},
		{Name: "debugger", Kind: "ephemeral"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("PodLogContainers mismatch (-want +got):\n%s", diff)
	}

	execNames, err := svc.PodContainers(context.Background(), "prod", "web")
	if err != nil {
		t.Fatalf("PodContainers returned error: %v", err)
	}
	if diff := cmp.Diff([]string{"app", "sidecar"}, execNames); diff != "" {
		t.Fatalf("PodContainers (exec targets) should list regular containers only (-want +got):\n%s", diff)
	}
}

func TestPodsReportEffectiveLimitsOnlyWhenEveryContainerCaps(t *testing.T) {
	lim := func(cpu, mem string) corev1.ResourceRequirements {
		return corev1.ResourceRequirements{Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse(cpu),
			corev1.ResourceMemory: resource.MustParse(mem),
		}}
	}
	svc := testService(
		// Every container caps both resources → pod limit is the sum.
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "bounded", Namespace: "prod"},
			Spec: corev1.PodSpec{Containers: []corev1.Container{
				{Name: "app", Resources: lim("100m", "128Mi")},
				{Name: "side", Resources: lim("200m", "256Mi")},
			}},
		},
		// One container leaves CPU uncapped → pod CPU is unbounded (0).
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "partial", Namespace: "prod"},
			Spec: corev1.PodSpec{Containers: []corev1.Container{
				{Name: "app", Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{
					corev1.ResourceMemory: resource.MustParse("128Mi"),
				}}},
				{Name: "side", Resources: lim("200m", "256Mi")},
			}},
		},
	)

	pods, err := svc.Pods(context.Background(), "prod")
	if err != nil {
		t.Fatalf("Pods returned error: %v", err)
	}
	byName := map[string]PodInfo{}
	for _, p := range pods {
		byName[p.Name] = p
	}

	if b := byName["bounded"]; b.CPULimitMilli != 300 || b.MemLimitBytes != 384*1024*1024 {
		t.Fatalf("bounded limits = %dm / %dB, want 300m / %dB", b.CPULimitMilli, b.MemLimitBytes, 384*1024*1024)
	}
	if p := byName["partial"]; p.CPULimitMilli != 0 || p.MemLimitBytes != 384*1024*1024 {
		t.Fatalf("partial limits = %dm / %dB, want 0m / %dB (cpu unbounded)", p.CPULimitMilli, p.MemLimitBytes, 384*1024*1024)
	}
}

func TestPodResourcesBreakDownRequestsAndLimitsPerContainer(t *testing.T) {
	svc := testService(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"},
		Spec: corev1.PodSpec{Containers: []corev1.Container{
			{
				Name: "app",
				Resources: corev1.ResourceRequirements{
					Requests: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("50m"),
						corev1.ResourceMemory: resource.MustParse("64Mi"),
					},
					Limits: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("500m"),
						corev1.ResourceMemory: resource.MustParse("512Mi"),
					},
				},
			},
			// Fully unset container → all zeros (rendered as dashes by the UI).
			{Name: "side"},
		}},
	})

	res, err := svc.PodResources(context.Background(), "prod", "web")
	if err != nil {
		t.Fatalf("PodResources returned error: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("PodResources returned %d containers, want 2", len(res))
	}
	app := res[0]
	if app.Name != "app" || app.CPURequestMilli != 50 || app.CPULimitMilli != 500 {
		t.Fatalf("unexpected app cpu: %#v", app)
	}
	if app.MemRequestBytes != 64*1024*1024 || app.MemLimitBytes != 512*1024*1024 {
		t.Fatalf("unexpected app mem: %#v", app)
	}
	if side := res[1]; side.Name != "side" || side.CPURequestMilli != 0 || side.CPULimitMilli != 0 || side.MemRequestBytes != 0 || side.MemLimitBytes != 0 {
		t.Fatalf("unset container should be all zeros: %#v", side)
	}
}

func TestPodPortsMapsDeclaredContainerPorts(t *testing.T) {
	svc := testService(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name: "app",
					Ports: []corev1.ContainerPort{
						{Name: "http", ContainerPort: 8080, Protocol: corev1.ProtocolTCP},
					},
				},
				{
					Name: "metrics",
					Ports: []corev1.ContainerPort{
						{Name: "prom", ContainerPort: 9090, Protocol: corev1.ProtocolTCP},
					},
				},
			},
		},
	})

	ports, err := svc.PodPorts(context.Background(), "prod", "web")
	if err != nil {
		t.Fatalf("PodPorts returned error: %v", err)
	}
	if len(ports) != 2 {
		t.Fatalf("PodPorts returned %d ports, want 2", len(ports))
	}
	if ports[0].Container != "app" || ports[0].Name != "http" || ports[0].Port != 8080 || ports[0].Protocol != "TCP" {
		t.Fatalf("unexpected first port: %#v", ports[0])
	}
	if ports[1].Container != "metrics" || ports[1].Name != "prom" || ports[1].Port != 9090 || ports[1].Protocol != "TCP" {
		t.Fatalf("unexpected second port: %#v", ports[1])
	}
}

func TestDeploymentsMapsReplicasAndImage(t *testing.T) {
	svc := testService(&appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "api",
			Namespace:         "prod",
			UID:               types.UID("dep-uid"),
			CreationTimestamp: metav1.NewTime(time.Now().Add(-2 * time.Hour)),
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: new(int32(3)),
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{{Name: "api", Image: "example/api:v1"}},
				},
			},
		},
		Status: appsv1.DeploymentStatus{
			ReadyReplicas:     2,
			UpdatedReplicas:   3,
			AvailableReplicas: 2,
		},
	})

	deployments, err := svc.Deployments(context.Background(), "prod")
	if err != nil {
		t.Fatalf("Deployments returned error: %v", err)
	}
	if len(deployments) != 1 {
		t.Fatalf("Deployments returned %d items, want 1", len(deployments))
	}

	// Compare the whole row at once: a field-by-field diff names exactly what diverged.
	want := DeploymentInfo{
		Name: "api", Namespace: "prod", UID: "dep-uid",
		Ready: "2/3", UpToDate: 3, Available: 2, Replicas: 3,
		Image: "example/api:v1",
	}
	if diff := cmp.Diff(want, deployments[0], cmpopts.IgnoreFields(DeploymentInfo{}, "Age")); diff != "" {
		t.Errorf("deployment row mismatch (-want +got):\n%s", diff)
	}
}

func TestResourcesMapKubectlLikeColumns(t *testing.T) {
	svc := testService(
		&corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"},
			Spec: corev1.ServiceSpec{
				Type:      corev1.ServiceTypeLoadBalancer,
				ClusterIP: "10.96.0.10",
				Ports: []corev1.ServicePort{
					{Port: 80, NodePort: 30080, Protocol: corev1.ProtocolTCP},
				},
			},
		},
		&corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: "settings", Namespace: "prod"},
			Data:       map[string]string{"app": "nereida"},
			BinaryData: map[string][]byte{"cert": []byte("data")},
		},
		&appsv1.StatefulSet{
			ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "prod"},
			Spec: appsv1.StatefulSetSpec{
				Replicas: new(int32(2)),
				Template: corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{{Name: "db", Image: "postgres:16"}},
					},
				},
			},
			Status: appsv1.StatefulSetStatus{ReadyReplicas: 1},
		},
		&appsv1.DaemonSet{
			ObjectMeta: metav1.ObjectMeta{Name: "agent", Namespace: "prod"},
			Spec: appsv1.DaemonSetSpec{
				Template: corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{{Name: "agent", Image: "fluentd:1.17"}},
					},
				},
			},
			Status: appsv1.DaemonSetStatus{
				DesiredNumberScheduled: 3,
				CurrentNumberScheduled: 3,
				NumberReady:            2,
				UpdatedNumberScheduled: 3,
				NumberAvailable:        2,
			},
		},
		&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "tls", Namespace: "prod"},
			Type:       corev1.SecretTypeTLS,
			Data:       map[string][]byte{"tls.crt": []byte("c"), "tls.key": []byte("k")},
		},
	)

	// One subtest per resource so a failure localizes to the kind.
	t.Run("Services", func(t *testing.T) {
		services, err := svc.Services(context.Background(), "prod")
		if err != nil {
			t.Fatalf("Services returned error: %v", err)
		}
		if len(services) != 1 {
			t.Fatalf("Services returned %d items, want 1", len(services))
		}
		if services[0].ExternalIP != "<pending>" || services[0].Ports != "80:30080/TCP" {
			t.Errorf("unexpected service row: %#v", services[0])
		}
	})

	t.Run("ConfigMaps", func(t *testing.T) {
		configMaps, err := svc.ConfigMaps(context.Background(), "prod")
		if err != nil {
			t.Fatalf("ConfigMaps returned error: %v", err)
		}
		if len(configMaps) != 1 {
			t.Fatalf("ConfigMaps returned %d items, want 1", len(configMaps))
		}
		if configMaps[0].Keys != 2 {
			t.Errorf("Keys = %d, want 2", configMaps[0].Keys)
		}
	})

	t.Run("StatefulSets", func(t *testing.T) {
		statefulSets, err := svc.StatefulSets(context.Background(), "prod")
		if err != nil {
			t.Fatalf("StatefulSets returned error: %v", err)
		}
		if len(statefulSets) != 1 {
			t.Fatalf("StatefulSets returned %d items, want 1", len(statefulSets))
		}
		if statefulSets[0].Ready != "1/2" || statefulSets[0].Image != "postgres:16" {
			t.Errorf("unexpected statefulset row: %#v", statefulSets[0])
		}
	})

	t.Run("DaemonSets", func(t *testing.T) {
		daemonSets, err := svc.DaemonSets(context.Background(), "prod")
		if err != nil {
			t.Fatalf("DaemonSets returned error: %v", err)
		}
		if len(daemonSets) != 1 {
			t.Fatalf("DaemonSets returned %d items, want 1", len(daemonSets))
		}
		if ds := daemonSets[0]; ds.Desired != 3 || ds.Ready != 2 || ds.Image != "fluentd:1.17" {
			t.Errorf("unexpected daemonset row: %#v", ds)
		}
	})

	t.Run("Secrets", func(t *testing.T) {
		secrets, err := svc.Secrets(context.Background(), "prod")
		if err != nil {
			t.Fatalf("Secrets returned error: %v", err)
		}
		if len(secrets) != 1 {
			t.Fatalf("Secrets returned %d items, want 1", len(secrets))
		}
		// Secrets are listed metadata-only, so the row carries just identity + age.
		if sec := secrets[0]; sec.Name != "tls" || sec.Namespace != "prod" {
			t.Errorf("unexpected secret row: %#v", sec)
		}
	})
}

func TestNodesMapStatusRolesAndWideColumns(t *testing.T) {
	svc := testService(&corev1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "worker-1",
			UID:               "node-uid",
			CreationTimestamp: metav1.NewTime(time.Now().Add(-3 * time.Hour)),
			Labels: map[string]string{
				"node-role.kubernetes.io/worker":        "",
				"node-role.kubernetes.io/control-plane": "",
			},
		},
		// Cordoned (unschedulable) → ",SchedulingDisabled" suffix.
		Spec: corev1.NodeSpec{Unschedulable: true},
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{
				{Type: corev1.NodeMemoryPressure, Status: corev1.ConditionFalse},
				{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
			},
			Addresses: []corev1.NodeAddress{
				{Type: corev1.NodeHostName, Address: "worker-1"},
				{Type: corev1.NodeInternalIP, Address: "10.0.0.5"},
			},
			NodeInfo: corev1.NodeSystemInfo{
				KubeletVersion:          "v1.29.2",
				OSImage:                 "Ubuntu 22.04",
				KernelVersion:           "5.15.0-generic",
				ContainerRuntimeVersion: "containerd://1.7.0",
			},
		},
	})

	nodes, err := svc.Nodes(context.Background())
	if err != nil {
		t.Fatalf("Nodes returned error: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("Nodes returned %d items, want 1", len(nodes))
	}

	// Whole-row diff: Status carries the ",SchedulingDisabled" cordon suffix and Roles are sorted+comma-joined.
	want := NodeInfo{
		Name:             "worker-1",
		UID:              "node-uid",
		Unschedulable:    true,
		Status:           "Ready,SchedulingDisabled",
		Roles:            "control-plane,worker",
		Version:          "v1.29.2",
		InternalIP:       "10.0.0.5",
		OSImage:          "Ubuntu 22.04",
		KernelVersion:    "5.15.0-generic",
		ContainerRuntime: "containerd://1.7.0",
	}
	if diff := cmp.Diff(want, nodes[0], cmpopts.IgnoreFields(NodeInfo{}, "Age")); diff != "" {
		t.Errorf("node row mismatch (-want +got):\n%s", diff)
	}
}

func TestNodePressureListsActiveConditionsInFixedOrder(t *testing.T) {
	svc := testService(
		&corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: "stressed"},
			Status: corev1.NodeStatus{
				// Declared out of render order on purpose.
				Conditions: []corev1.NodeCondition{
					{Type: corev1.NodeDiskPressure, Status: corev1.ConditionTrue},
					{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
					{Type: corev1.NodeMemoryPressure, Status: corev1.ConditionTrue},
					{Type: corev1.NodePIDPressure, Status: corev1.ConditionFalse},
				},
			},
		},
		&corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: "calm"},
			Status: corev1.NodeStatus{
				Conditions: []corev1.NodeCondition{
					{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
					{Type: corev1.NodeMemoryPressure, Status: corev1.ConditionFalse},
				},
			},
		},
	)

	nodes, err := svc.Nodes(context.Background())
	if err != nil {
		t.Fatalf("Nodes returned error: %v", err)
	}
	byName := map[string]NodeInfo{}
	for _, n := range nodes {
		byName[n.Name] = n
	}
	if got := byName["stressed"].Pressure; got != "MemoryPressure,DiskPressure" {
		t.Fatalf("stressed Pressure = %q, want MemoryPressure,DiskPressure", got)
	}
	if got := byName["calm"].Pressure; got != "" {
		t.Fatalf("calm Pressure = %q, want empty", got)
	}
}

func TestNodeStatusReflectsReadyCondition(t *testing.T) {
	svc := testService(
		&corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: "ready"},
			Status: corev1.NodeStatus{
				Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}},
			},
		},
		&corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: "down"},
			Status: corev1.NodeStatus{
				Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionFalse}},
			},
		},
		// No Ready condition at all → "Unknown", and "<none>" roles.
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "mystery"}},
	)

	nodes, err := svc.Nodes(context.Background())
	if err != nil {
		t.Fatalf("Nodes returned error: %v", err)
	}
	byName := map[string]NodeInfo{}
	for _, n := range nodes {
		byName[n.Name] = n
	}
	if byName["ready"].Status != "Ready" {
		t.Fatalf("ready node Status = %q, want Ready", byName["ready"].Status)
	}
	if byName["down"].Status != "NotReady" {
		t.Fatalf("down node Status = %q, want NotReady", byName["down"].Status)
	}
	if byName["mystery"].Status != "Unknown" {
		t.Fatalf("mystery node Status = %q, want Unknown", byName["mystery"].Status)
	}
	if byName["mystery"].Roles != "<none>" {
		t.Fatalf("mystery node Roles = %q, want <none>", byName["mystery"].Roles)
	}
}

func TestNodeYAMLRestoresTypeMeta(t *testing.T) {
	svc := testService(&corev1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name:          "worker-1",
			ManagedFields: []metav1.ManagedFieldsEntry{{Manager: "kubelet"}},
		},
	})

	out, err := svc.NodeYAML(context.Background(), "worker-1")
	if err != nil {
		t.Fatalf("NodeYAML returned error: %v", err)
	}
	if !strings.Contains(out, "apiVersion: v1") || !strings.Contains(out, "kind: Node") {
		t.Fatalf("YAML did not include restored TypeMeta:\n%s", out)
	}
	if strings.Contains(out, "managedFields") {
		t.Fatalf("YAML should omit managedFields:\n%s", out)
	}
}

func TestServiceEndpointsFlattensReadyAndNotReadyAddresses(t *testing.T) {
	svc := testService(&discoveryv1.EndpointSlice{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "api-abc12",
			Namespace: "prod",
			Labels:    map[string]string{discoveryv1.LabelServiceName: "api"},
		},
		AddressType: discoveryv1.AddressTypeIPv4,
		Ports: []discoveryv1.EndpointPort{{
			Name:     new("http"),
			Port:     new(int32(8080)),
			Protocol: new(corev1.ProtocolTCP),
		}},
		Endpoints: []discoveryv1.Endpoint{
			{
				Addresses:  []string{"10.0.0.12"},
				Conditions: discoveryv1.EndpointConditions{Ready: new(true)},
				NodeName:   new("worker-1"),
				TargetRef:  &corev1.ObjectReference{Kind: "Pod", Name: "web-abc"},
			},
			{
				Addresses:  []string{"10.0.0.13"},
				Conditions: discoveryv1.EndpointConditions{Ready: new(false)},
				TargetRef:  &corev1.ObjectReference{Kind: "Pod", Name: "web-xyz"},
			},
		},
	})

	eps, err := svc.ServiceEndpoints(context.Background(), "prod", "api")
	if err != nil {
		t.Fatalf("ServiceEndpoints returned error: %v", err)
	}
	if len(eps) != 2 {
		t.Fatalf("ServiceEndpoints returned %d rows, want 2", len(eps))
	}
	ready := eps[0]
	if ready.Address != "10.0.0.12" || !ready.Ready || ready.Target != "Pod/web-abc" {
		t.Fatalf("unexpected ready endpoint: %#v", ready)
	}
	if ready.NodeName != "worker-1" || ready.Ports != "http:8080/TCP" {
		t.Fatalf("unexpected ready endpoint detail: %#v", ready)
	}
	notReady := eps[1]
	if notReady.Address != "10.0.0.13" || notReady.Ready || notReady.Target != "Pod/web-xyz" {
		t.Fatalf("unexpected not-ready endpoint: %#v", notReady)
	}
}

func TestServiceEndpointsMissingReturnsEmpty(t *testing.T) {
	svc := testService() // no EndpointSlices seeded

	eps, err := svc.ServiceEndpoints(context.Background(), "prod", "headless")
	if err != nil {
		t.Fatalf("ServiceEndpoints returned error for a service with no slices: %v", err)
	}
	if len(eps) != 0 {
		t.Fatalf("ServiceEndpoints = %#v, want empty", eps)
	}
}

func TestEventsAreSortedNewestFirstAndScopedByUID(t *testing.T) {
	older := metav1.NewTime(time.Now().Add(-10 * time.Minute))
	newer := metav1.NewTime(time.Now().Add(-1 * time.Minute))
	svc := testService(
		&corev1.Event{
			ObjectMeta:     metav1.ObjectMeta{Name: "old", Namespace: "prod"},
			InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "web", UID: types.UID("pod-uid")},
			Type:           corev1.EventTypeNormal,
			Reason:         "Pulled",
			Message:        "pulled image",
			Count:          1,
			LastTimestamp:  older,
		},
		&corev1.Event{
			ObjectMeta:     metav1.ObjectMeta{Name: "new", Namespace: "prod"},
			InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "web", UID: types.UID("pod-uid")},
			Type:           corev1.EventTypeWarning,
			Reason:         "BackOff",
			Message:        "back-off restarting failed container",
			Count:          3,
			LastTimestamp:  newer,
		},
	)

	events, err := svc.Events(context.Background(), "prod", "web", "Pod", "pod-uid")
	if err != nil {
		t.Fatalf("Events returned error: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("Events returned %d items, want 2", len(events))
	}
	if events[0].Reason != "BackOff" || events[1].Reason != "Pulled" {
		t.Fatalf("events not sorted newest first: %#v", events)
	}

	// Find the events List action rather than assuming it's Actions()[0] with an unchecked type-assert.
	var listAction ktesting.ListAction
	for _, a := range svc.clientset.(*fake.Clientset).Actions() {
		if la, ok := a.(ktesting.ListAction); ok && a.GetResource().Resource == "events" {
			listAction = la
			break
		}
	}
	if listAction == nil {
		t.Fatal("no List action recorded for events")
	}
	selector := listAction.GetListRestrictions().Fields.String()
	if !strings.Contains(selector, "involvedObject.name=web") || !strings.Contains(selector, "involvedObject.uid=pod-uid") {
		t.Fatalf("Events used selector %q, want name and uid filters", selector)
	}
}

func TestYAMLClearsManagedFieldsAndRestoresTypeMeta(t *testing.T) {
	svc := testService(&corev1.Pod{
		TypeMeta: metav1.TypeMeta{APIVersion: "ignored", Kind: "Ignored"},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "web",
			Namespace: "prod",
			ManagedFields: []metav1.ManagedFieldsEntry{
				{Manager: "controller"},
			},
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{
				Name:  "app",
				Image: "nginx",
				Resources: corev1.ResourceRequirements{
					Limits: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m")},
				},
			}},
		},
	})

	out, err := svc.PodYAML(context.Background(), "prod", "web")
	if err != nil {
		t.Fatalf("PodYAML returned error: %v", err)
	}
	if !strings.Contains(out, "apiVersion: v1") || !strings.Contains(out, "kind: Pod") {
		t.Fatalf("YAML did not include restored TypeMeta:\n%s", out)
	}
	if strings.Contains(out, "managedFields") {
		t.Fatalf("YAML should omit managedFields:\n%s", out)
	}
}

func TestSecretYAMLRedactsDataValues(t *testing.T) {
	svc := testService(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "tls", Namespace: "prod"},
		Type:       corev1.SecretTypeTLS,
		Data: map[string][]byte{
			"tls.crt": []byte("super-secret-cert"),
			"tls.key": []byte("super-secret-key"),
		},
	})

	out, err := svc.SecretYAML(context.Background(), "prod", "tls")
	if err != nil {
		t.Fatalf("SecretYAML returned error: %v", err)
	}
	if !strings.Contains(out, "kind: Secret") || !strings.Contains(out, "tls.crt") {
		t.Fatalf("YAML missing kind or data keys:\n%s", out)
	}
	// The keys stay visible; the values must be redacted. "<redacted>" is base64 encoded by the marshaller.
	if strings.Contains(out, "super-secret") {
		t.Fatalf("SecretYAML leaked a data value:\n%s", out)
	}
}

// kubectl apply stores the full manifest.
func TestSecretYAMLRedactsLastAppliedConfigAnnotation(t *testing.T) {
	lastApplied := `{"apiVersion":"v1","kind":"Secret","data":{"tls.crt":"super-secret-cert","tls.key":"super-secret-key"},"metadata":{"name":"tls","namespace":"prod"}}`
	svc := testService(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "tls",
			Namespace: "prod",
			Annotations: map[string]string{
				corev1.LastAppliedConfigAnnotation: lastApplied,
				"keep-me":                          "harmless",
			},
		},
		Type: corev1.SecretTypeTLS,
		Data: map[string][]byte{
			"tls.crt": []byte("super-secret-cert"),
			"tls.key": []byte("super-secret-key"),
		},
	})

	out, err := svc.SecretYAML(context.Background(), "prod", "tls")
	if err != nil {
		t.Fatalf("SecretYAML returned error: %v", err)
	}
	if strings.Contains(out, corev1.LastAppliedConfigAnnotation) {
		t.Fatalf("SecretYAML kept the last-applied-configuration annotation:\n%s", out)
	}
	if strings.Contains(out, "super-secret") {
		t.Fatalf("SecretYAML leaked secret data via an annotation:\n%s", out)
	}
	// Annotation keys stay visible, but their values are masked too.
	if !strings.Contains(out, "keep-me") {
		t.Fatalf("SecretYAML dropped the annotation key:\n%s", out)
	}
	if strings.Contains(out, "harmless") {
		t.Fatalf("SecretYAML exposed an annotation value; it must be redacted:\n%s", out)
	}
}

// The GUI-only reveal path: values in the clear, text lifted into stringData.
func TestSecretYAMLUnredactedShowsValues(t *testing.T) {
	lastApplied := `{"apiVersion":"v1","kind":"Secret","metadata":{"name":"tls","namespace":"prod"}}`
	svc := testService(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "tls",
			Namespace: "prod",
			Annotations: map[string]string{
				corev1.LastAppliedConfigAnnotation: lastApplied,
				"keep-me":                          "harmless",
			},
		},
		Type: corev1.SecretTypeTLS,
		Data: map[string][]byte{
			"tls.crt": []byte("super-secret-cert"),
			"binary":  {0xff, 0xfe, 0x00},
		},
	})

	out, err := svc.SecretYAMLUnredacted(context.Background(), "prod", "tls")
	if err != nil {
		t.Fatalf("SecretYAMLUnredacted returned error: %v", err)
	}
	// Text values read directly under stringData instead of base64 under data.
	if !strings.Contains(out, "stringData") || !strings.Contains(out, "super-secret-cert") {
		t.Fatalf("expected the text value in the clear under stringData:\n%s", out)
	}
	// Non-UTF-8 values stay base64-encoded under data.
	if !strings.Contains(out, "binary: "+base64.StdEncoding.EncodeToString([]byte{0xff, 0xfe, 0x00})) {
		t.Fatalf("expected the binary value base64-encoded under data:\n%s", out)
	}
	if strings.Contains(out, "redacted") {
		t.Fatalf("unredacted YAML must not mask anything:\n%s", out)
	}
	// The last-applied annotation is still dropped as manifest noise; other
	// annotations keep their values.
	if strings.Contains(out, corev1.LastAppliedConfigAnnotation) {
		t.Fatalf("kept the last-applied-configuration annotation:\n%s", out)
	}
	if !strings.Contains(out, "harmless") {
		t.Fatalf("annotation values must be in the clear:\n%s", out)
	}
}

func TestRestartDeploymentPatchesRestartAnnotation(t *testing.T) {
	client := fake.NewSimpleClientset(&appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "prod"},
	})
	svc := &Service{clientset: client}

	if err := svc.RestartDeployment(context.Background(), "prod", "api", ""); err != nil {
		t.Fatalf("RestartDeployment returned error: %v", err)
	}

	actions := client.Actions()
	if len(actions) == 0 {
		t.Fatal("no client actions recorded")
	}
	patch, ok := actions[len(actions)-1].(ktesting.PatchAction)
	if !ok {
		t.Fatalf("last action is %T, want PatchAction", actions[len(actions)-1])
	}
	if patch.GetName() != "api" || patch.GetNamespace() != "prod" {
		t.Fatalf("patched wrong deployment: namespace=%q name=%q", patch.GetNamespace(), patch.GetName())
	}
	if !strings.Contains(string(patch.GetPatch()), "kubectl.kubernetes.io/restartedAt") {
		t.Fatalf("restart patch missing annotation: %s", string(patch.GetPatch()))
	}
}

func TestRestartStatefulSetPatchesRestartAnnotation(t *testing.T) {
	client := fake.NewSimpleClientset(&appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "prod"},
	})
	svc := &Service{clientset: client}

	if err := svc.RestartStatefulSet(context.Background(), "prod", "db", ""); err != nil {
		t.Fatalf("RestartStatefulSet returned error: %v", err)
	}

	actions := client.Actions()
	if len(actions) == 0 {
		t.Fatal("no client actions recorded")
	}
	patch, ok := actions[len(actions)-1].(ktesting.PatchAction)
	if !ok {
		t.Fatalf("last action is %T, want PatchAction", actions[len(actions)-1])
	}
	if patch.GetName() != "db" || patch.GetNamespace() != "prod" {
		t.Fatalf("patched wrong statefulset: namespace=%q name=%q", patch.GetNamespace(), patch.GetName())
	}
	if !strings.Contains(string(patch.GetPatch()), "kubectl.kubernetes.io/restartedAt") {
		t.Fatalf("restart patch missing annotation: %s", string(patch.GetPatch()))
	}
}

func TestRestartDaemonSetPatchesRestartAnnotation(t *testing.T) {
	client := fake.NewSimpleClientset(&appsv1.DaemonSet{
		ObjectMeta: metav1.ObjectMeta{Name: "agent", Namespace: "prod"},
	})
	svc := &Service{clientset: client}

	if err := svc.RestartDaemonSet(context.Background(), "prod", "agent", ""); err != nil {
		t.Fatalf("RestartDaemonSet returned error: %v", err)
	}

	actions := client.Actions()
	if len(actions) == 0 {
		t.Fatal("no client actions recorded")
	}
	patch, ok := actions[len(actions)-1].(ktesting.PatchAction)
	if !ok {
		t.Fatalf("last action is %T, want PatchAction", actions[len(actions)-1])
	}
	if patch.GetName() != "agent" || patch.GetNamespace() != "prod" {
		t.Fatalf("patched wrong daemonset: namespace=%q name=%q", patch.GetNamespace(), patch.GetName())
	}
	if !strings.Contains(string(patch.GetPatch()), "kubectl.kubernetes.io/restartedAt") {
		t.Fatalf("restart patch missing annotation: %s", string(patch.GetPatch()))
	}
}

// scaleCapture records the Scale object a *Scale* method writes back.
type scaleCapture struct{ updated *autoscalingv1.Scale }

func installScaleReactors(client *fake.Clientset, resource string, current int32) *scaleCapture {
	capture := &scaleCapture{}
	client.PrependReactor("get", resource, func(a ktesting.Action) (bool, runtime.Object, error) {
		if a.GetSubresource() != "scale" {
			return false, nil, nil
		}
		ga := a.(ktesting.GetAction)
		return true, &autoscalingv1.Scale{
			ObjectMeta: metav1.ObjectMeta{Name: ga.GetName(), Namespace: ga.GetNamespace()},
			Spec:       autoscalingv1.ScaleSpec{Replicas: current},
		}, nil
	})
	client.PrependReactor("update", resource, func(a ktesting.Action) (bool, runtime.Object, error) {
		ua, ok := a.(ktesting.UpdateAction)
		if !ok || a.GetSubresource() != "scale" {
			return false, nil, nil
		}
		capture.updated = ua.GetObject().(*autoscalingv1.Scale)
		return true, capture.updated, nil
	})
	return capture
}

func TestScaleDeploymentUsesScaleSubresource(t *testing.T) {
	client := fake.NewSimpleClientset()
	capture := installScaleReactors(client, "deployments", 2)
	svc := &Service{clientset: client}

	if err := svc.ScaleDeployment(context.Background(), "prod", "api", "", 5); err != nil {
		t.Fatalf("ScaleDeployment returned error: %v", err)
	}
	if capture.updated == nil {
		t.Fatal("ScaleDeployment never updated the scale subresource")
	}
	if capture.updated.Spec.Replicas != 5 || capture.updated.Name != "api" {
		t.Fatalf("scaled wrong target/count: %#v", capture.updated)
	}
}

func TestScaleStatefulSetUsesScaleSubresource(t *testing.T) {
	client := fake.NewSimpleClientset()
	capture := installScaleReactors(client, "statefulsets", 2)
	svc := &Service{clientset: client}

	if err := svc.ScaleStatefulSet(context.Background(), "prod", "db", "", 3); err != nil {
		t.Fatalf("ScaleStatefulSet returned error: %v", err)
	}
	if capture.updated == nil {
		t.Fatal("ScaleStatefulSet never updated the scale subresource")
	}
	if capture.updated.Spec.Replicas != 3 || capture.updated.Name != "db" {
		t.Fatalf("scaled wrong target/count: %#v", capture.updated)
	}
}

func TestDeleteActionsTargetTheNamedObject(t *testing.T) {
	client := fake.NewSimpleClientset(
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"}},
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "prod"}},
		&appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "prod"}},
	)
	svc := &Service{clientset: client}

	cases := []struct {
		resource string
		name     string
		run      func() error
	}{
		{"pods", "web", func() error { return svc.DeletePod(context.Background(), "prod", "web", "") }},
		{"deployments", "api", func() error { return svc.DeleteDeployment(context.Background(), "prod", "api", "") }},
		{"statefulsets", "db", func() error { return svc.DeleteStatefulSet(context.Background(), "prod", "db", "") }},
	}
	for _, tc := range cases {
		t.Run(tc.resource, func(t *testing.T) {
			if err := tc.run(); err != nil {
				t.Fatalf("delete %s/%s error: %v", tc.resource, tc.name, err)
			}
			var del ktesting.DeleteAction
			for _, a := range client.Actions() {
				if d, ok := a.(ktesting.DeleteAction); ok && a.GetResource().Resource == tc.resource {
					del = d
					break
				}
			}
			if del == nil {
				t.Fatalf("no delete action recorded for %s", tc.resource)
			}
			if del.GetName() != tc.name || del.GetNamespace() != "prod" {
				t.Fatalf("%s delete targeted %s/%s, want prod/%s", tc.resource, del.GetNamespace(), del.GetName(), tc.name)
			}
		})
	}
}

func TestApplyResourceYAMLUpdatesTheNamedObject(t *testing.T) {
	// Faithful round-trip: serve YAML via the real getter.
	svc := testService(&corev1.ConfigMap{
		// UID and ResourceVersion ride along in the served YAML and are required by the apply's edit guards.
		ObjectMeta: metav1.ObjectMeta{Name: "app-config", Namespace: "prod", UID: "cfg-uid", ResourceVersion: "1"},
		Data:       map[string]string{"key": "old"},
	})
	ctx := context.Background()

	served, err := svc.ConfigMapYAML(ctx, "prod", "app-config")
	if err != nil {
		t.Fatalf("ConfigMapYAML: %v", err)
	}
	edited := strings.Replace(served, "key: old", "key: new", 1)
	if edited == served {
		t.Fatalf("test setup: edit did not change the served YAML:\n%s", served)
	}
	ignored, err := svc.ApplyResourceYAML(ctx, "configmap", "prod", "app-config", edited)
	if err != nil {
		t.Fatalf("ApplyResourceYAML returned error: %v", err)
	}
	if len(ignored) != 0 {
		t.Fatalf("a mutable data edit should not be reported ignored, got %v", ignored)
	}

	after, err := svc.ConfigMapYAML(ctx, "prod", "app-config")
	if err != nil {
		t.Fatalf("re-read ConfigMapYAML: %v", err)
	}
	if !strings.Contains(after, "key: new") || strings.Contains(after, "key: old") {
		t.Fatalf("edit not persisted; re-read manifest:\n%s", after)
	}
}

func TestIgnoredPathsReportsOnlyUnhonoredSubmittedFields(t *testing.T) {
	// Submission (what the user PUT) vs the object the server returned.
	submitted := map[string]any{
		"apiVersion": "apps/v1", // client-go strips TypeMeta from the response
		"kind":       "Deployment",
		"metadata": map[string]any{
			"name":              "api",
			"creationTimestamp": "2099-12-31T00:00:00Z",             // edited — server ignores
			"uid":               "client-made-up",                   // edited — server ignores
			"resourceVersion":   "100",                              // server bumps; not a user edit
			"labels":            map[string]any{"team": "payments"}, // applied
		},
		"spec": map[string]any{
			"replicas": int64(5), // applied
			"template": map[string]any{
				"spec": map[string]any{
					"containers": []any{
						map[string]any{"name": "app", "image": "nginx:1.27"}, // applied
					},
				},
			},
		},
		"status": map[string]any{"readyReplicas": int64(2)}, // server-owned; excluded
	}
	result := map[string]any{
		"apiVersion": "", // typed Update returns TypeMeta empty — must not be flagged
		"kind":       "",
		"metadata": map[string]any{
			"name":              "api",
			"creationTimestamp": "2025-01-01T00:00:00Z", // server kept original
			"uid":               "real-server-uid",      // server kept original
			"resourceVersion":   "101",                  // bumped
			"labels":            map[string]any{"team": "payments"},
		},
		"spec": map[string]any{
			"replicas": int64(5),
			"template": map[string]any{
				"spec": map[string]any{
					"containers": []any{
						map[string]any{"name": "app", "image": "nginx:1.27", "imagePullPolicy": "IfNotPresent"},
					},
				},
			},
		},
		"status": map[string]any{"readyReplicas": int64(5)},
	}

	got := ignoredPaths(submitted, result)
	want := []string{"metadata.creationTimestamp", "metadata.uid"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ignoredPaths = %v, want %v", got, want)
	}
}

func TestApplyResourceYAMLRejectsUnsafeEdits(t *testing.T) {
	svc := &Service{clientset: fake.NewSimpleClientset()}
	// uid/resourceVersion are present so each case fails on the check it is meant to exercise.
	yamlFor := func(name, ns string) string {
		return "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: " + name + "\n  namespace: " + ns + "\n  uid: u1\n  resourceVersion: \"1\"\n"
	}

	cases := []struct {
		desc           string
		kind, ns, name string
		yaml           string
	}{
		{"secret editing is disabled", "secret", "prod", "tls", "apiVersion: v1\nkind: Secret\nmetadata:\n  name: tls\n  namespace: prod\n  uid: u1\n  resourceVersion: \"1\"\n"},
		{"rename is blocked", "configmap", "prod", "app-config", yamlFor("renamed", "prod")},
		{"namespace move is blocked", "configmap", "prod", "app-config", yamlFor("app-config", "other")},
		{"unsupported kind", "ingress", "prod", "web", yamlFor("web", "prod")},
	}
	for _, tc := range cases {
		t.Run(tc.desc, func(t *testing.T) {
			if _, err := svc.ApplyResourceYAML(context.Background(), tc.kind, tc.ns, tc.name, tc.yaml); err == nil {
				t.Error("expected an error, got nil")
			}
		})
	}
}

func TestEventFeedSortsNewestFirstAndFormatsObjectRef(t *testing.T) {
	now := time.Now()
	svc := testService(
		&corev1.Event{
			ObjectMeta:     metav1.ObjectMeta{Name: "e-old", Namespace: "prod"},
			LastTimestamp:  metav1.NewTime(now.Add(-10 * time.Minute)),
			Type:           "Normal",
			Reason:         "Pulled",
			InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "web"},
			Message:        "pulled image",
		},
		&corev1.Event{
			ObjectMeta:     metav1.ObjectMeta{Name: "e-new", Namespace: "prod"},
			LastTimestamp:  metav1.NewTime(now.Add(-1 * time.Minute)),
			Type:           "Warning",
			Reason:         "BackOff",
			InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "web"},
			Message:        "back-off restarting",
		},
	)

	feed, err := svc.EventFeed(context.Background(), "prod")
	if err != nil {
		t.Fatalf("EventFeed returned error: %v", err)
	}
	if len(feed) != 2 {
		t.Fatalf("EventFeed returned %d items, want 2", len(feed))
	}
	if feed[0].Reason != "BackOff" {
		t.Fatalf("events not sorted newest-first: %#v", feed)
	}
	if feed[0].Object != "Pod/web" || feed[0].Namespace != "prod" {
		t.Fatalf("object ref/namespace wrong: %#v", feed[0])
	}
}

// writeTestKubeconfig points KUBECONFIG at a temp file with two contexts and returns nothing.
func writeTestKubeconfig(t *testing.T) {
	t.Helper()
	const cfg = `apiVersion: v1
kind: Config
current-context: dev
clusters:
- name: dev-cluster
  cluster:
    server: https://dev.example.com
- name: staging-cluster
  cluster:
    server: https://staging.example.com
contexts:
- name: dev
  context:
    cluster: dev-cluster
    namespace: prod
    user: dev-user
- name: staging
  context:
    cluster: staging-cluster
    namespace: default
    user: staging-user
users:
- name: dev-user
  user:
    token: dev-token
- name: staging-user
  user:
    token: staging-token
`
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}
	t.Setenv("KUBECONFIG", path)
}

func TestNewServiceForContextReportsRequestedContextNotOnDiskCurrent(t *testing.T) {
	writeTestKubeconfig(t)

	// No override → the kubeconfig's current-context wins.
	def, err := NewServiceForContext("")
	if err != nil {
		t.Fatalf("NewServiceForContext(\"\") returned error: %v", err)
	}
	if got := def.CurrentContext(); got != "dev" {
		t.Fatalf("CurrentContext() = %q, want %q", got, "dev")
	}

	// Switching to staging must report staging.
	sw, err := NewServiceForContext("staging")
	if err != nil {
		t.Fatalf("NewServiceForContext(\"staging\") returned error: %v", err)
	}
	if got := sw.CurrentContext(); got != "staging" {
		t.Fatalf("CurrentContext() = %q, want %q", got, "staging")
	}
	if got := sw.DefaultNamespace(); got != "default" {
		t.Fatalf("DefaultNamespace() = %q, want %q", got, "default")
	}
}

func TestKubeContextsListsAllContextsCurrentFirst(t *testing.T) {
	writeTestKubeconfig(t)

	contexts, err := KubeContexts()
	if err != nil {
		t.Fatalf("KubeContexts returned error: %v", err)
	}
	if len(contexts) != 2 {
		t.Fatalf("got %d contexts, want 2", len(contexts))
	}
	// current-first ordering: dev (current) before staging.
	if contexts[0].Name != "dev" || !contexts[0].Current {
		t.Fatalf("first context = %+v, want dev (current)", contexts[0])
	}
	if contexts[1].Name != "staging" || contexts[1].Current {
		t.Fatalf("second context = %+v, want staging (not current)", contexts[1])
	}
	if contexts[0].Cluster != "dev-cluster" || contexts[0].Namespace != "prod" {
		t.Fatalf("dev context metadata = %+v", contexts[0])
	}
}
