// Package userenv imports user settings needed by Kubernetes clients.
package userenv

// Ensure is a no-op on Windows: GUI apps there inherit the user environment.
func Ensure() {}

// ShellVar always returns "" on Windows.
func ShellVar(string) string { return "" }
