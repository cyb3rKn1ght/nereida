package assistant

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestBridgeOpenAIToolsSchema(t *testing.T) {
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
	out, err := bridgeOpenAITools(in)
	if err != nil {
		t.Fatalf("bridgeOpenAITools: %v", err)
	}
	if len(out) != 1 || out[0].OfFunction == nil {
		t.Fatalf("unexpected bridge output: %+v", out)
	}
	fn := out[0].OfFunction.Function
	if fn.Name != "demo" {
		t.Errorf("name = %q, want demo", fn.Name)
	}
	if fn.Description.Value != "demo tool" {
		t.Errorf("description = %q, want demo tool", fn.Description.Value)
	}
	props, ok := fn.Parameters["properties"].(map[string]any)
	if !ok || props["pod"] == nil {
		t.Errorf("parameters.properties not preserved: %+v", fn.Parameters)
	}
	req, ok := fn.Parameters["required"].([]any)
	if !ok || len(req) != 1 || req[0] != "pod" {
		t.Errorf("parameters.required not preserved: %+v", fn.Parameters)
	}
}

// TestResolveOpenAIKeyPrecedence mirrors TestResolveAPIKeyPrecedence for the OpenAI engine.
func TestResolveOpenAIKeyPrecedence(t *testing.T) {
	a := &Assistant{}
	t.Setenv("OPENAI_API_KEY", "") // registers restore of the real value
	_ = os.Unsetenv("OPENAI_API_KEY")

	if got := a.resolveOpenAIKey(); got != "" {
		t.Fatalf("resolveOpenAIKey() with no source = %q, want empty", got)
	}
	if _, _, configured := a.OpenAIConfig(); configured {
		t.Fatal("OpenAIConfig() configured with no key and no base URL")
	}

	t.Setenv("OPENAI_API_KEY", "env-key")
	if got := a.resolveOpenAIKey(); got != "env-key" {
		t.Fatalf("resolveOpenAIKey() = %q, want env-key", got)
	}

	a.SetOpenAIConfig("", "", "in-app-key")
	if got := a.resolveOpenAIKey(); got != "in-app-key" {
		t.Fatalf("resolveOpenAIKey() = %q, want the in-app key to win over env", got)
	}

	// Re-saving other settings with a blank key keeps the stored key.
	a.SetOpenAIConfig("http://localhost:1234/v1", "some-model", "")
	if got := a.resolveOpenAIKey(); got != "in-app-key" {
		t.Fatalf("resolveOpenAIKey() = %q, want stored key kept on blank re-save", got)
	}

	// A custom base URL alone counts as configured (local servers need no key).
	b := &Assistant{}
	_ = os.Unsetenv("OPENAI_API_KEY")
	b.SetOpenAIConfig("http://localhost:11434/v1", "", "")
	if _, _, configured := b.OpenAIConfig(); !configured {
		t.Fatal("OpenAIConfig() not configured despite custom base URL")
	}

	// Defaults echo through OpenAIConfig.
	if _, model, _ := b.OpenAIConfig(); model != defaultOpenAIModel {
		t.Fatalf("OpenAIConfig() model = %q, want default %q", model, defaultOpenAIModel)
	}
}

// TestSendOpenAIAgentLoop runs one full turn against a fake chat-completions SSE server.
func TestSendOpenAIAgentLoop(t *testing.T) {
	var calls atomic.Int32
	var secondBody atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		switch calls.Add(1) {
		case 1:
			if !strings.Contains(string(body), `"list_contexts"`) {
				t.Errorf("first request carries no bridged tools: %.200s", body)
			}
			_, _ = fmt.Fprint(w, `data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"list_contexts","arguments":"{}"}}]},"finish_reason":null}]}`+"\n\n")
			_, _ = fmt.Fprint(w, `data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`+"\n\n")
			_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		default:
			secondBody.Store(string(body))
			_, _ = fmt.Fprint(w, `data: {"id":"c2","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"role":"assistant","content":"Hello "},"finish_reason":null}]}`+"\n\n")
			_, _ = fmt.Fprint(w, `data: {"id":"c2","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"content":"world"},"finish_reason":null}]}`+"\n\n")
			_, _ = fmt.Fprint(w, `data: {"id":"c2","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`+"\n\n")
			_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		}
	}))
	defer srv.Close()

	ctx := t.Context()
	a, err := New(ctx)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer a.Close()
	if err := a.SetEngine(EngineOpenAI); err != nil {
		t.Fatalf("SetEngine: %v", err)
	}
	a.SetOpenAIConfig(srv.URL, "test-model", "test-key")

	var events []Event
	if err := a.Send(ctx, "list my contexts", func(e Event) { events = append(events, e) }); err != nil {
		t.Fatalf("Send: %v", err)
	}

	var text strings.Builder
	var toolEvents []Event
	for _, e := range events {
		switch e.Type {
		case "text":
			text.WriteString(e.Text)
		case "tool":
			toolEvents = append(toolEvents, e)
		}
	}
	if got := text.String(); got != "Hello world" {
		t.Errorf("streamed text = %q, want %q", got, "Hello world")
	}
	if len(toolEvents) != 1 || toolEvents[0].Tool != "list_contexts" {
		t.Errorf("tool events = %+v, want one list_contexts call", toolEvents)
	}

	// The follow-up request must carry the tool result addressed to the call id.
	body, _ := secondBody.Load().(string)
	if !strings.Contains(body, `"tool_call_id":"call_1"`) {
		t.Errorf("second request carries no tool result for call_1: %.300s", body)
	}

	// History committed only on success.
	a.mu.Lock()
	n := len(a.openaiMessages)
	a.mu.Unlock()
	if n != 4 {
		t.Errorf("committed history has %d messages, want 4", n)
	}
}
