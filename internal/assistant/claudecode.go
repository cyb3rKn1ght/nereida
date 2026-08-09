package assistant

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// The Claude Code engine runs `claude -p`.

const (
	claudeBinary = "claude"
	// mcpServerName is the server key in the generated MCP config.
	mcpServerName = "nereida"
	// disallowedBuiltinTools turns off Claude Code's own tools.
	disallowedBuiltinTools = "Bash,Edit,Write,Read,Glob,Grep,NotebookEdit,WebFetch,WebSearch,Task,TodoWrite"
	// maxStreamLineBytes bounds one stream-json line.
	maxStreamLineBytes = 32 * 1024 * 1024
)

func ClaudeCodeAvailable() bool {
	_, err := exec.LookPath(claudeBinary)
	return err == nil
}

// sendClaudeCode runs one conversation turn through `claude -p`.
func (a *Assistant) sendClaudeCode(ctx context.Context, prompt string, emit func(Event)) error {
	if !ClaudeCodeAvailable() {
		return errors.New("claude CLI not found on PATH: install Claude Code and sign in, or switch to the API key engine")
	}
	cfgPath, err := a.ensureMCPConfig()
	if err != nil {
		return err
	}
	a.mu.Lock()
	resume := a.ccSessionID
	a.mu.Unlock()

	args := []string{
		"-p",
		"--output-format", "stream-json",
		"--verbose",
		// Only our MCP server, all of its tools pre-allowed, and the CLI's built-in tools disabled.
		"--mcp-config", cfgPath,
		"--strict-mcp-config",
		"--allowedTools", "mcp__" + mcpServerName,
		"--disallowedTools", disallowedBuiltinTools,
		"--append-system-prompt", systemPrompt,
	}
	if resume != "" {
		args = append(args, "--resume", resume)
	}

	//nolint:gosec // claudeBinary is a resolved CLI path; launching it is the purpose of this integration
	cmd := exec.CommandContext(ctx, claudeBinary, args...)
	cmd.Stdin = strings.NewReader(prompt)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start claude: %w", err)
	}

	sessionID, resultErr, scanErr := consumeClaudeStream(stdout, emit)
	waitErr := cmd.Wait()

	if ctx.Err() != nil {
		return ctx.Err()
	}
	if resultErr != "" {
		return errors.New(resultErr)
	}
	if waitErr != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("claude: %w: %s", waitErr, msg)
		}
		return fmt.Errorf("claude: %w", waitErr)
	}
	if scanErr != nil {
		return scanErr
	}
	if sessionID != "" {
		a.mu.Lock()
		a.ccSessionID = sessionID
		a.mu.Unlock()
	}
	return nil
}

// ccStreamEvent is the subset of Claude Code's stream-json line format the panel needs.
type ccStreamEvent struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	SessionID string `json:"session_id"`
	IsError   bool   `json:"is_error"`
	Result    string `json:"result"`
	Message   struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	} `json:"message"`
}

func consumeClaudeStream(r io.Reader, emit func(Event)) (sessionID, resultErr string, err error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxStreamLineBytes)
	for scanner.Scan() {
		var ev ccStreamEvent
		if json.Unmarshal(scanner.Bytes(), &ev) != nil {
			continue
		}
		if ev.SessionID != "" {
			sessionID = ev.SessionID
		}
		switch ev.Type {
		case "assistant":
			for _, block := range ev.Message.Content {
				switch block.Type {
				case "text":
					if block.Text != "" {
						emit(Event{Type: "text", Text: block.Text})
					}
				case "tool_use":
					emit(Event{
						Type:  "tool",
						Tool:  strings.TrimPrefix(block.Name, "mcp__"+mcpServerName+"__"),
						Input: compactInput(block.Input),
					})
				}
			}
		case "result":
			if ev.IsError {
				resultErr = ev.Result
				if resultErr == "" {
					resultErr = "claude failed: " + ev.Subtype
				}
			}
		}
	}
	return sessionID, resultErr, scanner.Err()
}

// ensureMCPConfig writes (once) the MCP config file handed to the claude CLI.
func (a *Assistant) ensureMCPConfig() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.mcpConfigPath != "" {
		return a.mcpConfigPath, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable for mcp config: %w", err)
	}
	cfg := map[string]any{
		"mcpServers": map[string]any{
			mcpServerName: map[string]any{
				"command": exe,
				"args":    []string{"--mcp-serve"},
			},
		},
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp("", "nereida-mcp-*.json")
	if err != nil {
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	a.mcpConfigPath = f.Name()
	return a.mcpConfigPath, nil
}
