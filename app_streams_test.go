package main

import (
	"context"
	"io"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"nereida/core"
	"nereida/internal/awslogin"
)

// These tests cover the stream-buffering adapter.

type recordedEvent struct{ event, data string }

// eventRecorder captures what the adapter would emit to the frontend.
type eventRecorder struct {
	mu     sync.Mutex
	events []recordedEvent
}

func (r *eventRecorder) record(event, data string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, recordedEvent{event, data})
}

func (r *eventRecorder) snapshot() []recordedEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recordedEvent(nil), r.events...)
}

func newTestApp() (*App, *eventRecorder) {
	rec := &eventRecorder{}
	a := &App{ctx: context.Background(), sessions: make(map[string]*session), awsLogins: awslogin.NewManager()}
	a.emitEvent = rec.record
	return a, rec
}

// Events remain buffered until the frontend acknowledges its subscription.
func TestEmitBuffersUntilSubscribed(t *testing.T) {
	a, rec := newTestApp()
	s := &session{}
	id := a.addSession(s)

	a.emit(s, "logs:out:"+id, "hello")
	a.emit(s, "logs:out:"+id, "world")

	if len(rec.snapshot()) != 0 {
		t.Fatal("events must not reach the frontend before AckSubscribed")
	}
	s.mu.Lock()
	buffered := append([]pendingEvent(nil), s.buffered...)
	s.mu.Unlock()
	if len(buffered) != 2 || buffered[0].data != "hello" || buffered[1].data != "world" {
		t.Fatalf("buffered = %+v, want hello then world in order", buffered)
	}
	if a.getSession(id) == nil {
		t.Fatal("session must stay tracked while buffering")
	}
}

// AckSubscribed flushes the buffer in order, then later emits go straight through.
func TestAckSubscribedFlushesInOrderThenEmitsDirectly(t *testing.T) {
	a, rec := newTestApp()
	s := &session{}
	id := a.addSession(s)

	a.emit(s, "logs:out:"+id, "one")
	a.emit(s, "logs:out:"+id, "two")

	a.AckSubscribed(id)

	got := rec.snapshot()
	if len(got) != 2 || got[0].data != "one" || got[1].data != "two" {
		t.Fatalf("flush = %+v, want one then two in order", got)
	}

	a.emit(s, "logs:out:"+id, "three")
	if got = rec.snapshot(); len(got) != 3 || got[2].data != "three" {
		t.Fatalf("post-ack emit = %+v, want three appended directly", got)
	}
}

// A stream that ends before the ack defers removal and buffers its end event.
func TestEndSessionBeforeAckThenAckFlushesAndRemoves(t *testing.T) {
	a, rec := newTestApp()
	cancelled := false
	s := &session{cancel: func() { cancelled = true }}
	id := a.addSession(s)

	a.endSession(id, "logs")

	if !cancelled {
		t.Fatal("endSession must cancel the stream")
	}
	if a.getSession(id) == nil {
		t.Fatal("a pre-ack endSession must defer removal until AckSubscribed")
	}
	if len(rec.snapshot()) != 0 {
		t.Fatal("the end event must be buffered, not emitted, before ack")
	}

	a.AckSubscribed(id)

	got := rec.snapshot()
	if len(got) != 1 || got[0].event != "logs:end:"+id {
		t.Fatalf("flush = %+v, want the buffered end event", got)
	}
	if a.getSession(id) != nil {
		t.Fatal("a session that ended before ack must be removed after the flush")
	}
}

// The pre-ack buffer drops old chunks after reaching its cap.
func TestEmitCapsPreAckBufferAndFlagsDrops(t *testing.T) {
	a, rec := newTestApp()
	s := &session{}
	id := a.addSession(s)
	event := "logs:out:" + id

	chunk := strings.Repeat("x", 1<<20) // 1 MiB
	for range 6 {                       // 6 MiB total > 4 MiB cap
		a.emit(s, event, chunk)
	}

	s.mu.Lock()
	buffered := s.bufferedBytes
	s.mu.Unlock()
	if buffered > maxPreAckBufferBytes {
		t.Fatalf("pre-ack buffer holds %d bytes, cap is %d", buffered, maxPreAckBufferBytes)
	}

	a.AckSubscribed(id)
	got := rec.snapshot()
	if len(got) == 0 || !strings.Contains(got[0].data, "dropped") {
		t.Fatalf("flush must lead with a drop notice, got first event %+v", got[0])
	}
	var total int
	for _, e := range got[1:] {
		total += len(e.data)
	}
	if total > maxPreAckBufferBytes || total == 0 {
		t.Fatalf("flushed %d data bytes, want the capped tail (0 < n <= %d)", total, maxPreAckBufferBytes)
	}
}

