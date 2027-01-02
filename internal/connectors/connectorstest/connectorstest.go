// Package connectorstest lets an installation bring made-up connectors, for tests. No test needs one that exists.
package connectorstest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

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

// Adds adds a connector as a person does, with what they have typed, until the test is over. Its adapter runs on this computer and
// not in a container.
func Adds(t testing.TB, files connectors.Files, typed map[string]string) connectors.Item {
	t.Helper()
	after := t.TempDir()
	if err := connectors.Here.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	connectors.Here.Boxes(Unboxed{t.TempDir()})
	t.Cleanup(func() {
		connectors.Here.Boxes(nil)
		if err := connectors.Here.Open(after); err != nil {
			t.Error(err)
		}
	})
	it, err := connectors.Here.Read(files, typed, nil)
	if err == nil {
		err = connectors.Here.Yes(it, "its folder", "")
	}
	if err != nil {
		t.Fatal(err)
	}
	if wrong := connectors.Here.Problems(); len(wrong) > 0 {
		t.Fatal(wrong)
	}
	return it
}

// Unboxed starts adapters on this computer, from a folder.
type Unboxed struct{ Folder string }

// Run is one call.
func (u Unboxed) Run(ctx context.Context, c connectors.Call) (connectors.Done, error) {
	dir, err := os.MkdirTemp(u.Folder, "")
	if err != nil {
		return connectors.Done{}, err
	}
	defer os.RemoveAll(dir)
	if err := c.Files.Write(filepath.Join(dir, "connector"), c.Program); err != nil {
		return connectors.Done{}, err
	}
	for {
		d, err := connectors.Start(ctx, filepath.Join(dir, "connector", filepath.FromSlash(c.Program)), []string{"PATH=" + os.Getenv("PATH")}, c)
		if !errors.Is(err, syscall.ETXTBSY) { // a program that another test starts at this moment still has the file that was just written
			return d, err
		}
		time.Sleep(time.Millisecond)
	}
}
