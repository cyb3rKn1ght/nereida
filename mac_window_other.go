//go:build !darwin

package main

// useWindowedZoom is a no-op off macOS.
func useWindowedZoom() {}
