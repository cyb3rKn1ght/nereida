package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	utilexec "k8s.io/client-go/util/exec"

	"nereida/core"
)

const (
	// execInputQueueSize bounds buffered exec stdin before SendExecInput applies backpressure.
	execInputQueueSize = 64
	// sendInputTimeout bounds how long SendExecInput waits to enqueue input.
	sendInputTimeout = 5 * time.Second
	// maxTerminalDim caps terminal cols/rows from the frontend before the uint16 cast.
	maxTerminalDim = 2000
	// maxPreAckBufferBytes caps how much output a session buffers while waiting.
	maxPreAckBufferBytes = 4 << 20
)

// ackTimeout reaps a session whose frontend never acknowledged its subscription.
var ackTimeout = 30 * time.Second

// This file is the Wails-specific glue.
//
// Events use "<kind>:<state>:<id>".
//
// Subscribe-before-start: a Start* call begins producing immediately.

// pendingEvent is one buffered Wails event held until the frontend subscribes.
type pendingEvent struct {
	event string
	data  string
}

// session is one live stream. cancel stops it.
type session struct {
	cancel context.CancelFunc
	kind   string           // event prefix ("logs", "exec", "portforward"), for teardown
	input  *core.InputQueue // exec stdin; nil for logs/port-forward
	resize chan core.TerminalSize

	// resize is closed by the stream goroutine and written by ResizeExec calls.
	mu     sync.Mutex
	closed bool
	// Output gating (see AckSubscribed).
	subscribed    bool
	ended         bool
	buffered      []pendingEvent
	bufferedBytes int    // total data bytes in buffered, for the pre-ack cap
	droppedEvent  string // event name of the first capped-out chunk ("" = none)
	ackTimer      *time.Timer

	// flushMu serializes direct emission with AckSubscribed's buffered flush.
	flushMu sync.Mutex
}

type PortForwardSessionInfo struct {
	ID        string `json:"id"`
	Address   string `json:"address"`
	LocalPort int    `json:"localPort"`
	PodPort   int    `json:"podPort"`
	URL       string `json:"url"`
}

var sessionSeq atomic.Uint64

func (a *App) addSession(s *session) string {
	id := fmt.Sprintf("s%d", sessionSeq.Add(1))
	a.mu.Lock()
	a.sessions[id] = s
	a.mu.Unlock()
	// Reap the session if the frontend never acks.
	s.mu.Lock()
	s.ackTimer = time.AfterFunc(ackTimeout, func() {
		s.mu.Lock()
		subscribed := s.subscribed
		s.mu.Unlock()
		if subscribed {
			return
		}
		a.endSession(id, s.kind)
		a.removeSession(id)
	})
	s.mu.Unlock()
	return id
}

func (a *App) getSession(id string) *session {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sessions[id]
}

func (a *App) removeSession(id string) {
	a.mu.Lock()
	delete(a.sessions, id)
	a.mu.Unlock()
}

