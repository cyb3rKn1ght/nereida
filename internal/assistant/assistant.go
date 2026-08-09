// Package assistant implements the in-app AI agent and its MCP tool bridge.
package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"nereida/core"
	"nereida/internal/mcpserver"
	"nereida/internal/userenv"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	openai "github.com/openai/openai-go/v3"
)

const (
	// maxToolIterations bounds one Send turn.
	maxToolIterations = 25
	// maxToolResultBytes bounds a single tool result before it is sent to the model.
	maxToolResultBytes = 100 * 1024
	// maxTokens is the per-response output ceiling.
	maxTokens = 64000
)

const systemPrompt = `You are the assistant inside nereida, a local-first multi-cluster Kubernetes desktop client. You help the user inspect and diagnose their clusters.

You have read-only tools backed by the user's local kubeconfig: listing resources across contexts, reading object YAML, events, metrics, and bounded log reads. You cannot mutate anything — no scaling, deleting, or editing — and you must not claim to have done so. If the user asks for a change, explain what you found and how they can do it themselves (in nereida or with kubectl).

Tool conventions: an empty or omitted context means the user's current kubeconfig context; an empty namespace means all namespaces. Prefer bounded reads (read_pod_logs with tailLines) over streams. Keep log requests small first (e.g. tailLines 200) and widen only if needed.

Answer concisely. When you diagnosed something, lead with the conclusion, then the evidence (pod names, events, log lines).`

// Event is one assistant-stream item.
type Event struct {
	// Type is "text", "tool", or "error".
	Type  string `json:"type"`
	Text  string `json:"text,omitempty"`  // answer delta or error message
	Tool  string `json:"tool,omitempty"`  // tool name for tool events
	Input string `json:"input,omitempty"` // compact tool input
}

const (
	EngineAPI        = "api"
	EngineClaudeCode = "claude-code"
	EngineCodex      = "codex"
	EngineOpenAI     = "openai"
)

// Assistant owns one conversation with the model plus the in-process MCP session its tool calls are dispatched to.
type Assistant struct {
	mcpSession *mcp.ClientSession
	shutdown   func()
	// mcpTools is the engine-neutral tool list from the MCP server.
	mcpTools []*mcp.Tool
	tools    []anthropic.ToolUnionParam

	mu       sync.Mutex
	engine   string
	apiKey   string // in-memory override; falls back to ANTHROPIC_API_KEY
	busy     bool
	messages []anthropic.MessageParam

	// Claude Code engine state: the CLI keeps the conversation server-side.
	ccSessionID   string
	mcpConfigPath string

	// Codex engine state: the CLI persists the thread and resumes it by ID.
	codexThreadID string
	codexWorkDir  string

	// OpenAI-compatible engine state (see openai.go).
	openaiBaseURL  string
	openaiModel    string
	openaiKey      string
	openaiMessages []openai.ChatCompletionMessageParamUnion
}

// New connects the assistant to its in-memory MCP server.
func New(ctx context.Context) (*Assistant, error) {
	server, shutdown := mcpserver.NewServer(ctx)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		shutdown()
		return nil, fmt.Errorf("connect mcp server: %w", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "nereida-assistant", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		shutdown()
		return nil, fmt.Errorf("connect mcp client: %w", err)
	}
	list, err := session.ListTools(ctx, nil)
	if err != nil {
		_ = session.Close()
		shutdown()
		return nil, fmt.Errorf("list mcp tools: %w", err)
	}
	tools, err := bridgeTools(list.Tools)
	if err != nil {
		_ = session.Close()
		shutdown()
		return nil, err
	}
	a := &Assistant{mcpSession: session, shutdown: shutdown, mcpTools: list.Tools, tools: tools, engine: EngineAPI}
	// Prefer a signed-in CLI when no Anthropic API key is available.
	if a.resolveAPIKey() == "" && ClaudeCodeAvailable() {
		a.engine = EngineClaudeCode
	} else if a.resolveAPIKey() == "" && CodexAvailable() {
		a.engine = EngineCodex
	}
	return a, nil
}

// resolveAPIKey returns the API engine's key by precedence.
func (a *Assistant) resolveAPIKey() string {
	a.mu.Lock()
	key := a.apiKey
	a.mu.Unlock()
	if key == "" {
		key = os.Getenv("ANTHROPIC_API_KEY")
	}
	if key == "" {
		key = userenv.ShellVar("ANTHROPIC_API_KEY")
	}
	return key
}

// Close tears down the MCP session and every stream session the embedded server may still hold.
func (a *Assistant) Close() {
	_ = a.mcpSession.Close()
	a.shutdown()
	a.mu.Lock()
	path := a.mcpConfigPath
	a.mcpConfigPath = ""
	codexWorkDir := a.codexWorkDir
	a.codexWorkDir = ""
	a.mu.Unlock()
	if path != "" {
		_ = os.Remove(path)
	}
	if codexWorkDir != "" {
		_ = os.RemoveAll(codexWorkDir)
	}
}

func (a *Assistant) Engine() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.engine
}

// SetEngine selects which backend runs the next turn.
func (a *Assistant) SetEngine(engine string) error {
	if engine != EngineAPI && engine != EngineClaudeCode && engine != EngineCodex && engine != EngineOpenAI {
		return fmt.Errorf("unknown assistant engine %q", engine)
	}
	a.mu.Lock()
	a.engine = engine
	a.mu.Unlock()
	return nil
}

// SetAPIKey stores an in-memory API key for this app run.
func (a *Assistant) SetAPIKey(key string) {
	a.mu.Lock()
	a.apiKey = strings.TrimSpace(key)
	a.mu.Unlock()
}

// Configured reports whether an API key is available from any source.
func (a *Assistant) Configured() bool {
	return a.resolveAPIKey() != ""
}

