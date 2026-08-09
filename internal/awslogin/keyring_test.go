package awslogin

import (
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestSaveAndLoadKeycloakPassword(t *testing.T) {
	keyring.MockInit()

	if err := SaveKeycloakPassword("alice", "hunter2"); err != nil {
		t.Fatalf("SaveKeycloakPassword: %v", err)
	}
	got, err := SavedKeycloakPassword("alice")
	if err != nil {
		t.Fatalf("SavedKeycloakPassword: %v", err)
	}
	if got != "hunter2" {
		t.Fatalf("SavedKeycloakPassword = %q, want %q", got, "hunter2")
	}
}

func TestSavedKeycloakPasswordNoneSaved(t *testing.T) {
	keyring.MockInit()

	got, err := SavedKeycloakPassword("nobody-saved-this")
	if err != nil {
		t.Fatalf("SavedKeycloakPassword: %v", err)
	}
	if got != "" {
		t.Fatalf("SavedKeycloakPassword = %q, want empty", got)
	}
}

func TestSavedKeycloakPasswordEmptyUsername(t *testing.T) {
	keyring.MockInit()

	got, err := SavedKeycloakPassword("")
	if err != nil {
		t.Fatalf("SavedKeycloakPassword: %v", err)
	}
	if got != "" {
		t.Fatalf("SavedKeycloakPassword = %q, want empty", got)
	}
}

func TestSaveKeycloakPasswordEmptyUsername(t *testing.T) {
	keyring.MockInit()

	if err := SaveKeycloakPassword("", "hunter2"); err == nil {
		t.Fatal("SaveKeycloakPassword: expected an error for an empty username")
	}
}

func TestSaveKeycloakPasswordDoesNotOverwriteOtherUsernames(t *testing.T) {
	keyring.MockInit()

	if err := SaveKeycloakPassword("alice", "alice-pass"); err != nil {
		t.Fatalf("SaveKeycloakPassword(alice): %v", err)
	}
	if err := SaveKeycloakPassword("bob", "bob-pass"); err != nil {
		t.Fatalf("SaveKeycloakPassword(bob): %v", err)
	}
	got, err := SavedKeycloakPassword("alice")
	if err != nil {
		t.Fatalf("SavedKeycloakPassword(alice): %v", err)
	}
	if got != "alice-pass" {
		t.Fatalf("SavedKeycloakPassword(alice) = %q, want %q", got, "alice-pass")
	}
}

func TestSavedKeycloakPasswordUnderlyingKeyringError(t *testing.T) {
	keyring.MockInitWithError(errors.New("no keyring service available"))
	t.Cleanup(keyring.MockInit)

	if _, err := SavedKeycloakPassword("alice"); err == nil {
		t.Fatal("SavedKeycloakPassword: expected an error when the keyring backend fails")
	}
}

func TestKeyringHintOnSecretServicePlatforms(t *testing.T) {
	for _, goos := range []string{"linux", "freebsd", "netbsd", "openbsd", "dragonfly"} {
		got := keyringHintFor(goos, errors.New("couldn't determine address of session bus"))
		if !strings.Contains(got.Error(), "Secret Service daemon") {
			t.Fatalf("keyringHintFor(%q, ...) = %q, want it to mention a Secret Service daemon", goos, got.Error())
		}
		// The original error is still visible (not swallowed), so callers
		// and errors.Is/As on the underlying cause keep working.
		if !strings.Contains(got.Error(), "couldn't determine address of session bus") {
			t.Fatalf("keyringHintFor(%q, ...) = %q, want it to still include the original error", goos, got.Error())
		}
	}
}

func TestKeyringHintOnNonSecretServicePlatforms(t *testing.T) {
	for _, goos := range []string{"darwin", "windows"} {
		original := errors.New("keychain item not found")
		got := keyringHintFor(goos, original)
		if !errors.Is(got, original) {
			t.Fatalf("keyringHintFor(%q, ...) = %q, want the error unchanged on this platform", goos, got.Error())
		}
	}
}

func TestKeyringHintForNilError(t *testing.T) {
	if err := keyringHintFor("linux", nil); err != nil {
		t.Fatalf("keyringHintFor(linux, nil) = %v, want nil", err)
	}
}

func TestSaveKeycloakPasswordIncludesHintOnFailure(t *testing.T) {
	keyring.MockInitWithError(errors.New("boom"))
	t.Cleanup(keyring.MockInit)

	err := SaveKeycloakPassword("alice", "hunter2")
	if err == nil {
		t.Fatal("SaveKeycloakPassword: expected an error when the keyring backend fails")
	}
	if isSecretServicePlatform(runtime.GOOS) && !strings.Contains(err.Error(), "Secret Service daemon") {
		t.Fatalf("SaveKeycloakPassword error = %q, want it to mention a Secret Service daemon on %s", err.Error(), runtime.GOOS)
	}
}

func TestDeleteKeycloakPassword(t *testing.T) {
	keyring.MockInit()

	if err := SaveKeycloakPassword("alice", "hunter2"); err != nil {
		t.Fatalf("SaveKeycloakPassword: %v", err)
	}
	if err := DeleteKeycloakPassword("alice"); err != nil {
		t.Fatalf("DeleteKeycloakPassword: %v", err)
	}
	got, err := SavedKeycloakPassword("alice")
	if err != nil {
		t.Fatalf("SavedKeycloakPassword: %v", err)
	}
	if got != "" {
		t.Fatalf("SavedKeycloakPassword after delete = %q, want empty", got)
	}
}

func TestDeleteKeycloakPasswordNoneSavedIsNotAnError(t *testing.T) {
	keyring.MockInit()

	if err := DeleteKeycloakPassword("nobody-saved-this"); err != nil {
		t.Fatalf("DeleteKeycloakPassword: %v", err)
	}
}

func TestDeleteKeycloakPasswordEmptyUsername(t *testing.T) {
	keyring.MockInit()

	if err := DeleteKeycloakPassword(""); err != nil {
		t.Fatalf("DeleteKeycloakPassword: %v", err)
	}
}

func TestDeleteKeycloakPasswordOnlyDeletesThatUsername(t *testing.T) {
	keyring.MockInit()

	if err := SaveKeycloakPassword("alice", "alice-pass"); err != nil {
		t.Fatalf("SaveKeycloakPassword(alice): %v", err)
	}
	if err := SaveKeycloakPassword("bob", "bob-pass"); err != nil {
		t.Fatalf("SaveKeycloakPassword(bob): %v", err)
	}
	if err := DeleteKeycloakPassword("alice"); err != nil {
		t.Fatalf("DeleteKeycloakPassword(alice): %v", err)
	}
	got, err := SavedKeycloakPassword("bob")
	if err != nil {
		t.Fatalf("SavedKeycloakPassword(bob): %v", err)
	}
	if got != "bob-pass" {
		t.Fatalf("SavedKeycloakPassword(bob) = %q, want %q (unaffected by alice's deletion)", got, "bob-pass")
	}
}
