package mcpserver

import (
	"context"
	"strings"
	"testing"
)

// TestReadStreamPreservesOverflow verifies that unread overflow reaches the next read.
func TestReadStreamPreservesOverflow(t *testing.T) {
	s := newServerState()
	session, err := s.addSession(func() {})
	if err != nil {
		t.Fatalf("addSession returned error: %v", err)
	}

	// One chunk larger than the read limit; the tail must survive.
	session.out <- "abcdef"
	out, err := s.readStream(context.Background(), readStreamArgs{ID: session.id, MaxBytes: 4})
	if err != nil {
		t.Fatalf("readStream returned error: %v", err)
	}
	if out.Text != "abcd" {
		t.Fatalf("first read = %q, want %q", out.Text, "abcd")
	}
	if !out.Active {
		t.Fatalf("first read marked inactive while producer is open")
	}

	// Producer finishes; the leftover tail then the closed channel are read.
	s.closeSessionOutput(session)
	out, err = s.readStream(context.Background(), readStreamArgs{ID: session.id, MaxBytes: 1024})
	if err != nil {
		t.Fatalf("readStream returned error: %v", err)
	}
	if out.Text != "ef" {
		t.Fatalf("second read = %q, want carried-over %q", out.Text, "ef")
	}
	if out.Active {
		t.Fatalf("second read should report the drained stream inactive")
	}

	if _, err := s.getSession(session.id); err == nil {
		t.Fatalf("drained session was not removed from the map")
	}
}

// TestMaxBytesClamps verifies the caller-supplied byte limit is bounded.
func TestMaxBytesClamps(t *testing.T) {
	cases := []struct {
		name string
		in   int64
		want int64
	}{
		{"zero uses default", 0, defaultMaxBytes},
		{"negative uses default", -5, defaultMaxBytes},
		{"in range passes through", 4096, 4096},
		{"oversized is capped", maxAllowedBytes + 1, maxAllowedBytes},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := maxBytes(tc.in); got != tc.want {
				t.Errorf("maxBytes(%d) = %d, want %d", tc.in, got, tc.want)
			}
		})
	}
}

// TestStopStreamIdempotent confirms stopping an already-retired stream succeeds rather than erroring.
func TestStopStreamIdempotent(t *testing.T) {
	s := newServerState()
	out, err := s.stopStream(context.Background(), streamIDArgs{ID: "missing"})
	if err != nil {
		t.Fatalf("stopStream on unknown id returned error: %v", err)
	}
	if !out.OK {
		t.Fatalf("stopStream on unknown id returned not-ok")
	}
}

// TestStripLastApplied verifies the kubectl last-applied annotation is dropped
// from tool-served YAML while other annotations and fields survive.
func TestStripLastApplied(t *testing.T) {
	manifest := `apiVersion: v1
kind: ConfigMap
metadata:
  annotations:
    kubectl.kubernetes.io/last-applied-configuration: |
      {"apiVersion":"v1","data":{"token":"hunter2"}}
    team: payments
  name: app-config
  namespace: prod
data:
  key: value
`
	got := stripLastApplied(manifest)
	if strings.Contains(got, "last-applied-configuration") || strings.Contains(got, "hunter2") {
		t.Fatalf("last-applied annotation survived:\n%s", got)
	}
	for _, want := range []string{"team: payments", "name: app-config", "key: value"} {
		if !strings.Contains(got, want) {
			t.Fatalf("stripLastApplied dropped %q:\n%s", want, got)
		}
	}

	// Sole annotation: the now-empty annotations map goes too.
	sole := `metadata:
  annotations:
    kubectl.kubernetes.io/last-applied-configuration: '{}'
  name: x
`
	if got := stripLastApplied(sole); strings.Contains(got, "annotations") {
		t.Fatalf("empty annotations map survived:\n%s", got)
	}

	// No annotation: returned unchanged (no re-marshal reordering).
	plain := "metadata:\n  name: x\n"
	if got := stripLastApplied(plain); got != plain {
		t.Fatalf("manifest without the annotation was rewritten:\n%s", got)
	}

	// Unparseable input passes through rather than being dropped.
	if got := stripLastApplied(":\nnot yaml"); got != ":\nnot yaml" {
		t.Fatalf("unparseable manifest was rewritten: %q", got)
	}
}
