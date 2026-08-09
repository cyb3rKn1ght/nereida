package mcpserver

import (
	"context"
	"math"
	"testing"
	"time"
)

// C26: a caller-supplied command timeout is clamped to a documented maximum.
func TestRequestContextClampsTimeout(t *testing.T) {
	for _, secs := range []int{maxRequestTimeoutSeconds + 1, 1 << 40, math.MaxInt32, math.MaxInt64} {
		ctx, cancel := requestContext(context.Background(), secs)
		dl, ok := ctx.Deadline()
		cancel()
		if !ok {
			t.Fatalf("timeoutSeconds=%d produced no deadline", secs)
		}
		d := time.Until(dl)
		if d <= 0 {
			t.Fatalf("timeoutSeconds=%d produced a non-positive timeout %v (overflow)", secs, d)
		}
		if d > (maxRequestTimeoutSeconds+5)*time.Second {
			t.Fatalf("timeoutSeconds=%d not clamped: %v", secs, d)
		}
	}

	for _, secs := range []int{0, -5} {
		ctx, cancel := requestContext(context.Background(), secs)
		dl, ok := ctx.Deadline()
		cancel()
		if !ok {
			t.Fatalf("timeoutSeconds=%d produced no deadline", secs)
		}
		if d := time.Until(dl); d < defaultRequestTimeout-5*time.Second || d > defaultRequestTimeout+5*time.Second {
			t.Fatalf("timeoutSeconds=%d should use the default %v, got %v", secs, defaultRequestTimeout, d)
		}
	}
}

// C06: the session map is capped.
func TestAddSessionEnforcesLimit(t *testing.T) {
	s := newServerState()
	for i := range maxSessions {
		if _, err := s.addSession(func() {}); err != nil {
			t.Fatalf("session %d unexpectedly rejected: %v", i, err)
		}
	}
	if _, err := s.addSession(func() {}); err == nil {
		t.Fatal("expected the session cap to reject the next session")
	}
}
