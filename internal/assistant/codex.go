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
	"sort"
	"strconv"
	"strings"
)

const codexBinary = "codex"

const codexInstructions = systemPrompt + `

For this nereida integration, use only the tools from the nereida MCP server. Do not use shell commands, file reads, file writes, web search, subagents, or other MCP servers. The working directory is intentionally empty.`

func CodexAvailable() bool {
	_, err := exec.LookPath(codexBinary)
	return err == nil
}

// sendCodex runs one conversation turn through `codex exec --json`.
func (a *Assistant) sendCodex(ctx context.Context, prompt string, emit func(Event)) error {
	if !CodexAvailable() {
		return errors.New("codex CLI not found on PATH: install Codex and sign in, or switch to an API key engine")
	}
	workDir, err := a.ensureCodexWorkDir()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable for Codex MCP config: %w", err)
	}

	a.mu.Lock()
	resume := a.codexThreadID
	a.mu.Unlock()

	args := a.codexArgs(workDir, exe, resume)
	//nolint:gosec // codexBinary is a resolved CLI path; launching it is the purpose of this integration
	cmd := exec.CommandContext(ctx, codexBinary, args...)
	cmd.Stdin = strings.NewReader(prompt)
	cmd.Env = removeEnv(os.Environ(), "CODEX_API_KEY")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start Codex: %w", err)
	}

	threadID, resultErr, scanErr := consumeCodexStream(stdout, emit)
	waitErr := cmd.Wait()

	if ctx.Err() != nil {
		return ctx.Err()
	}
	if resultErr != "" {
		return errors.New(resultErr)
	}
	if waitErr != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("codex: %w: %s", waitErr, msg)
		}
		return fmt.Errorf("codex: %w", waitErr)
	}
	if scanErr != nil {
		return scanErr
	}
	if threadID != "" {
		a.mu.Lock()
		a.codexThreadID = threadID
		a.mu.Unlock()
	}
	return nil
}

func (a *Assistant) codexArgs(workDir, executable, resume string) []string {
	toolNames := make([]string, 0, len(a.mcpTools))
	for _, tool := range a.mcpTools {
		toolNames = append(toolNames, tool.Name)
	}
	sort.Strings(toolNames)

	args := []string{
		"--ask-for-approval", "never",
		"--sandbox", "read-only",
		"--cd", workDir,
		"exec",
		"--json",
		"--skip-git-repo-check",
		"--ignore-user-config",
		"--ignore-rules",
		"-c", "developer_instructions=" + strconv.Quote(codexInstructions),
		"-c", "mcp_servers." + mcpServerName + ".command=" + strconv.Quote(executable),
		"-c", "mcp_servers." + mcpServerName + `.args=["--mcp-serve"]`,
		"-c", "mcp_servers." + mcpServerName + ".enabled_tools=" + tomlStringArray(toolNames),
		"-c", "mcp_servers." + mcpServerName + ".required=true",
		"-c", "mcp_servers." + mcpServerName + `.default_tools_approval_mode="approve"`,
	}
	if resume != "" {
		args = append(args, "resume", resume, "-")
	} else {
		args = append(args, "-")
	}
	return args
}

func (a *Assistant) ensureCodexWorkDir() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.codexWorkDir != "" {
		return a.codexWorkDir, nil
	}
	dir, err := os.MkdirTemp("", "nereida-codex-*")
	if err != nil {
		return "", fmt.Errorf("create Codex working directory: %w", err)
	}
	a.codexWorkDir = dir
	return dir, nil
}

func tomlStringArray(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = strconv.Quote(value)
	}
	return "[" + strings.Join(quoted, ",") + "]"
}

func removeEnv(env []string, key string) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, key) {
			continue
		}
		out = append(out, entry)
	}
	return out
}

type codexStreamEvent struct {
	Type     string          `json:"type"`
	ThreadID string          `json:"thread_id"`
	Message  string          `json:"message"`
	Error    json.RawMessage `json:"error"`
	Item     struct {
		ID        string          `json:"id"`
		Type      string          `json:"type"`
		Text      string          `json:"text"`
		Server    string          `json:"server"`
		Tool      string          `json:"tool"`
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
		Input     json.RawMessage `json:"input"`
	} `json:"item"`
}

// consumeCodexStream converts Codex JSONL events to the panel's engine-neutral events.
func consumeCodexStream(r io.Reader, emit func(Event)) (threadID, resultErr string, err error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxStreamLineBytes)
	seenTools := make(map[string]bool)
	for scanner.Scan() {
		var ev codexStreamEvent
		if json.Unmarshal(scanner.Bytes(), &ev) != nil {
			continue
		}
		if ev.ThreadID != "" {
			threadID = ev.ThreadID
		}
		switch ev.Type {
		case "item.started", "item.completed":
			switch ev.Item.Type {
			case "agent_message":
				if ev.Type == "item.completed" && ev.Item.Text != "" {
					emit(Event{Type: "text", Text: ev.Item.Text})
				}
			case "mcp_tool_call":
				key := ev.Item.ID
				if key == "" {
					key = ev.Item.Server + "\x00" + ev.Item.Tool + "\x00" + string(ev.Item.Arguments)
				}
				if seenTools[key] {
					continue
				}
				seenTools[key] = true
				name := ev.Item.Tool
				if name == "" {
					name = ev.Item.Name
				}
				name = trimCodexToolName(name)
				input := ev.Item.Arguments
				if len(input) == 0 {
					input = ev.Item.Input
				}
				emit(Event{Type: "tool", Tool: name, Input: compactInput(input)})
			}
		case "turn.failed", "error":
			if msg := codexErrorMessage(ev); msg != "" {
				resultErr = msg
			}
		}
	}
	return threadID, resultErr, scanner.Err()
}

func trimCodexToolName(name string) string {
	for _, prefix := range []string{
		"mcp__" + mcpServerName + "__",
		mcpServerName + "/",
		mcpServerName + ".",
	} {
		name = strings.TrimPrefix(name, prefix)
	}
	return name
}

func codexErrorMessage(ev codexStreamEvent) string {
	if ev.Message != "" {
		return ev.Message
	}
	if len(ev.Error) == 0 || string(ev.Error) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(ev.Error, &text) == nil {
		return text
	}
	var detail struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(ev.Error, &detail) == nil {
		return detail.Message
	}
	return ""
}
