package e2e

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// The state folder is named by a link that somebody changes while the daemon runs.
// The daemon keeps to the folder that it found at its start.
func TestTheDaemonKeepsItsStateFolder(t *testing.T) {
	h := newHouse(t, ".local/state/linked", ".local/state", "work")
	real := filepath.Join(t.TempDir(), "agenity")
	if err := os.MkdirAll(real, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, h.state); err != nil {
		t.Fatal(err)
	}
	h.starts()
	if err := os.Remove(h.state); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(h.state, 0o700); err != nil {
		t.Fatal(err)
	}
	h.person("next", filepath.Join(h.home, "work"))
	h.stop()
	_ = filepath.WalkDir(h.state, func(path string, _ fs.DirEntry, _ error) error {
		if path != h.state {
			t.Errorf("the daemon wrote into the folder in the place of the link: %s", path)
		}
		return nil
	})
	for _, name := range []string{"chepherd.db", "agents-folders.json"} {
		if _, err := os.Stat(filepath.Join(real, name)); err != nil {
			t.Error(err)
		}
	}
}
