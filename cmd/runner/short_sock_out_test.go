// cmd/runner/short_sock_out_test.go: a place for a socket whose path is short.
package main_test

import (
	"os"
	"path/filepath"
	"testing"
)

// shortSock is the path of a socket for this test. A socket's path may have
// about a hundred letters, and t.TempDir has the name of the test in it: on a
// machine whose folder for temporary files is long already, no runner started.
func shortSock(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "mcp.sock")
}
