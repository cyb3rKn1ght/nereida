package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"nereida/internal/userenv"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	openai "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

// The OpenAI-compatible engine runs the same agent loop as the Claude API engine.
//
// The tool surface is identical to the other engines.

// defaultOpenAIModel is used when the panel leaves the model blank.
const defaultOpenAIModel = "gpt-5"

// SetOpenAIConfig stores the OpenAI-compatible engine's settings for this app run.
func (a *Assistant) SetOpenAIConfig(baseURL, model, key string) {
	a.mu.Lock()
	a.openaiBaseURL = strings.TrimSpace(baseURL)
	a.openaiModel = strings.TrimSpace(model)
	if k := strings.TrimSpace(key); k != "" {
		a.openaiKey = k
	}
	a.mu.Unlock()
}

// OpenAIConfig reports the engine's effective settings for the panel.
func (a *Assistant) OpenAIConfig() (baseURL, model string, configured bool) {
	a.mu.Lock()
	baseURL, model = a.openaiBaseURL, a.openaiModel
	a.mu.Unlock()
	if model == "" {
		model = defaultOpenAIModel
	}
	return baseURL, model, a.resolveOpenAIKey() != "" || baseURL != ""
}

// resolveOpenAIKey mirrors resolveAPIKey for the OpenAI engine.
func (a *Assistant) resolveOpenAIKey() string {
	a.mu.Lock()
	key := a.openaiKey
	a.mu.Unlock()
	if key == "" {
		key = os.Getenv("OPENAI_API_KEY")
	}
	if key == "" {
		key = userenv.ShellVar("OPENAI_API_KEY")
	}
	return key
}

// sendOpenAI runs one conversation turn against the configured chat-completions endpoint.
func (a *Assistant) sendOpenAI(ctx context.Context, prompt string, emit func(Event)) error {
	a.mu.Lock()
	baseURL := a.openaiBaseURL
	model := a.openaiModel
	a.mu.Unlock()
	key := a.resolveOpenAIKey()
	if key == "" && baseURL == "" {
		return errors.New("no OpenAI API key configured: set one in the assistant panel or export OPENAI_API_KEY (a custom base URL, e.g. a local server, needs no key)")
	}
	if model == "" {
		model = defaultOpenAIModel
	}

	tools, err := bridgeOpenAITools(a.mcpTools)
	if err != nil {
		return err
	}

	opts := []option.RequestOption{option.WithAPIKey(key)}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	client := openai.NewClient(opts...)

	a.mu.Lock()
	msgs := append(append([]openai.ChatCompletionMessageParamUnion(nil), a.openaiMessages...),
		openai.UserMessage(prompt))
	a.mu.Unlock()

	for range maxToolIterations {
		stream := client.Chat.Completions.NewStreaming(ctx, openai.ChatCompletionNewParams{
			Model: model,
			// The system prompt is prepended per request rather than stored in history.
			Messages: append([]openai.ChatCompletionMessageParamUnion{openai.SystemMessage(systemPrompt)}, msgs...),
			Tools:    tools,
		})

		var acc openai.ChatCompletionAccumulator
		for stream.Next() {
			chunk := stream.Current()
			acc.AddChunk(chunk)
			if len(chunk.Choices) > 0 {
				if text := chunk.Choices[0].Delta.Content; text != "" {
					emit(Event{Type: "text", Text: text})
				}
			}
		}
		if err := stream.Err(); err != nil {
			return err
		}
		if len(acc.Choices) == 0 {
			return errors.New("openai: response contained no choices")
		}
		msg := acc.Choices[0].Message
		msgs = append(msgs, msg.ToParam())

		if len(msg.ToolCalls) == 0 {
			a.mu.Lock()
			a.openaiMessages = msgs
			a.mu.Unlock()
			return nil
		}

		for _, tc := range msg.ToolCalls {
			// We register only function tools, so any other call type is unknown by construction.
			if tc.Type != "" && tc.Type != "function" {
				msgs = append(msgs, openai.ToolMessage("ERROR: unsupported tool call type "+tc.Type, tc.ID))
				continue
			}
			args := tc.Function.Arguments
			if strings.TrimSpace(args) == "" {
				args = "{}"
			}
			emit(Event{Type: "tool", Tool: tc.Function.Name, Input: compactInput(json.RawMessage(args))})
			text, isErr := a.callTool(ctx, tc.Function.Name, json.RawMessage(args))
			if isErr {
				// Chat completions has no error flag on tool results, so mark failures in-band.
				text = "ERROR: " + text
			}
			msgs = append(msgs, openai.ToolMessage(text, tc.ID))
		}
	}
	return fmt.Errorf("turn stopped after %d tool iterations", maxToolIterations)
}

// bridgeOpenAITools converts the MCP server's tool list into chat-completions function tools.
func bridgeOpenAITools(tools []*mcp.Tool) ([]openai.ChatCompletionToolUnionParam, error) {
	out := make([]openai.ChatCompletionToolUnionParam, 0, len(tools))
	for _, t := range tools {
		raw, err := json.Marshal(t.InputSchema)
		if err != nil {
			return nil, fmt.Errorf("marshal schema for tool %q: %w", t.Name, err)
		}
		var params map[string]any
		if err := json.Unmarshal(raw, &params); err != nil {
			return nil, fmt.Errorf("parse schema for tool %q: %w", t.Name, err)
		}
		out = append(out, openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
			Name:        t.Name,
			Description: openai.String(t.Description),
			Parameters:  shared.FunctionParameters(params),
		}))
	}
	return out, nil
}
