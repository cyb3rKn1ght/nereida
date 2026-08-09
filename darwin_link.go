//go:build darwin

package main

// Link UniformTypeIdentifiers explicitly.
//
// Undefined symbols for architecture arm64: "_OBJC_CLASS_$_UTType"
//
// because the framework is referenced but not pulled in by default.

// #cgo LDFLAGS: -framework UniformTypeIdentifiers
import "C"
