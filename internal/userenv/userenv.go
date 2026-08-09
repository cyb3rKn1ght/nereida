//go:build darwin || linux

// Package userenv imports login-shell settings needed by Kubernetes clients.
package userenv

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Ensure imports missing PATH and authentication settings from the login shell.
//
// Existing process values are preserved, and API keys remain capture-only.
func Ensure() {
	applyShellEnv(loginShellEnv())
}

func applyShellEnv(shellEnv map[string]string) {
	mergePath(shellEnv["PATH"])

	// Import auth-relevant vars the login shell exported.
	for key, val := range shellEnv {
		if key == "PATH" || val == "" || !wantImport(key) {
			continue
		}
		if _, ok := os.LookupEnv(key); ok {
			continue
		}
		_ = os.Setenv(key, val)
	}

	// Remember the capture-only vars without touching the process environment.
	captured.mu.Lock()
	for _, key := range captureOnly {
		if val := shellEnv[key]; val != "" {
			captured.vals[key] = val
		}
	}
	captured.mu.Unlock()
}

var importPrefixes = []string{
	"AWS_", "AZURE_", "GOOGLE_", "GCP_", "CLOUDSDK_",
	"KUBECONFIG", "KUBE_",
	"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY",
	"http_proxy", "https_proxy", "no_proxy",
	"SSL_CERT_FILE", "SSL_CERT_DIR", "REQUESTS_CA_BUNDLE",
}

var captureOnly = []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY"}

var captured = struct {
	mu   sync.Mutex
	vals map[string]string
}{vals: map[string]string{}}

func ShellVar(key string) string {
	captured.mu.Lock()
	defer captured.mu.Unlock()
	return captured.vals[key]
}

func wantImport(key string) bool {
	for _, p := range importPrefixes {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

func mergePath(shellPath string) {
	var parts []string
	seen := map[string]bool{}
	add := func(dir string) {
		if dir == "" || seen[dir] {
			return
		}
		seen[dir] = true
		parts = append(parts, dir)
	}

	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		add(d)
	}
	for _, d := range filepath.SplitList(shellPath) {
		add(d)
	}
	home, _ := os.UserHomeDir()
	for _, d := range []string{
		"/opt/homebrew/bin", "/opt/homebrew/sbin",
		"/usr/local/bin", "/usr/local/sbin",
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, "bin"),
	} {
		if fi, err := os.Stat(d); err == nil && fi.IsDir() {
			add(d)
		}
	}

	_ = os.Setenv("PATH", strings.Join(parts, string(os.PathListSeparator)))
}

// loginShellEnv asks the user's login shell for its full environment.
//
// Entries are requested NUL-separated (env -0).
func loginShellEnv() map[string]string {
	if env := loginShellEnvSeparated("env -0", "\x00"); len(env) > 0 {
		return env
	}
	return loginShellEnvSeparated("env", "\n")
}

// loginShellEnvSeparated parses marked shell output.
func loginShellEnvSeparated(envCmd, sep string) map[string]string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		return nil
	}
	const marker = "_nereida_ENV_8f3a_"

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// -ilc: an interactive login shell running a command, so it sources the user's profile/rc.
	//nolint:gosec // shell is the user's own login shell; reading their env is the purpose here
	cmd := exec.CommandContext(ctx, shell, "-ilc",
		"printf %s "+marker+"; "+envCmd+"; printf %s "+marker)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}

	s := string(out)
	start := strings.Index(s, marker)
	end := strings.LastIndex(s, marker)
	if start < 0 || end <= start {
		return nil
	}

	env := make(map[string]string)
	for entry := range strings.SplitSeq(s[start+len(marker):end], sep) {
		if eq := strings.IndexByte(entry, '='); eq > 0 {
			env[entry[:eq]] = entry[eq+1:]
		}
	}
	return env
}
