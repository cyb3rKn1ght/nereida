//go:build integration

package integration

// Live-cluster integration tests.
//
// Black-box: the core.Service under test is built via core.NewServiceForConfig.
//
// Excluded from the default suite by the `integration` build tag.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"nereida/core"
)

const (
	clusterNS     = "default"
	clusterLogMk  = "nereida-it-log-marker"
	clusterExecMk = "nereida-it-exec-marker"
	clusterPFBody = "nereida-it-pf-body"
	clusterPort   = 8080
)

// clusterClients builds the core.Service under test and a raw clientset for seeding.
func clusterClients(t *testing.T) (*core.Service, *kubernetes.Clientset) {
	t.Helper()
	loader := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		clientcmd.NewDefaultClientConfigLoadingRules(), &clientcmd.ConfigOverrides{})
	cfg, err := loader.ClientConfig()
	if err != nil {
		t.Skipf("no kubeconfig: %v", err)
	}
	svc, err := core.NewServiceForConfig(cfg)
	if err != nil {
		t.Skipf("core.NewServiceForConfig: %v", err)
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		t.Skipf("build clientset: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := svc.Namespaces(ctx); err != nil {
		t.Skipf("cluster unreachable: %v", err)
	}
	return svc, cs
}

// startServingPod creates a busybox pod that echoes a marker to stdout.
func startServingPod(t *testing.T, cs *kubernetes.Clientset) (string, func()) {
	t.Helper()
	ctx := context.Background()
	name := fmt.Sprintf("nereida-it-%08x", rand.Uint32())

	script := fmt.Sprintf(
		"echo %s; mkdir -p /www; echo %s > /www/index.html; httpd -f -p %d -h /www",
		clusterLogMk, clusterPFBody, clusterPort)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: clusterNS},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{{
				Name:    "app",
				Image:   "busybox:1.36",
				Command: []string{"sh", "-c", script},
				Ports:   []corev1.ContainerPort{{ContainerPort: clusterPort}},
			}},
		},
	}
	if _, err := cs.CoreV1().Pods(clusterNS).Create(ctx, pod, metav1.CreateOptions{}); err != nil {
		t.Fatalf("create pod: %v", err)
	}
	cleanup := func() {
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = cs.CoreV1().Pods(clusterNS).Delete(c, name, metav1.DeleteOptions{})
	}

	deadline := time.Now().Add(120 * time.Second)
	for time.Now().Before(deadline) {
		p, err := cs.CoreV1().Pods(clusterNS).Get(ctx, name, metav1.GetOptions{})
		if err == nil && p.Status.Phase == corev1.PodRunning {
			return name, cleanup
		}
		if err == nil && p.Status.Phase == corev1.PodFailed {
			cleanup()
			t.Fatalf("pod %s entered Failed: %v", name, p.Status.Message)
		}
		time.Sleep(2 * time.Second)
	}
	cleanup()
	t.Fatalf("pod %s did not reach Running within 120s", name)
	return "", nil
}

func TestPodLogs_RoundTrip(t *testing.T) {
	svc, cs := clusterClients(t)
	name, cleanup := startServingPod(t, cs)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rc, err := svc.PodLogs(ctx, clusterNS, name, core.LogOptions{TailLines: 100})
	if err != nil {
		t.Fatalf("PodLogs: %v", err)
	}
	defer func() { _ = rc.Close() }()

	out, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read logs: %v", err)
	}
	if !strings.Contains(string(out), clusterLogMk) {
		t.Fatalf("log stream missing %q; got: %q", clusterLogMk, out)
	}
}

func TestExec_RoundTrip(t *testing.T) {
	svc, cs := clusterClients(t)
	name, cleanup := startServingPod(t, cs)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var out bytes.Buffer
	// Exec blocks until the command exits, so out is complete on return.
	err := svc.Exec(ctx, clusterNS, name, "app",
		[]string{"sh", "-c", "echo " + clusterExecMk},
		core.ExecStreams{Stdout: &out, TTY: false})
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if !strings.Contains(out.String(), clusterExecMk) {
		t.Fatalf("exec stdout missing %q; got: %q", clusterExecMk, out.String())
	}
}

func TestPortForward_RoundTrip(t *testing.T) {
	svc, cs := clusterClients(t)
	name, cleanup := startServingPod(t, cs)
	defer cleanup()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var pfErr bytes.Buffer
	// localPort 0 lets the kernel pick a free port; the bound port comes back in info.
	info, done, err := svc.PortForward(ctx, clusterNS, name, 0, clusterPort, io.Discard, &pfErr)
	if err != nil {
		t.Fatalf("PortForward: %v", err)
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/", info.LocalPort)
	var body string
	for i := 0; i < 10; i++ {
		resp, gerr := http.Get(url)
		if gerr == nil {
			b, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			body = string(b)
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !strings.Contains(body, clusterPFBody) {
		t.Fatalf("forwarded response missing %q; got: %q (forward stderr: %s)", clusterPFBody, body, pfErr.String())
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("port-forward did not shut down within 5s of cancel")
	}
}