// A session whose frontend never acks is reaped after ackTimeout.
func TestUnackedSessionIsReaped(t *testing.T) {
	old := ackTimeout
	ackTimeout = 20 * time.Millisecond
	defer func() { ackTimeout = old }()

	a, _ := newTestApp()
	cancelled := make(chan struct{})
	var once sync.Once
	id := a.addSession(&session{
		kind:   "logs",
		cancel: func() { once.Do(func() { close(cancelled) }) },
	})

	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("unacked session was not cancelled by the reaper")
	}
	deadline := time.Now().Add(2 * time.Second)
	for a.getSession(id) != nil {
		if time.Now().After(deadline) {
			t.Fatal("unacked session was not removed by the reaper")
		}
		time.Sleep(time.Millisecond)
	}
}

// An acked session must NOT be reaped: the ack stops the timer.
func TestAckedSessionSurvivesAckTimeout(t *testing.T) {
	old := ackTimeout
	ackTimeout = 20 * time.Millisecond
	defer func() { ackTimeout = old }()

	a, _ := newTestApp()
	id := a.addSession(&session{kind: "logs", cancel: func() {}})
	a.AckSubscribed(id)

	time.Sleep(100 * time.Millisecond)
	if a.getSession(id) == nil {
		t.Fatal("an acked session must survive the ack timeout")
	}
}

// StopStream cancels a live session and is a no-op (not a panic) for an unknown id.
func TestStopStreamCancelsAndToleratesUnknownID(t *testing.T) {
	a, _ := newTestApp()
	cancelled := false
	id := a.addSession(&session{cancel: func() { cancelled = true }})

	a.StopStream(id)
	if !cancelled {
		t.Fatal("StopStream must cancel the session")
	}

	a.StopStream("does-not-exist") // must not panic
}

// Scale calls must reject a replica count outside int32 before the cast and before touching any cluster client.
func TestScaleRejectsOutOfRangeReplicasBeforeConnecting(t *testing.T) {
	a, _ := newTestApp()
	for _, replicas := range []int{-1, int(math.MaxInt32) + 1} {
		err := a.ScaleDeployment("dev", "prod", "web", "", replicas)
		if err == nil || !strings.Contains(err.Error(), "replica count") {
			t.Errorf("ScaleDeployment(%d) err = %v, want replica-count error", replicas, err)
		}
		err = a.ScaleStatefulSet("dev", "prod", "db", "", replicas)
		if err == nil || !strings.Contains(err.Error(), "replica count") {
			t.Errorf("ScaleStatefulSet(%d) err = %v, want replica-count error", replicas, err)
		}
	}
	err := a.ScaleDeployment("dev", "prod", "web", "", 3)
	if err == nil || !strings.Contains(err.Error(), "not initialised") {
		t.Errorf("ScaleDeployment(3) err = %v, want uninitialised-client error (validation passed)", err)
	}
}

func TestLogStartsRejectNegativeWindowsBeforeConnecting(t *testing.T) {
	a, _ := newTestApp()
	if _, err := a.StartPodLogs("dev", "prod", "web", "", "app", false, false, -1, 0); err == nil {
		t.Fatal("StartPodLogs accepted a negative tail")
	}
	if _, err := a.StartAggregatedLogs("dev", "deployment", "prod", "api", false, false, 200, -1); err == nil {
		t.Fatal("StartAggregatedLogs accepted a negative since window")
	}
}

// ResizeExec delivers valid dimensions and drops out-of-range ones before the uint16 cast.
func TestResizeExecClampsAndDelivers(t *testing.T) {
	a, _ := newTestApp()
	s := &session{resize: make(chan core.TerminalSize, 1)}
	id := a.addSession(s)

	a.ResizeExec(id, 120, 32)
	select {
	case sz := <-s.resize:
		if sz.Cols != 120 || sz.Rows != 32 {
			t.Fatalf("delivered %+v, want 120x32", sz)
		}
	default:
		t.Fatal("a valid resize was not delivered")
	}

	for _, d := range []struct{ cols, rows int }{
		{0, 32}, {120, 0}, {-1, 10}, {maxTerminalDim + 1, 32}, {32, maxTerminalDim + 1},
	} {
		a.ResizeExec(id, d.cols, d.rows)
		if len(s.resize) != 0 {
			t.Fatalf("out-of-range resize %+v should have been dropped", d)
		}
	}

	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	a.ResizeExec(id, 100, 40)
	if len(s.resize) != 0 {
		t.Fatal("resize on a closed session must be dropped (send on closed chan would panic)")
	}

	a.ResizeExec("missing", 80, 24) // unknown id: no-op, no panic
}

