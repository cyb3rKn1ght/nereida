package mcpserver

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

// chunkReader hands out its chunks one Read at a time, then returns err (or EOF).
// It lets a test split a multi-byte rune across reads to exercise the carry logic.
type chunkReader struct {
	chunks [][]byte
	i      int
	err    error
}

func (r *chunkReader) Read(p []byte) (int, error) {
	if r.i >= len(r.chunks) {
		if r.err != nil {
			return 0, r.err
		}
		return 0, io.EOF
	}
	n := copy(p, r.chunks[r.i])
	r.i++
	return n, nil
}

func (r *chunkReader) Close() error { return nil }

// drain collects everything pumpReader writes until the output channel closes.
func drain(session *streamSession) <-chan string {
	done := make(chan string, 1)
	go func() {
		var b strings.Builder
		for msg := range session.out {
			b.WriteString(msg)
		}
		done <- b.String()
	}()
	return done
}

// TestPumpReaderReassemblesSplitRune verifies a multi-byte rune split across two
// reads is buffered and emitted whole, never as two broken halves.
func TestPumpReaderReassemblesSplitRune(t *testing.T) {
	s := newServerState()
	session, err := s.addSession(func() {})
	if err != nil {
		t.Fatalf("addSession: %v", err)
	}
	out := drain(session)

	// "é" is 0xC3 0xA9; deliver each byte in its own Read.
	rc := &chunkReader{chunks: [][]byte{{0xC3}, {0xA9}, []byte("z")}}
	s.pumpReader(context.Background(), session, rc)

	if got := <-out; got != "éz" {
		t.Fatalf("pumpReader emitted %q, want %q", got, "éz")
	}
}

// TestPumpReaderReportsStreamError verifies a non-EOF read error is surfaced to
// the consumer as a trailing marker rather than being swallowed.
func TestPumpReaderReportsStreamError(t *testing.T) {
	s := newServerState()
	session, err := s.addSession(func() {})
	if err != nil {
		t.Fatalf("addSession: %v", err)
	}
	out := drain(session)

	rc := &chunkReader{chunks: [][]byte{[]byte("hi")}, err: errors.New("boom")}
	s.pumpReader(context.Background(), session, rc)

	got := <-out
	if !strings.HasPrefix(got, "hi") || !strings.Contains(got, "[stream ended] boom") {
		t.Fatalf("pumpReader output = %q, want payload then error marker", got)
	}
}

// TestPumpReaderCleanEOFHasNoMarker verifies a normal EOF ends the stream
// silently, without appending a spurious error marker.
func TestPumpReaderCleanEOFHasNoMarker(t *testing.T) {
	s := newServerState()
	session, err := s.addSession(func() {})
	if err != nil {
		t.Fatalf("addSession: %v", err)
	}
	out := drain(session)

	rc := &chunkReader{chunks: [][]byte{[]byte("all done")}}
	s.pumpReader(context.Background(), session, rc)

	if got := <-out; got != "all done" {
		t.Fatalf("pumpReader output = %q, want clean payload", got)
	}
}

func TestResolveSelector(t *testing.T) {
	s := newServerState()
	ctx := context.Background()

	cases := []struct {
		name                     string
		kind, namespace, nm, raw string
		want                     string
		wantErr                  bool
	}{
		{name: "raw selector passes through", namespace: "prod", raw: "app=web", want: "app=web"},
		{name: "raw selector without namespace errors", raw: "app=web", wantErr: true},
		{name: "missing kind and name errors", namespace: "prod", wantErr: true},
		{name: "kind without name errors", kind: "deployment", namespace: "prod", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// svc is only dereferenced once raw/kind/name validation passes, so
			// these branches are exercised with a nil service.
			got, err := s.resolveSelector(ctx, nil, tc.kind, tc.namespace, tc.nm, tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("resolveSelector(%+v) = %q, want error", tc, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveSelector(%+v) returned error: %v", tc, err)
			}
			if got != tc.want {
				t.Fatalf("resolveSelector = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBoolDefault(t *testing.T) {
	tr, fa := true, false
	cases := []struct {
		name     string
		v        *bool
		fallback bool
		want     bool
	}{
		{"nil takes fallback true", nil, true, true},
		{"nil takes fallback false", nil, false, false},
		{"explicit true overrides fallback", &tr, false, true},
		{"explicit false overrides fallback", &fa, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := boolDefault(tc.v, tc.fallback); got != tc.want {
				t.Errorf("boolDefault = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReadLimited(t *testing.T) {
	t.Run("under limit returns all without overflow", func(t *testing.T) {
		text, over, err := readLimited(strings.NewReader("hello"), 10)
		if err != nil {
			t.Fatalf("readLimited: %v", err)
		}
		if text != "hello" || over {
			t.Fatalf("got (%q, %v), want (%q, false)", text, over, "hello")
		}
	})

	t.Run("over limit truncates and flags overflow", func(t *testing.T) {
		text, over, err := readLimited(strings.NewReader("abcdefgh"), 4)
		if err != nil {
			t.Fatalf("readLimited: %v", err)
		}
		if text != "abcd" || !over {
			t.Fatalf("got (%q, %v), want (%q, true)", text, over, "abcd")
		}
	})

	t.Run("truncation respects UTF-8 rune boundaries", func(t *testing.T) {
		// " é" is 1 + 2 bytes; a 2-byte limit must not split the second rune.
		text, over, err := readLimited(strings.NewReader("aé"), 2)
		if err != nil {
			t.Fatalf("readLimited: %v", err)
		}
		if !over {
			t.Fatalf("expected overflow flag")
		}
		if text != "a" {
			t.Fatalf("got %q, want %q (no partial rune)", text, "a")
		}
	})
}
