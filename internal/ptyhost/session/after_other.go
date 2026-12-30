//go:build !linux

package session

// after starts it as it is: here only the whole process has a priority.
func after(_ int, start func() error) error { return start() }