// SendExecInput is a no-op for an unknown session and for a non-exec session.
func TestSendExecInputNoopsWithoutInputQueue(t *testing.T) {
	a, _ := newTestApp()

	if err := a.SendExecInput("missing", "x"); err != nil {
		t.Fatalf("unknown id should be a no-op, got %v", err)
	}

	id := a.addSession(&session{}) // input == nil → logs/port-forward session
	if err := a.SendExecInput(id, "x"); err != nil {
		t.Fatalf("a session without an input queue should be a no-op, got %v", err)
	}
}

// scriptedReadCloser yields each read in order, then finalErr (default io.EOF).
type scriptedReadCloser struct {
	reads    [][]byte
	finalErr error
	i        int
	closed   bool
}

func (r *scriptedReadCloser) Read(p []byte) (int, error) {
	if r.i >= len(r.reads) {
		if r.finalErr != nil {
			return 0, r.finalErr
		}
		return 0, io.EOF
	}
	n := copy(p, r.reads[r.i])
	r.i++
	return n, nil
}

func (r *scriptedReadCloser) Close() error { r.closed = true; return nil }

func outData(events []recordedEvent, event string) string {
	var sb strings.Builder
	for _, e := range events {
		if e.event == event {
			sb.WriteString(e.data)
		}
	}
	return sb.String()
}

// pumpLogs must hold back the trailing bytes of a multi-byte rune split across two reads.
func TestPumpLogsReassemblesSplitRuneAndEnds(t *testing.T) {
	a, rec := newTestApp()
	s := &session{cancel: func() {}, subscribed: true} // emit straight to the recorder
	id := a.addSession(s)
	event := "logs:out:" + id

	// "a€b": the euro sign (0xE2 0x82 0xAC) is split across the read boundary.
	rc := &scriptedReadCloser{reads: [][]byte{
		[]byte("a\xe2"),
		[]byte("\x82\xacb"),
	}}
	a.pumpLogs(context.Background(), id, rc)

	got := rec.snapshot()
	if data := outData(got, event); data != "a€b" {
		t.Fatalf("reassembled output = %q, want %q", data, "a€b")
	}
	if len(got) == 0 || got[len(got)-1].event != "logs:end:"+id {
		t.Fatalf("expected a trailing logs:end event, got %+v", got)
	}
	if !rc.closed {
		t.Fatal("pumpLogs must close the underlying reader")
	}
	if a.getSession(id) != nil {
		t.Fatal("pumpLogs must end (remove) the session")
	}
}

// eventWriter must give chunked writes the same UTF-8 treatment as pumpLogs.
func TestEventWriterReassemblesSplitRune(t *testing.T) {
	a, rec := newTestApp()
	s := &session{subscribed: true} // emit straight to the recorder
	id := a.addSession(s)
	event := "exec:out:" + id
	w := &eventWriter{app: a, sess: s, event: event}

	// "a€b": the euro sign (0xE2 0x82 0xAC) is split across the Write boundary.
	for _, part := range [][]byte{[]byte("a\xe2"), []byte("\x82\xacb")} {
		n, err := w.Write(part)
		if err != nil || n != len(part) {
			t.Fatalf("Write(%q) = (%d, %v), want the full chunk accepted", part, n, err)
		}
	}

	if data := outData(rec.snapshot(), event); data != "a€b" {
		t.Fatalf("emitted %q, want %q reassembled across writes", data, "a€b")
	}
	for _, e := range rec.snapshot() {
		if strings.ContainsRune(e.data, '�') {
			t.Fatalf("emitted a replacement character: %q", e.data)
		}
	}
}

// A non-EOF read error on a live stream is surfaced to the frontend as a notice rather than ending silently.
func TestPumpLogsSurfacesNonEOFError(t *testing.T) {
	a, rec := newTestApp()
	s := &session{cancel: func() {}, subscribed: true}
	id := a.addSession(s)

	rc := &scriptedReadCloser{
		reads:    [][]byte{[]byte("hi")},
		finalErr: io.ErrUnexpectedEOF,
	}
	a.pumpLogs(context.Background(), id, rc)

	out := outData(rec.snapshot(), "logs:out:"+id)
	if !strings.Contains(out, "hi") || !strings.Contains(out, "[log stream ended]") {
		t.Fatalf("output = %q, want the data plus a stream-ended notice", out)
	}
}
