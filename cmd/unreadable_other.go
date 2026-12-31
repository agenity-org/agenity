//go:build !linux

package cmd

// unreadable is Linux only: macOS lets no process read another one without a right that a person gives.
func unreadable() error { return nil }
