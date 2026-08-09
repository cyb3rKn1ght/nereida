//go:build darwin || linux

package userenv

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestWantImport(t *testing.T) {
	for _, k := range []string{"AWS_PROFILE", "AWS_REGION", "KUBECONFIG", "HTTPS_PROXY", "CLOUDSDK_CORE_PROJECT"} {
		if !wantImport(k) {
			t.Errorf("wantImport(%q) = false, want true", k)
		}
	}
	// ANTHROPIC_API_KEY is capture-only: it must never be imported into the process environment.
	for _, k := range []string{"HOME", "SHELL", "RANDOM_VAR", "TERM", "ANTHROPIC_API_KEY"} {
		if wantImport(k) {
			t.Errorf("wantImport(%q) = true, want false", k)
		}
	}
}

func TestApplyShellEnvCapturesWithoutInjecting(t *testing.T) {
	// t.Setenv registers restoration of the original values.
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("ANTHROPIC_API_KEY", "")
	_ = os.Unsetenv("ANTHROPIC_API_KEY")
	t.Setenv("OPENAI_API_KEY", "")
	_ = os.Unsetenv("OPENAI_API_KEY")
	t.Setenv("AWS_PROFILE", "")
	_ = os.Unsetenv("AWS_PROFILE")

	applyShellEnv(map[string]string{
		"ANTHROPIC_API_KEY": "sk-from-shell",
		"OPENAI_API_KEY":    "sk-oai-from-shell",
		"AWS_PROFILE":       "dev",
	})

	// Capture-only: remembered, but never injected into the process env.
	for key, want := range map[string]string{
		"ANTHROPIC_API_KEY": "sk-from-shell",
		"OPENAI_API_KEY":    "sk-oai-from-shell",
	} {
		if v, ok := os.LookupEnv(key); ok {
			t.Fatalf("%s = %q in process env, want it kept out", key, v)
		}
		if got := ShellVar(key); got != want {
			t.Fatalf("ShellVar(%s) = %q, want %q", key, got, want)
		}
	}
	// Allowlisted vars are still imported: exec credential plugins read them from inherited env.
	if got := os.Getenv("AWS_PROFILE"); got != "dev" {
		t.Fatalf("AWS_PROFILE = %q, want dev (imported)", got)
	}
	// ShellVar only serves capture-only names, even if the var was in shellEnv.
	if got := ShellVar("AWS_PROFILE"); got != "" {
		t.Fatalf("ShellVar(AWS_PROFILE) = %q, want empty (not capture-only)", got)
	}
}

func TestMergePathDedupesAndKeepsExistingFirst(t *testing.T) {
	t.Setenv("PATH", "/usr/bin:/bin")

	mergePath("/opt/homebrew/bin:/usr/bin") // /usr/bin overlaps; /bin already present

	got := strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))

	// Existing entries come first and in order.
	if got[0] != "/usr/bin" || got[1] != "/bin" {
		t.Fatalf("PATH = %v, want existing entries first", got)
	}
	// Shell-only dir is appended.
	if !slices.Contains(got, "/opt/homebrew/bin") {
		t.Fatalf("PATH = %v, want /opt/homebrew/bin appended", got)
	}
	// No duplicates.
	seen := map[string]int{}
	for _, p := range got {
		seen[p]++
		if seen[p] > 1 {
			t.Fatalf("PATH has duplicate %q: %v", p, got)
		}
	}
}
