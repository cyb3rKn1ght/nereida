package assistant

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestNewBridgesAllServerTools(t *testing.T) {
	ctx := t.Context()

	a, err := New(ctx)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer a.Close()

	if len(a.tools) == 0 {
		t.Fatal("expected bridged tools, got none")
	}
	names := make(map[string]bool, len(a.tools))
	for _, tool := range a.tools {
		if tool.OfTool == nil {
			t.Fatal("bridged tool is not a plain custom tool")
		}
		if tool.OfTool.Name == "" {
			t.Fatal("bridged tool has empty name")
		}
		if names[tool.OfTool.Name] {
			t.Fatalf("duplicate bridged tool %q", tool.OfTool.Name)
		}
		names[tool.OfTool.Name] = true
	}
	for _, want := range []string{"list_contexts", "list_pods", "get_yaml", "read_pod_logs"} {
		if !names[want] {
			t.Errorf("expected bridged tool %q, present: %v", want, names)
		}
	}
}

// TestBridgeToolsSchema checks the schema fields the model relies on survive the conversion.
func TestBridgeToolsSchema(t *testing.T) {
	in := []*mcp.Tool{{
		Name:        "demo",
		Description: "demo tool",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"pod": map[string]any{"type": "string", "description": "pod name"},
			},
			"required": []any{"pod"},
		},
	}}
	out, err := bridgeTools(in)
	if err != nil {
		t.Fatalf("bridgeTools: %v", err)
	}
	if len(out) != 1 || out[0].OfTool == nil {
		t.Fatalf("unexpected bridge output: %+v", out)
	}
	tool := out[0].OfTool
	if tool.Name != "demo" {
		t.Errorf("name = %q, want demo", tool.Name)
	}
	props, ok := tool.InputSchema.Properties.(map[string]any)
	if !ok || props["pod"] == nil {
		t.Errorf("properties not preserved: %+v", tool.InputSchema.Properties)
	}
	if len(tool.InputSchema.Required) != 1 || tool.InputSchema.Required[0] != "pod" {
		t.Errorf("required not preserved: %+v", tool.InputSchema.Required)
	}
}

func TestCompactInput(t *testing.T) {
	got := compactInput(json.RawMessage("{\n  \"a\": 1\n}"))
	if got != `{"a":1}` {
		t.Errorf("compactInput = %q", got)
	}
	if compactInput(json.RawMessage("{not json")) != "" {
		t.Error("invalid JSON should render empty")
	}
}