// Reset clears the conversation history of the selected engine. Each engine
// holds its own conversation, so clearing one chat leaves the others intact.
func (a *Assistant) Reset() {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch a.engine {
	case EngineClaudeCode:
		a.ccSessionID = ""
	case EngineCodex:
		a.codexThreadID = ""
	case EngineOpenAI:
		a.openaiMessages = nil
	default:
		a.messages = nil
	}
}

func (a *Assistant) Send(ctx context.Context, prompt string, emit func(Event)) error {
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		return errors.New("a turn is already running")
	}
	a.busy = true
	engine := a.engine
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.busy = false
		a.mu.Unlock()
	}()

	switch engine {
	case EngineClaudeCode:
		return a.sendClaudeCode(ctx, prompt, emit)
	case EngineCodex:
		return a.sendCodex(ctx, prompt, emit)
	case EngineOpenAI:
		return a.sendOpenAI(ctx, prompt, emit)
	default:
		return a.sendAPI(ctx, prompt, emit)
	}
}

// sendAPI is the direct Claude API engine.
func (a *Assistant) sendAPI(ctx context.Context, prompt string, emit func(Event)) error {
	key := a.resolveAPIKey()
	if key == "" {
		return errors.New("no API key configured: set one in the assistant panel or export ANTHROPIC_API_KEY")
	}
	a.mu.Lock()
	msgs := append(append([]anthropic.MessageParam(nil), a.messages...),
		anthropic.NewUserMessage(anthropic.NewTextBlock(prompt)))
	a.mu.Unlock()

	client := anthropic.NewClient(option.WithAPIKey(key))
	adaptive := anthropic.ThinkingConfigAdaptiveParam{}

	for range maxToolIterations {
		stream := client.Messages.NewStreaming(ctx, anthropic.MessageNewParams{
			Model:     anthropic.ModelClaudeOpus4_8,
			MaxTokens: maxTokens,
			// The cache breakpoint on the system prompt also covers the tool schemas.
			System: []anthropic.TextBlockParam{{
				Text:         systemPrompt,
				CacheControl: anthropic.NewCacheControlEphemeralParam(),
			}},
			Thinking: anthropic.ThinkingConfigParamUnion{OfAdaptive: &adaptive},
			Tools:    a.tools,
			Messages: msgs,
		})

		var msg anthropic.Message
		for stream.Next() {
			event := stream.Current()
			if err := msg.Accumulate(event); err != nil {
				return err
			}
			if delta, ok := event.AsAny().(anthropic.ContentBlockDeltaEvent); ok {
				if text, ok := delta.Delta.AsAny().(anthropic.TextDelta); ok && text.Text != "" {
					emit(Event{Type: "text", Text: text.Text})
				}
			}
		}
		if err := stream.Err(); err != nil {
			return err
		}

		msgs = append(msgs, msg.ToParam())

		if msg.StopReason != anthropic.StopReasonToolUse {
			a.mu.Lock()
			a.messages = msgs
			a.mu.Unlock()
			return nil
		}

		var results []anthropic.ContentBlockParamUnion
		for _, block := range msg.Content {
			tu, ok := block.AsAny().(anthropic.ToolUseBlock)
			if !ok {
				continue
			}
			emit(Event{Type: "tool", Tool: tu.Name, Input: compactInput(tu.Input)})
			text, isErr := a.callTool(ctx, tu.Name, tu.Input)
			results = append(results, anthropic.NewToolResultBlock(tu.ID, text, isErr))
		}
		msgs = append(msgs, anthropic.NewUserMessage(results...))
	}
	return fmt.Errorf("turn stopped after %d tool iterations", maxToolIterations)
}

// callTool dispatches one model-requested tool call to the MCP session and renders the result as text.
func (a *Assistant) callTool(ctx context.Context, name string, input json.RawMessage) (string, bool) {
	res, err := a.mcpSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      name,
		Arguments: input,
	})
	if err != nil {
		return "tool call failed: " + err.Error(), true
	}
	var b strings.Builder
	for _, content := range res.Content {
		if t, ok := content.(*mcp.TextContent); ok {
			b.WriteString(t.Text)
		}
	}
	text := b.String()
	if text == "" && res.StructuredContent != nil {
		if raw, err := json.Marshal(res.StructuredContent); err == nil {
			text = string(raw)
		}
	}
	return truncateToolResult(text), res.IsError
}

func truncateToolResult(text string) string {
	if len(text) <= maxToolResultBytes {
		return text
	}
	head, _ := core.SplitUTF8(text, maxToolResultBytes)
	return head + "\n[result truncated: ask for a narrower slice]"
}

// compactInput renders a tool input for display in the UI's activity line.
func compactInput(raw json.RawMessage) string {
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return ""
	}
	s := buf.String()
	if len(s) > 400 {
		s = s[:400] + "…"
	}
	return s
}

// bridgeTools converts the MCP server's tool list into Anthropic tool definitions.
func bridgeTools(tools []*mcp.Tool) ([]anthropic.ToolUnionParam, error) {
	out := make([]anthropic.ToolUnionParam, 0, len(tools))
	for _, t := range tools {
		raw, err := json.Marshal(t.InputSchema)
		if err != nil {
			return nil, fmt.Errorf("marshal schema for tool %q: %w", t.Name, err)
		}
		var schema struct {
			Properties map[string]any `json:"properties"`
			Required   []string       `json:"required"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			return nil, fmt.Errorf("parse schema for tool %q: %w", t.Name, err)
		}
		out = append(out, anthropic.ToolUnionParam{OfTool: &anthropic.ToolParam{
			Name:        t.Name,
			Description: anthropic.String(t.Description),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: schema.Properties,
				Required:   schema.Required,
			},
		}})
	}
	return out, nil
}
