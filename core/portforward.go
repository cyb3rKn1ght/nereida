package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/portforward"
	"k8s.io/client-go/transport/spdy"
	"k8s.io/streaming/pkg/httpstream"
)

// PodPortInfo is one declared container port on a pod.
type PodPortInfo struct {
	Container string `json:"container"`
	Name      string `json:"name"`
	Port      int32  `json:"port"`
	Protocol  string `json:"protocol"`
}

// PortForwardInfo describes an active local listener forwarding to a pod port.
type PortForwardInfo struct {
	Address   string `json:"address"`
	LocalPort int    `json:"localPort"`
	PodPort   int    `json:"podPort"`
}

// PodPorts returns the declared TCP ports for every regular container in a pod.
func (s *Service) PodPorts(ctx context.Context, namespace, pod string) ([]PodPortInfo, error) {
	p, err := s.clientset.CoreV1().Pods(namespace).Get(ctx, pod, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	ports := []PodPortInfo{}
	for _, c := range p.Spec.Containers {
		for _, port := range c.Ports {
			if port.Protocol != "" && port.Protocol != corev1.ProtocolTCP {
				continue // port-forward is TCP-only; don't offer UDP/SCTP hints
			}
			ports = append(ports, PodPortInfo{
				Container: c.Name,
				Name:      port.Name,
				Port:      port.ContainerPort,
				Protocol:  string(corev1.ProtocolTCP),
			})
		}
	}
	return ports, nil
}

// PortForward maps localPort on loopback to podPort.
// A localPort of 0 selects a free port; the returned channel reports termination.
func (s *Service) PortForward(ctx context.Context, namespace, pod string, localPort, podPort int, out, errOut io.Writer) (PortForwardInfo, <-chan error, error) {
	if localPort < 0 || localPort > 65535 {
		return PortForwardInfo{}, nil, errors.New("local port must be between 0 and 65535")
	}
	if podPort <= 0 || podPort > 65535 {
		return PortForwardInfo{}, nil, errors.New("pod port must be between 1 and 65535")
	}
	if s.config == nil {
		return PortForwardInfo{}, nil, errors.New("kubernetes REST config is not available")
	}

	req := s.clientset.CoreV1().RESTClient().Post().
		Resource("pods").
		Name(pod).
		Namespace(namespace).
		SubResource("portforward").
		VersionedParams(&corev1.PodPortForwardOptions{
			Ports: []int32{int32(podPort)},
		}, scheme.ParameterCodec)

	transport, upgrader, err := spdy.RoundTripperFor(s.config)
	if err != nil {
		return PortForwardInfo{}, nil, err
	}
	spdyDialer := spdy.NewDialer(upgrader, &http.Client{Transport: transport}, http.MethodPost, req.URL())
	wsDialer, err := portforward.NewSPDYOverWebsocketDialer(req.URL(), s.config)
	if err != nil {
		return PortForwardInfo{}, nil, err
	}
	dialer := portforward.NewFallbackDialer(wsDialer, spdyDialer, httpstream.IsUpgradeFailure)

	stop := make(chan struct{})
	ready := make(chan struct{})
	spec := fmt.Sprintf("%d:%d", localPort, podPort)
	pf, err := portforward.NewOnAddresses(dialer, []string{"127.0.0.1"}, []string{spec}, stop, ready, out, errOut)
	if err != nil {
		return PortForwardInfo{}, nil, err
	}

	done := make(chan error, 1)
	finished := make(chan struct{})
	var stopOnce sync.Once
	stopForward := func() { stopOnce.Do(func() { close(stop) }) }
	go func() {
		defer close(finished)
		done <- pf.ForwardPorts()
		close(done)
	}()
	go func() {
		select {
		case <-ctx.Done():
			stopForward()
		case <-finished:
		}
	}()

	select {
	case <-ready:
		ports, err := pf.GetPorts()
		if err != nil {
			stopForward()
			return PortForwardInfo{}, nil, err
		}
		// Defensive: GetPorts should report exactly the one port we asked to forward once ready fires.
		if len(ports) == 0 {
			stopForward()
			return PortForwardInfo{}, nil, errors.New("port forwarder is ready but reports no forwarded ports")
		}
		forwarded := ports[0]
		return PortForwardInfo{
			Address:   "127.0.0.1",
			LocalPort: int(forwarded.Local),
			PodPort:   int(forwarded.Remote),
		}, done, nil
	case err := <-done:
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		return PortForwardInfo{}, nil, err
	case <-ctx.Done():
		stopForward()
		return PortForwardInfo{}, nil, ctx.Err()
	}
}
