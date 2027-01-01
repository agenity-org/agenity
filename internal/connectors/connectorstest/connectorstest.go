// Package connectorstest lets an installation bring made-up connectors, for tests. No test needs one that exists.
package connectorstest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
)

// Brings lets the installation bring these connectors, each by the text of its file, until the test is over. Without one it
// brings none. Nothing that a person has added is there.
func Brings(t *testing.T, files ...string) {
	t.Helper()
	dir, kept, after := t.TempDir(), t.TempDir(), t.TempDir()
	for i, text := range files {
		folder := filepath.Join(dir, fmt.Sprint("connector-", i))
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, connectors.FileName), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CHEPHERD_CONNECTORS_DIR", dir)
	again := func(dir string) {
		if err := connectors.Here.Open(dir); err != nil {
			t.Error(err)
		}
	}
	again(kept)
	t.Cleanup(func() { again(after) })
	if wrong := connectors.Here.Problems(); len(files) > 0 && len(wrong) > 0 {
		t.Fatal(wrong)
	}
}