func TestConsumeClaudeStream(t *testing.T) {
	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"sess-1"}`,
		`{"type":"assistant","session_id":"sess-1","message":{"content":[{"type":"text","text":"Looking at your pods."},{"type":"tool_use","name":"mcp__nereida__list_pods","input":{"namespace":"prod"}}]}}`,
		`not json — skipped`,
		`{"type":"user","session_id":"sess-1","message":{"content":[]}}`,
		`{"type":"assistant","session_id":"sess-1","message":{"content":[{"type":"text","text":"All healthy."}]}}`,
		`{"type":"result","subtype":"success","session_id":"sess-1","is_error":false,"result":"All healthy."}`,
	}, "\n")

	var events []Event
	sessionID, resultErr, err := consumeClaudeStream(strings.NewReader(stream), func(e Event) {
		events = append(events, e)
	})
	if err != nil {
		t.Fatalf("consumeClaudeStream: %v", err)
	}
	if sessionID != "sess-1" {
		t.Errorf("sessionID = %q, want sess-1", sessionID)
	}
	if resultErr != "" {
		t.Errorf("resultErr = %q, want empty", resultErr)
	}
	want := []Event{
		{Type: "text", Text: "Looking at your pods."},
		{Type: "tool", Tool: "list_pods", Input: `{"namespace":"prod"}`},
		{Type: "text", Text: "All healthy."},
	}
	if len(events) != len(want) {
		t.Fatalf("events = %+v, want %+v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Errorf("event[%d] = %+v, want %+v", i, events[i], want[i])
		}
	}
}

func TestConsumeClaudeStreamError(t *testing.T) {
	stream := `{"type":"result","subtype":"error_during_execution","session_id":"sess-2","is_error":true,"result":"credit exhausted"}`
	_, resultErr, err := consumeClaudeStream(strings.NewReader(stream), func(Event) {})
	if err != nil {
		t.Fatalf("consumeClaudeStream: %v", err)
	}
	if resultErr != "credit exhausted" {
		t.Errorf("resultErr = %q, want %q", resultErr, "credit exhausted")
	}
}

func TestConsumeCodexStream(t *testing.T) {
	stream := strings.Join([]string{
		`{"type":"thread.started","thread_id":"0199a213-81c0-7800-8aa1-bbab2a035a53"}`,
		`{"type":"turn.started"}`,
		`{"type":"item.started","item":{"id":"item-1","type":"mcp_tool_call","server":"nereida","tool":"list_pods","arguments":{"namespace":"prod"}}}`,
		`{"type":"item.completed","item":{"id":"item-1","type":"mcp_tool_call","server":"nereida","tool":"list_pods","arguments":{"namespace":"prod"}}}`,
		`not json - skipped`,
		`{"type":"item.completed","item":{"id":"item-2","type":"agent_message","text":"The checkout pod is crashlooping."}}`,
		`{"type":"turn.completed","usage":{"input_tokens":10,"output_tokens":5}}`,
	}, "\n")

	var events []Event
	threadID, resultErr, err := consumeCodexStream(strings.NewReader(stream), func(e Event) {
		events = append(events, e)
	})
	if err != nil {
		t.Fatalf("consumeCodexStream: %v", err)
	}
	if threadID != "0199a213-81c0-7800-8aa1-bbab2a035a53" {
		t.Errorf("threadID = %q", threadID)
	}
	if resultErr != "" {
		t.Errorf("resultErr = %q, want empty", resultErr)
	}
	want := []Event{
		{Type: "tool", Tool: "list_pods", Input: `{"namespace":"prod"}`},
		{Type: "text", Text: "The checkout pod is crashlooping."},
	}
	if len(events) != len(want) {
		t.Fatalf("events = %+v, want %+v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Errorf("event[%d] = %+v, want %+v", i, events[i], want[i])
		}
	}
}

func TestConsumeCodexStreamError(t *testing.T) {
	stream := `{"type":"turn.failed","error":{"message":"not logged in"}}`
	_, resultErr, err := consumeCodexStream(strings.NewReader(stream), func(Event) {})
	if err != nil {
		t.Fatalf("consumeCodexStream: %v", err)
	}
	if resultErr != "not logged in" {
		t.Errorf("resultErr = %q, want %q", resultErr, "not logged in")
	}
}

func TestSetEngine(t *testing.T) {
	a := &Assistant{engine: EngineAPI}
	if err := a.SetEngine(EngineClaudeCode); err != nil {
		t.Fatalf("SetEngine(claude-code): %v", err)
	}
	if a.Engine() != EngineClaudeCode {
		t.Errorf("Engine() = %q, want claude-code", a.Engine())
	}
	if err := a.SetEngine(EngineCodex); err != nil {
		t.Fatalf("SetEngine(codex): %v", err)
	}
	if a.Engine() != EngineCodex {
		t.Errorf("Engine() = %q, want codex", a.Engine())
	}
	if err := a.SetEngine("bogus"); err == nil {
		t.Error("SetEngine(bogus) should error")
	}
}

// TestResolveAPIKeyPrecedence covers the in-app key > process env ordering and the empty fallback.
func TestResolveAPIKeyPrecedence(t *testing.T) {
	a := &Assistant{}
	t.Setenv("ANTHROPIC_API_KEY", "") // registers restore of the real value
	_ = os.Unsetenv("ANTHROPIC_API_KEY")

	if got := a.resolveAPIKey(); got != "" {
		t.Fatalf("resolveAPIKey() with no source = %q, want empty", got)
	}
	if a.Configured() {
		t.Fatal("Configured() = true with no key available")
	}

	t.Setenv("ANTHROPIC_API_KEY", "env-key")
	if got := a.resolveAPIKey(); got != "env-key" {
		t.Fatalf("resolveAPIKey() = %q, want env-key", got)
	}

	a.SetAPIKey("in-app-key")
	if got := a.resolveAPIKey(); got != "in-app-key" {
		t.Fatalf("resolveAPIKey() = %q, want the in-app key to win over env", got)
	}

	a.SetAPIKey("")
	if got := a.resolveAPIKey(); got != "env-key" {
		t.Fatalf("resolveAPIKey() = %q, want fallback to env after clearing in-app key", got)
	}
	if !a.Configured() {
		t.Fatal("Configured() = false with env key present")
	}
}

// TestNewDefaultsEngineByKeyAndCLI pins New's default-engine choice.
func TestNewDefaultsEngineByKeyAndCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stub-executable PATH trick requires unix exec semantics")
	}
	ctx := t.Context()

	// A fake `claude` enables availability checks.
	dir := t.TempDir()
	//nolint:gosec // stub CLI must be executable for the PATH lookup test
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("ANTHROPIC_API_KEY", "")
	_ = os.Unsetenv("ANTHROPIC_API_KEY")

	a, err := New(ctx)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got := a.Engine(); got != EngineClaudeCode {
		t.Errorf("Engine() = %q, want claude-code (no key, CLI present)", got)
	}
	a.Close()

	t.Setenv("ANTHROPIC_API_KEY", "sk-test")
	b, err := New(ctx)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got := b.Engine(); got != EngineAPI {
		t.Errorf("Engine() = %q, want api (key available)", got)
	}
	b.Close()
}

func TestNewDefaultsToCodexWhenItIsTheOnlyCredentialFreeCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stub-executable PATH trick requires unix exec semantics")
	}
	ctx := t.Context()

	dir := t.TempDir()
	//nolint:gosec // stub CLI must be executable for the PATH lookup test
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("ANTHROPIC_API_KEY", "")
	_ = os.Unsetenv("ANTHROPIC_API_KEY")

	a, err := New(ctx)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer a.Close()
	if got := a.Engine(); got != EngineCodex {
		t.Errorf("Engine() = %q, want codex", got)
	}
}

func TestSendCodexStreamsAndResumes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake Codex CLI uses a shell script")
	}
	dir := t.TempDir()
	argsPath := filepath.Join(dir, "args")
	envPath := filepath.Join(dir, "env")
	script := `#!/bin/sh
