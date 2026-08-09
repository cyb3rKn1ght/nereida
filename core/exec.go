package core

import (
	"context"
	"io"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/remotecommand"
	"k8s.io/streaming/pkg/httpstream"
)

// TerminalSize specifies terminal columns and rows.
type TerminalSize struct {
	Cols uint16
	Rows uint16
}

// ExecStreams configures I/O and terminal behavior for Exec.
type ExecStreams struct {
	Stdin  io.Reader           // optional standard input
	Stdout io.Writer           // standard output
	Stderr io.Writer           // standard error when TTY is false
	Resize <-chan TerminalSize // optional terminal resize events
	TTY    bool                // request an interactive terminal
}

func (s *Service) Exec(ctx context.Context, namespace, pod, container string, command []string, streams ExecStreams) error {
	req := s.clientset.CoreV1().RESTClient().Post().
		Resource("pods").
		Name(pod).
		Namespace(namespace).
		SubResource("exec").
		VersionedParams(&corev1.PodExecOptions{
			Container: container,
			Command:   command,
			Stdin:     streams.Stdin != nil,
			Stdout:    true,
			Stderr:    true,
			TTY:       streams.TTY,
		}, scheme.ParameterCodec)

	websocketExec, err := remotecommand.NewWebSocketExecutor(s.config, "GET", req.URL().String())
	if err != nil {
		return err
	}
	spdyExec, err := remotecommand.NewSPDYExecutor(s.config, "POST", req.URL())
	if err != nil {
		return err
	}
	exec, err := remotecommand.NewFallbackExecutor(websocketExec, spdyExec, httpstream.IsUpgradeFailure)
	if err != nil {
		return err
	}

	// With a TTY the server multiplexes stderr onto stdout.
	stderr := streams.Stdout
	if !streams.TTY && streams.Stderr != nil {
		stderr = streams.Stderr
	}
	var sizeQueue remotecommand.TerminalSizeQueue
	if streams.TTY {
		sizeQueue = newResizeQueue(streams.Resize)
	}
	return exec.StreamWithContext(ctx, remotecommand.StreamOptions{
		Stdin:             streams.Stdin,
		Stdout:            streams.Stdout,
		Stderr:            stderr,
		Tty:               streams.TTY,
		TerminalSizeQueue: sizeQueue,
	})
}

type resizeQueue struct {
	ch <-chan TerminalSize
}

func newResizeQueue(ch <-chan TerminalSize) remotecommand.TerminalSizeQueue {
	if ch == nil {
		return nil
	}
	return &resizeQueue{ch: ch}
}

func (q *resizeQueue) Next() *remotecommand.TerminalSize {
	size, ok := <-q.ch
	if !ok {
		return nil
	}
	return &remotecommand.TerminalSize{Width: size.Cols, Height: size.Rows}
}
