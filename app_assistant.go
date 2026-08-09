package main

import (
	"context"
	"encoding/json"
	"sync"

	"nereida/internal/assistant"
)

// This file is the Wails glue for the in-app AI assistant (see internal/assistant).
//
// "assistant:out:<id>" -> one JSON-encoded assistant.Event "assistant:end:<id>" -> the turn finished.
//
// The frontend calls AssistantSend.

// assistantState is the App-side holder for the lazily-created assistant.
type assistantState struct {
	mu sync.Mutex
	a  *assistant.Assistant
}

// ensureAssistant creates the assistant on first use, bound to the app lifetime context.
func (a *App) ensureAssistant() (*assistant.Assistant, error) {
	a.assistant.mu.Lock()
	defer a.assistant.mu.Unlock()
	if a.assistant.a == nil {
		inst, err := assistant.New(a.ctx)
		if err != nil {
			return nil, err
		}
		a.assistant.a = inst
	}
	return a.assistant.a, nil
}

// AssistantStatus is the Wails DTO the panel renders its setup state from.
type AssistantStatus struct {
	// Engine is the selected backend: "api", "claude-code", "codex", or "openai".
	Engine string `json:"engine"`
	// APIKeyConfigured reports whether the api engine has a key.
	APIKeyConfigured bool `json:"apiKeyConfigured"`
	// ClaudeCodeAvailable reports whether the claude CLI is on PATH.
	ClaudeCodeAvailable bool `json:"claudeCodeAvailable"`
	// CodexAvailable reports whether the codex CLI is on PATH.
	CodexAvailable bool `json:"codexAvailable"`
	// OpenAIConfigured reports whether the openai engine can run.
	OpenAIConfigured bool `json:"openAIConfigured"`
	// OpenAIBaseURL echoes the engine's base URL ("" = api.openai.com).
	OpenAIBaseURL string `json:"openAIBaseURL"`
	// OpenAIModel echoes the effective model name (default applied).
	OpenAIModel string `json:"openAIModel"`
}

// GetAssistantStatus reports the selected engine and what each engine has available.
func (a *App) GetAssistantStatus() (AssistantStatus, error) {
	inst, err := a.ensureAssistant()
	if err != nil {
		return AssistantStatus{}, err
	}
	baseURL, model, openAIConfigured := inst.OpenAIConfig()
	return AssistantStatus{
		Engine:              inst.Engine(),
		APIKeyConfigured:    inst.Configured(),
		ClaudeCodeAvailable: assistant.ClaudeCodeAvailable(),
		CodexAvailable:      assistant.CodexAvailable(),
		OpenAIConfigured:    openAIConfigured,
		OpenAIBaseURL:       baseURL,
		OpenAIModel:         model,
	}, nil
}

func (a *App) SetAssistantEngine(engine string) error {
	inst, err := a.ensureAssistant()
	if err != nil {
		return err
	}
	return inst.SetEngine(engine)
}

// SetAssistantOpenAIConfig stores the OpenAI-compatible engine's settings in memory.
func (a *App) SetAssistantOpenAIConfig(baseURL, model, key string) error {
	inst, err := a.ensureAssistant()
	if err != nil {
		return err
	}
	inst.SetOpenAIConfig(baseURL, model, key)
	return nil
}

// SetAssistantAPIKey stores an API key in memory for this app run.
func (a *App) SetAssistantAPIKey(key string) error {
	inst, err := a.ensureAssistant()
	if err != nil {
		return err
	}
	inst.SetAPIKey(key)
	return nil
}

func (a *App) AssistantReset() error {
	inst, err := a.ensureAssistant()
	if err != nil {
		return err
	}
	inst.Reset()
	return nil
}

// AssistantShutdown turns the assistant off: it closes the MCP session and
// drops every engine's conversation. The next assistant call starts fresh.
func (a *App) AssistantShutdown() {
	a.assistant.mu.Lock()
	inst := a.assistant.a
	a.assistant.a = nil
	a.assistant.mu.Unlock()
	if inst != nil {
		inst.Close()
	}
}

func (a *App) AssistantSend(prompt string) (string, error) {
	inst, err := a.ensureAssistant()
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithCancel(a.ctx)
	sess := &session{cancel: cancel, kind: "assistant"}
	id := a.addSession(sess)
	event := "assistant:out:" + id

	emit := func(e assistant.Event) {
		data, err := json.Marshal(e)
		if err != nil {
			return
		}
		a.emit(sess, event, string(data))
	}

	go func() {
		defer a.endSession(id, "assistant")
		if err := inst.Send(ctx, prompt, emit); err != nil && ctx.Err() == nil && a.ctx.Err() == nil {
			emit(assistant.Event{Type: "error", Text: err.Error()})
		}
	}()
	return id, nil
}
