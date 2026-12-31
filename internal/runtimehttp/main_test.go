package runtimehttp

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestMain hides the container programs of the machine. An agent that a test started is stopped in the
// background, also after that test has ended and its own podman is gone from the PATH: then the real one
// ran, with the home of the next test, and wrote into its folder while that was being removed. A test
// that needs a podman puts its own in front.
func TestMain(m *testing.M) {
	reads = 300 * time.Millisecond // here, because whoever rings the phones of one test can still read it in the next one
	bin, err := os.MkdirTemp("", "no-containers-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, name := range []string{"podman", "docker"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\necho 'no containers in these tests' >&2\nexit 125\n"), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	os.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	code := m.Run()
	os.RemoveAll(bin)
	os.Exit(code)
}
