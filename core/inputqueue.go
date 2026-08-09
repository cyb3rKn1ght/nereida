package core

import (
	"context"
	"errors"
	"io"
	"sync"
)

// InputQueue feeds an exec session's stdin without letting a slow or stalled container block the caller.
//
// InputQueue puts a bounded channel and a single writer goroutine between the handler and the pipe.
type InputQueue struct {
	ch       chan []byte
	closed   chan struct{}
	closeOne sync.Once
}

// ErrInputClosed is returned by Send after the queue (or its session) is closed.
var ErrInputClosed = errors.New("exec input stream is closed")

// NewInputQueue starts a writer goroutine that drains queued input into w.
func NewInputQueue(w io.WriteCloser, queueSize int) *InputQueue {
	if queueSize < 1 {
		queueSize = 1
	}
	q := &InputQueue{
		ch:     make(chan []byte, queueSize),
		closed: make(chan struct{}),
	}
	go func() {
		defer func() { _ = w.Close() }()
		for {
			select {
			case data := <-q.ch:
				if _, err := w.Write(data); err != nil {
					return // reader gone; stop draining
				}
			case <-q.closed:
				return
			}
		}
	}()
	return q
}

// Send enqueues input for the writer goroutine.
func (q *InputQueue) Send(ctx context.Context, data string) error {
	select {
	case <-q.closed:
		return ErrInputClosed
	default:
	}
	select {
	case q.ch <- []byte(data):
		return nil
	case <-q.closed:
		return ErrInputClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close stops the writer goroutine and closes the underlying writer.
func (q *InputQueue) Close() {
	q.closeOne.Do(func() { close(q.closed) })
}
