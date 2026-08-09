package core

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// fakeWriteCloser is a controllable io.WriteCloser.
type fakeWriteCloser struct {
	gate     chan struct{}
	writeErr error

	mu      sync.Mutex
	written []byte
	closed  bool
}

func (w *fakeWriteCloser) Write(p []byte) (int, error) {
	if w.gate != nil {
		<-w.gate
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.writeErr != nil {
		return 0, w.writeErr
	}
	w.written = append(w.written, p...)
	return len(p), nil
}

func (w *fakeWriteCloser) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	return nil
}

func (w *fakeWriteCloser) snapshot() (data string, closed bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return string(w.written), w.closed
}

// waitFor polls cond until it holds or the timeout elapses.
func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("condition not met within %v", timeout)
}

// Enqueued input is delivered to the underlying writer in FIFO order by the single writer goroutine.
func TestInputQueueDeliversInOrder(t *testing.T) {
	w := &fakeWriteCloser{}
	q := NewInputQueue(w, 8)
	defer q.Close()

	for _, s := range []string{"a", "b", "c"} {
		if err := q.Send(context.Background(), s); err != nil {
			t.Fatalf("Send(%q): %v", s, err)
		}
	}
	// Drain is async; wait for all three to land before asserting.
	waitFor(t, 2*time.Second, func() bool { got, _ := w.snapshot(); return got == "abc" })
}

// Close stops the goroutine, closes the underlying writer, is idempotent, and makes further Sends fail fast.
func TestInputQueueCloseClosesWriterAndRejectsSends(t *testing.T) {
	w := &fakeWriteCloser{}
	q := NewInputQueue(w, 4)

	q.Close()
	q.Close() // must be safe to call more than once

	waitFor(t, 2*time.Second, func() bool { _, closed := w.snapshot(); return closed })

	if err := q.Send(context.Background(), "x"); !errors.Is(err, ErrInputClosed) {
		t.Fatalf("Send after Close = %v, want ErrInputClosed", err)
	}
}

// When the writer stalls and the buffer fills.
func TestInputQueueBackpressureRespectsContext(t *testing.T) {
	w := &fakeWriteCloser{gate: make(chan struct{})} // every Write blocks on the gate
	q := NewInputQueue(w, 2)
	// Unblock the wedged Write first (LIFO), then close the queue.
	defer q.Close()
	defer close(w.gate)

	// The goroutine pulls one item and blocks in Write.
	var blockedErr error
	for range 6 {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		err := q.Send(ctx, "x")
		cancel()
		if err != nil {
			blockedErr = err
			break
		}
	}
	if !errors.Is(blockedErr, context.DeadlineExceeded) {
		t.Fatalf("a full buffer should block Send until the deadline, got %v", blockedErr)
	}
}

// A write error means the reader is gone.
func TestInputQueueWriterErrorClosesWriter(t *testing.T) {
	w := &fakeWriteCloser{writeErr: errors.New("reader gone")}
	q := NewInputQueue(w, 4)
	defer q.Close()

	if err := q.Send(context.Background(), "x"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	waitFor(t, 2*time.Second, func() bool { _, closed := w.snapshot(); return closed })
}