func (a *App) emit(s *session, event, data string) {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()
	s.mu.Lock()
	if !s.subscribed {
		s.buffered = append(s.buffered, pendingEvent{event: event, data: data})
		s.bufferedBytes += len(data)
		// Cap the pre-ack buffer: drop the oldest chunks first and remember one event name.
		for s.bufferedBytes > maxPreAckBufferBytes && len(s.buffered) > 1 {
			if s.droppedEvent == "" {
				s.droppedEvent = s.buffered[0].event
			}
			s.bufferedBytes -= len(s.buffered[0].data)
			s.buffered = s.buffered[1:]
		}
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	a.emitEvent(event, data)
}

// AckSubscribed is called by the frontend once it has registered its EventsOn listeners.
func (a *App) AckSubscribed(id string) {
	s := a.getSession(id)
	if s == nil {
		return
	}
	s.flushMu.Lock()
	s.mu.Lock()
	if s.subscribed {
		s.mu.Unlock()
		s.flushMu.Unlock()
		return
	}
	s.subscribed = true
	if s.ackTimer != nil {
		s.ackTimer.Stop()
	}
	pending := s.buffered
	s.buffered = nil
	s.bufferedBytes = 0
	dropped := s.droppedEvent
	ended := s.ended
	s.mu.Unlock()

	if dropped != "" {
		a.emitEvent(dropped, "\n[some earlier output was dropped: the viewer subscribed after the buffer limit]\n")
	}
	for _, e := range pending {
		a.emitEvent(e.event, e.data)
	}
	s.flushMu.Unlock()

	if ended {
		a.removeSession(id)
	}
}

func (a *App) endSession(id, kind string) {
	s := a.getSession(id)
	if s == nil {
		return
	}
	if s.cancel != nil {
		s.cancel()
	}
	if s.input != nil {
		s.input.Close()
	}
	if s.resize != nil {
		s.mu.Lock()
		if !s.closed {
			close(s.resize)
			s.closed = true
		}
		s.mu.Unlock()
	}
	a.emit(s, kind+":end:"+id, "")

	s.mu.Lock()
	subscribed := s.subscribed
	s.ended = true
	s.mu.Unlock()
	// If already subscribed, remove now.
	if subscribed {
		a.removeSession(id)
	}
}

func (a *App) StopStream(id string) {
	if s := a.getSession(id); s != nil {
		s.cancel()
	}
}

func (a *App) SaveLogs(defaultName, content string) (string, error) {
	path, err := wruntime.SaveFileDialog(a.ctx, wruntime.SaveDialogOptions{
		Title:           "Save logs",
		DefaultFilename: defaultName,
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil // user cancelled
	}
	// 0600: logs can carry tokens/PII, so keep them owner-only.
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// Port-forward.

// StartPortForward binds a local 127.0.0.1 port and forwards it to a pod port.
func (a *App) StartPortForward(contextName, namespace, pod, podUID string, localPort, podPort int) (PortForwardSessionInfo, error) {
	svc, err := a.clusterService(contextName)
	if err != nil {
		return PortForwardSessionInfo{}, err
	}
	if err = a.ensurePodUID(svc, namespace, pod, podUID); err != nil {
		return PortForwardSessionInfo{}, err
	}

	ctx, cancel := context.WithCancel(a.ctx)
	sess := &session{cancel: cancel, kind: "portforward"}
	id := a.addSession(sess)
	out := &eventWriter{app: a, sess: sess, event: "portforward:out:" + id}
	info, done, err := svc.PortForward(ctx, namespace, pod, localPort, podPort, out, out)
	if err != nil {
		a.endSession(id, "portforward")
		return PortForwardSessionInfo{}, err
	}

	go func() {
		defer a.endSession(id, "portforward")
		if err := <-done; err != nil && ctx.Err() == nil && a.ctx.Err() == nil {
			a.emit(sess, "portforward:out:"+id, "[port-forward ended] "+err.Error())
		}
	}()

	return PortForwardSessionInfo{
		ID:        id,
		Address:   info.Address,
		LocalPort: info.LocalPort,
		PodPort:   info.PodPort,
		URL:       "http://" + net.JoinHostPort(info.Address, strconv.Itoa(info.LocalPort)),
	}, nil
}

// Logs.

func (a *App) StartPodLogs(contextName, namespace, pod, podUID, container string, previous, timestamps bool, tailLines, sinceSeconds int64) (string, error) {
	if tailLines < 0 {
		return "", fmt.Errorf("tail lines must be 0 or greater, got %d", tailLines)
	}
	if sinceSeconds < 0 {
		return "", fmt.Errorf("since seconds must be 0 or greater, got %d", sinceSeconds)
	}
	svc, err := a.clusterService(contextName)
	if err != nil {
		return "", err
	}
	if err = a.ensurePodUID(svc, namespace, pod, podUID); err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(a.ctx)
	rc, err := svc.PodLogs(ctx, namespace, pod, core.LogOptions{
		Container:    container,
		Follow:       true,
		Previous:     previous,
		TailLines:    tailLines,
		SinceSeconds: sinceSeconds,
		Timestamps:   timestamps,
	})
	if err != nil {
		cancel()
		return "", err
	}
	id := a.addSession(&session{cancel: cancel, kind: "logs"})
	go a.pumpLogs(ctx, id, rc)
	return id, nil
}

// StartAggregatedLogs streams the merged logs of every pod behind a workload and returns a session id.
func (a *App) StartAggregatedLogs(contextName, kind, namespace, name string, previous, timestamps bool, tailLines, sinceSeconds int64) (string, error) {
	if tailLines < 0 {
		return "", fmt.Errorf("tail lines must be 0 or greater, got %d", tailLines)
	}
	if sinceSeconds < 0 {
		return "", fmt.Errorf("since seconds must be 0 or greater, got %d", sinceSeconds)
	}
	svc, err := a.clusterService(contextName)
	if err != nil {
		return "", err
	}
	// Resolve the workload's pod selector under a bounded timeout.
	selCtx, cancelSel := a.requestContext()
	selector, err := svc.WorkloadPodSelector(selCtx, kind, namespace, name)
	cancelSel()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(a.ctx)
	rc, err := svc.AggregatedLogs(ctx, namespace, selector, core.LogOptions{
		Follow:       true,
		Previous:     previous,
		TailLines:    tailLines,
		SinceSeconds: sinceSeconds,
		Timestamps:   timestamps,
	})
	if err != nil {
		cancel()
		return "", err
	}
	id := a.addSession(&session{cancel: cancel, kind: "logs"})
	go a.pumpLogs(ctx, id, rc)
	return id, nil
}

func (a *App) pumpLogs(ctx context.Context, id string, rc io.ReadCloser) {
	defer a.endSession(id, "logs")
	defer func() { _ = rc.Close() }()
	sess := a.getSession(id)
	if sess == nil {
		return
	}
	event := "logs:out:" + id
	buf := make([]byte, 8192)
	// carry holds the trailing bytes of a multi-byte rune split across two reads.
	var carry []byte
	for {
		n, err := rc.Read(buf)
		if n > 0 {
			chunk := make([]byte, 0, len(carry)+n)
			chunk = append(chunk, carry...)
			chunk = append(chunk, buf[:n]...)
			keep := core.CompleteRuneLen(chunk)
			carry = append([]byte(nil), chunk[keep:]...)
			if keep > 0 {
				a.emit(sess, event, string(chunk[:keep]))
			}
		}
		if err != nil {
			live := ctx.Err() == nil && a.ctx.Err() == nil
			if len(carry) > 0 && live {
				a.emit(sess, event, string(carry))
			}
			// Suppress the error noise when we cancelled on purpose.
			if err != io.EOF && live {
				a.emit(sess, event, "\n[log stream ended] "+err.Error())
			}
			return
		}
	}
}

// Exec.

func (a *App) ensurePodUID(svc *core.Service, namespace, pod, uid string) error {
	if uid == "" {
		return nil
	}
	ctx, cancel := a.requestContext()
	defer cancel()
	return svc.EnsurePodUID(ctx, namespace, pod, uid)
}

func (a *App) StartExec(contextName, namespace, pod, podUID, container string) (string, error) {
	svc, err := a.clusterService(contextName)
	if err != nil {
		return "", err
	}
	if err := a.ensurePodUID(svc, namespace, pod, podUID); err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(a.ctx)
	resize := make(chan core.TerminalSize, 4)
	sess := &session{cancel: cancel, kind: "exec", resize: resize}
	// stdin flows through a bounded InputQueue.
	stdinR, stdinW := io.Pipe()
	sess.input = core.NewInputQueue(stdinW, execInputQueueSize)
	id := a.addSession(sess)
	out := &eventWriter{app: a, sess: sess, event: "exec:out:" + id}

	go func() {
		defer a.endSession(id, "exec")
		defer sess.input.Close()
		// Prefer bash, fall back to sh — works across most images. Each shell
		// gets a familiar `user@host:cwd$` prompt via PS1 (bash needs the
		// \[ \] non-printing markers; sh/busybox uses the plain escapes).
		// Images that set their own prompt in a startup file keep theirs.
		const bashPS1 = `\[\033[01;32m\]\u@\h\[\033[00m\]:\[\033[01;34m\]\w\[\033[00m\]\$ `
		const shPS1 = `\u@\h:\w\$ `
		script := "if command -v bash >/dev/null 2>&1; then export PS1='" + bashPS1 +
			"'; exec bash; else export PS1='" + shPS1 + "'; exec /bin/sh; fi"
		cmd := []string{"/bin/sh", "-c", script}
		err := svc.Exec(ctx, namespace, pod, container, cmd, core.ExecStreams{
			Stdin:  stdinR,
			Stdout: out,
			Resize: resize,
			TTY:    true,
		})
		if err != nil && ctx.Err() == nil && a.ctx.Err() == nil {
			msg := err.Error()
			// Exit 127 from the shell launcher means /bin/sh itself wasn't
			// found — i.e. a distroless image with no shell to exec into.
			var codeErr utilexec.CodeExitError
			if errors.As(err, &codeErr) && codeErr.Code == 127 {
				msg = "This container has no shell (distroless image). Debug containers aren't supported yet."
			}
			a.emit(sess, "exec:out:"+id, "\r\n[exec ended] "+msg+"\r\n")
		}
	}()
	return id, nil
}

func (a *App) SendExecInput(id, data string) error {
	s := a.getSession(id)
	if s == nil || s.input == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, sendInputTimeout)
	defer cancel()
	return s.input.Send(ctx, data)
}

// ResizeExec reports a new terminal size for the session (non-blocking).
func (a *App) ResizeExec(id string, cols, rows int) {
	s := a.getSession(id)
	if s == nil || s.resize == nil {
		return
	}
	// Validate before the uint16 cast.
	if cols < 1 || rows < 1 || cols > maxTerminalDim || rows > maxTerminalDim {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	select {
	case s.resize <- core.TerminalSize{Cols: uint16(cols), Rows: uint16(rows)}:
	default: // drop the resize if the queue is momentarily full
	}
}

// eventWriter adapts an io.Writer onto a buffered Wails session event.
type eventWriter struct {
	app   *App
	sess  *session
	event string

	// mu serializes writes and guards carry.
	mu sync.Mutex
	// carry holds the trailing bytes of a multi-byte UTF-8 rune split across two Write calls.
	carry []byte
}

func (w *eventWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	chunk := make([]byte, 0, len(w.carry)+len(p))
	chunk = append(chunk, w.carry...)
	chunk = append(chunk, p...)
	keep := core.CompleteRuneLen(chunk)
	w.carry = append([]byte(nil), chunk[keep:]...)
	if keep > 0 {
		w.app.emit(w.sess, w.event, string(chunk[:keep]))
	}
	return len(p), nil
}
