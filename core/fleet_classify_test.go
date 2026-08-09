package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"reflect"
	"syscall"
	"testing"
)

// C07: only concrete connection-establishment failures should evict a cached client.
func TestIsUnreachableClassifiesOnlyConnectionFailures(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"context canceled", context.Canceled, false},
		{"deadline exceeded", context.DeadlineExceeded, false},
		{"connection refused (syscall)", syscall.ECONNREFUSED, true},
		{"host unreachable (syscall)", syscall.EHOSTUNREACH, true},
		{"wrapped connection refused", fmt.Errorf("list pods: %w", syscall.ECONNREFUSED), true},
		{"dial OpError", &net.OpError{Op: "dial", Err: errors.New("connect: connection refused")}, true},
		{"DNS no-such-host", &net.DNSError{Err: "no such host", Name: "api.example"}, true},
		{"dial tcp string", errors.New("Get \"https://x:6443/api\": dial tcp 1.2.3.4:6443: connect: connection refused"), true},
		// Must NOT evict:
		{"post-connection read timeout", &net.OpError{Op: "read", Err: errors.New("i/o timeout")}, false},
		{"auth/RBAC error", errors.New("Unauthorized"), false},
		{"generic server error", errors.New("the server could not find the requested resource"), false},
	}
	for _, tc := range cases {
		if got := isUnreachable(tc.err); got != tc.want {
			t.Errorf("%s: isUnreachable = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// C23: a fan-out must not hit the same context more than once.
func TestDedupeContextsPreservesFirstOccurrenceOrder(t *testing.T) {
	got := dedupeContexts([]string{"a", "b", "a", "c", "b", "a"})
	want := []string{"a", "b", "c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("dedupeContexts = %v, want %v", got, want)
	}
}
