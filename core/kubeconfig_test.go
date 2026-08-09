package core

import (
	"os"
	"path/filepath"
	"testing"
)

func writeKubeconfig(t *testing.T, path, currentContext string) {
	t.Helper()
	cfg := `apiVersion: v1
kind: Config
current-context: ` + currentContext + `
contexts:
- name: ` + currentContext + `
  context:
    cluster: c1
    user: u1
clusters:
- name: c1
  cluster:
    server: https://example.invalid
users:
- name: u1
  user: {}
`
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}
}

// The kubeconfig cache must detect file changes immediately.
func TestLoadKubeconfigCachedReloadsOnChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	t.Setenv("KUBECONFIG", path)
	writeKubeconfig(t, path, "first")

	cfg1, err := loadKubeconfigCached()
	if err != nil {
		t.Fatalf("initial load: %v", err)
	}
	if cfg1.CurrentContext != "first" {
		t.Fatalf("CurrentContext = %q, want first", cfg1.CurrentContext)
	}

	cfg2, err := loadKubeconfigCached()
	if err != nil {
		t.Fatalf("cached load: %v", err)
	}
	if cfg2 != cfg1 {
		t.Fatal("an unchanged kubeconfig must be served from cache (same pointer)")
	}

	// "second" has a different length than "first".
	writeKubeconfig(t, path, "second-context")
	cfg3, err := loadKubeconfigCached()
	if err != nil {
		t.Fatalf("post-edit load: %v", err)
	}
	if cfg3.CurrentContext != "second-context" {
		t.Fatalf("CurrentContext after edit = %q, want second-context (stale cache?)", cfg3.CurrentContext)
	}
}
