package main

import (
	"testing"

	"nereida/internal/assistant"
)

// withAPIKey pins ANTHROPIC_API_KEY so engine selection is deterministic: with a
// key present New() always defaults to the "api" engine regardless of which CLIs
// happen to be installed on the machine running the test.
func withAPIKey(t *testing.T) {
	t.Helper()
	t.Setenv("ANTHROPIC_API_KEY", "sk-test")
}

func TestEnsureAssistantIsLazyAndIdempotent(t *testing.T) {
	withAPIKey(t)
	a, _ := newTestApp()
	defer a.AssistantShutdown()

	if a.assistant.a != nil {
		t.Fatal("assistant must not be created before first use")
	}

	first, err := a.ensureAssistant()
	if err != nil {
		t.Fatalf("ensureAssistant: %v", err)
	}
	if first == nil {
		t.Fatal("ensureAssistant returned a nil assistant")
	}

	second, err := a.ensureAssistant()
	if err != nil {
		t.Fatalf("ensureAssistant (second call): %v", err)
	}
	if second != first {
		t.Fatal("ensureAssistant must reuse the lazily-created assistant")
	}
}

func TestGetAssistantStatusReportsConfiguredAPIEngine(t *testing.T) {
	withAPIKey(t)
	a, _ := newTestApp()
	defer a.AssistantShutdown()

	status, err := a.GetAssistantStatus()
	if err != nil {
		t.Fatalf("GetAssistantStatus: %v", err)
	}
	if status.Engine != assistant.EngineAPI {
		t.Errorf("Engine = %q, want %q with an API key set", status.Engine, assistant.EngineAPI)
	}
	if !status.APIKeyConfigured {
		t.Error("APIKeyConfigured = false, want true with ANTHROPIC_API_KEY set")
	}
	// The default OpenAI model is reported even before the engine is configured.
	if status.OpenAIModel == "" {
		t.Error("OpenAIModel should echo the default model name")
	}
}

func TestSetAssistantEngineValidatesAndPersists(t *testing.T) {
	withAPIKey(t)
	a, _ := newTestApp()
	defer a.AssistantShutdown()

	if err := a.SetAssistantEngine(assistant.EngineOpenAI); err != nil {
		t.Fatalf("SetAssistantEngine(openai): %v", err)
	}
	status, err := a.GetAssistantStatus()
	if err != nil {
		t.Fatalf("GetAssistantStatus: %v", err)
	}
	if status.Engine != assistant.EngineOpenAI {
		t.Errorf("Engine = %q, want the engine we just selected", status.Engine)
	}

	if err := a.SetAssistantEngine("bogus-engine"); err == nil {
		t.Error("SetAssistantEngine must reject an unknown engine")
	}
}

func TestSetAssistantConfigReflectedInStatus(t *testing.T) {
	withAPIKey(t)
	a, _ := newTestApp()
	defer a.AssistantShutdown()

	if err := a.SetAssistantOpenAIConfig("https://llm.invalid/v1", "my-model", "key"); err != nil {
		t.Fatalf("SetAssistantOpenAIConfig: %v", err)
	}
	if err := a.SetAssistantAPIKey("sk-override"); err != nil {
		t.Fatalf("SetAssistantAPIKey: %v", err)
	}

	status, err := a.GetAssistantStatus()
	if err != nil {
		t.Fatalf("GetAssistantStatus: %v", err)
	}
	if status.OpenAIBaseURL != "https://llm.invalid/v1" {
		t.Errorf("OpenAIBaseURL = %q, want the configured base URL", status.OpenAIBaseURL)
	}
	if status.OpenAIModel != "my-model" {
		t.Errorf("OpenAIModel = %q, want the configured model", status.OpenAIModel)
	}
	if !status.OpenAIConfigured {
		t.Error("OpenAIConfigured = false, want true once a base URL/key is set")
	}
}

func TestAssistantResetSucceeds(t *testing.T) {
	withAPIKey(t)
	a, _ := newTestApp()
	defer a.AssistantShutdown()

	if err := a.AssistantReset(); err != nil {
		t.Fatalf("AssistantReset: %v", err)
	}
}

func TestAssistantShutdownClearsAndAllowsRecreate(t *testing.T) {
	withAPIKey(t)
	a, _ := newTestApp()
	defer a.AssistantShutdown()

	first, err := a.ensureAssistant()
	if err != nil {
		t.Fatalf("ensureAssistant: %v", err)
	}

	a.AssistantShutdown()
	if a.assistant.a != nil {
		t.Fatal("AssistantShutdown must drop the assistant")
	}
	a.AssistantShutdown() // already nil: must be a safe no-op

	recreated, err := a.ensureAssistant()
	if err != nil {
		t.Fatalf("ensureAssistant after shutdown: %v", err)
	}
	if recreated == first {
		t.Fatal("a post-shutdown assistant must be a fresh instance")
	}
}
