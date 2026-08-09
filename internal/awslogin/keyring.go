package awslogin

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/zalando/go-keyring"
)

// keyringService namespaces this app's entries in the OS credential store
// (macOS Keychain, Windows Credential Manager, Linux Secret Service) from
// every other app's, and from the username used as the per-entry account.
const keyringService = "nereida-keycloak"

// SaveKeycloakPassword stores password in the OS's native credential store
// under username, so a later sign-in with the same username can prefill it
// — set only when the user opts in via "Remember password", never
// automatically, and never written to a plaintext file.
func SaveKeycloakPassword(username, password string) error {
	if username == "" {
		return errors.New("username is required")
	}
	if err := keyring.Set(keyringService, username, password); err != nil {
		return fmt.Errorf("save password to OS keyring: %w", keyringHint(err))
	}
	// On macOS, go-keyring's Set pipes the write through `security -i`
	// (interactive mode) and only checks whether that session exited
	// cleanly — not whether the add-generic-password command it fed in
	// actually succeeded. A keychain that silently rejects the write (e.g.
	// a pending access-approval prompt this headless call can't answer)
	// still gets a nil error back. Read the value straight back to confirm
	// it's really there before reporting success.
	saved, err := keyring.Get(keyringService, username)
	if err != nil {
		return fmt.Errorf("save password to OS keyring: saved but could not verify: %w", keyringHint(err))
	}
	if saved != password {
		return errors.New("save password to OS keyring: the OS keychain reported success but the password wasn't actually saved (check for a pending Keychain/credential-manager access prompt)")
	}
	return nil
}

// SavedKeycloakPassword returns the password previously saved for username,
// or "" if none was saved (including when username is empty). Only
// unexpected keyring failures — e.g. no Secret Service daemon running on
// Linux — are returned as an error; "nothing saved for this user" is not.
func SavedKeycloakPassword(username string) (string, error) {
	if username == "" {
		return "", nil
	}
	password, err := keyring.Get(keyringService, username)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read password from OS keyring: %w", keyringHint(err))
	}
	return password, nil
}

// DeleteKeycloakPassword removes username's saved password from the OS
// credential store, so a future sign-in stops prefilling it. Idempotent:
// deleting a username with nothing saved is not an error.
func DeleteKeycloakPassword(username string) error {
	if username == "" {
		return nil
	}
	if err := keyring.Delete(keyringService, username); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("delete password from OS keyring: %w", keyringHint(err))
	}
	return nil
}

// keyringHint appends a plain-language explanation to keyring errors on
// Secret-Service-backed platforms (Linux and the BSDs go-keyring supports
// via cgo): there, a failure here — a raw D-Bus error like "couldn't
// determine address of session bus" or "object doesn't exist" — almost
// always means no keyring daemon (gnome-keyring, kwallet, ...) is
// installed, running, or reachable, not an app bug or a corrupted
// credential. macOS Keychain and Windows Credential Manager don't share
// that failure mode, so their errors are left as go-keyring reports them.
func keyringHint(err error) error {
	return keyringHintFor(runtime.GOOS, err)
}

func keyringHintFor(goos string, err error) error {
	if err == nil || !isSecretServicePlatform(goos) {
		return err
	}
	return fmt.Errorf("%w (no keyring/Secret Service daemon running or reachable — install and start one, e.g. gnome-keyring or kwallet, or set DBUS_SESSION_BUS_ADDRESS if running headless)", err)
}

func isSecretServicePlatform(goos string) bool {
	switch goos {
	case "linux", "freebsd", "netbsd", "openbsd", "dragonfly":
		return true
	default:
		return false
	}
}