printf '%s\n' "$@" > "$CODEX_TEST_ARGS"
printf '%s\n' "${CODEX_API_KEY-unset}" > "$CODEX_TEST_ENV"
cat >/dev/null
printf '%s\n' \
  '{"type":"thread.started","thread_id":"thread-123"}' \
  '{"type":"item.started","item":{"id":"tool-1","type":"mcp_tool_call","server":"nereida","tool":"get_events","arguments":{"namespace":"prod"}}}' \
  '{"type":"item.completed","item":{"id":"msg-1","type":"agent_message","text":"Found warning events."}}' \
  '{"type":"turn.completed"}'
`
	//nolint:gosec // fake Codex CLI must be executable to run as a subprocess
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("CODEX_TEST_ARGS", argsPath)
	t.Setenv("CODEX_TEST_ENV", envPath)
	t.Setenv("CODEX_API_KEY", "must-not-leak")

	ctx := t.Context()
	a, err := New(ctx)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer a.Close()
	if err := a.SetEngine(EngineCodex); err != nil {
		t.Fatalf("SetEngine: %v", err)
	}

	var events []Event
	if err := a.Send(ctx, "inspect prod", func(e Event) { events = append(events, e) }); err != nil {
		t.Fatalf("first Send: %v", err)
	}
	if len(events) != 2 || events[0].Tool != "get_events" || events[1].Text != "Found warning events." {
		t.Fatalf("events = %+v", events)
	}
	if got := strings.TrimSpace(readTestFile(t, envPath)); got != "unset" {
		t.Errorf("CODEX_API_KEY inherited by child: %q", got)
	}
	firstArgs := readTestFile(t, argsPath)
	for _, want := range []string{
		"--ask-for-approval\nnever",
		"--sandbox\nread-only",
		"--ignore-user-config",
		"developer_instructions=",
		"mcp_servers.nereida.command=",
		"mcp_servers.nereida.required=true",
	} {
		if !strings.Contains(firstArgs, want) {
			t.Errorf("first args missing %q:\n%s", want, firstArgs)
		}
	}
	if strings.Contains(firstArgs, "\nresume\n") {
		t.Fatalf("first turn unexpectedly resumed:\n%s", firstArgs)
	}

	if err := a.Send(ctx, "show details", func(Event) {}); err != nil {
		t.Fatalf("second Send: %v", err)
	}
	secondArgs := readTestFile(t, argsPath)
	if !strings.Contains(secondArgs, "\nresume\nthread-123\n-\n") {
		t.Fatalf("second turn did not resume thread:\n%s", secondArgs)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	//nolint:gosec // path is a test-controlled temp file
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestTruncateToolResult pins the byte bound and the rune-boundary cut.
func TestTruncateToolResult(t *testing.T) {
	if got := truncateToolResult("short"); got != "short" {
		t.Fatalf("short input changed: %q", got)
	}
	exact := strings.Repeat("a", maxToolResultBytes)
	if got := truncateToolResult(exact); got != exact {
		t.Fatal("input exactly at the limit was truncated")
	}

	// "é" is 2 bytes and starts at byte maxToolResultBytes-1.
	straddling := strings.Repeat("a", maxToolResultBytes-1) + "é" + "tail"
	got := truncateToolResult(straddling)
	if !strings.HasSuffix(got, "[result truncated: ask for a narrower slice]") {
		t.Fatal("truncated result is missing the truncation notice")
	}
	if !utf8.ValidString(got) {
		t.Fatal("truncated result is not valid UTF-8")
	}
	body := strings.TrimSuffix(got, "\n[result truncated: ask for a narrower slice]")
	if len(body) > maxToolResultBytes {
		t.Fatalf("truncated body is %d bytes, over the %d limit", len(body), maxToolResultBytes)
	}
	if strings.Contains(body, "é") || strings.Contains(body, "�") {
		t.Fatalf("straddling rune should be dropped whole, body ends %q", body[len(body)-8:])
	}
}
