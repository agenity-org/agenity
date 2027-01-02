package apart

import (
	"os"
	"path/filepath"
	"testing"
)

// The copies are thrown away when the switch comes on, each time that it does, and nothing outside of their folder.
func TestTheCopiesGoWhenTheSwitchComesOn(t *testing.T) {
	dir, other := filepath.Join(t.TempDir(), "copies"), t.TempDir()
	copied, kept, far := filepath.Join(dir, "shop", "mirror.git"), filepath.Join(dir, "shop", "found.json"), filepath.Join(other, "mirror.git")
	lays := func() {
		t.Helper()
		for _, at := range []string{copied, far} {
			sh(t, other, `git init -q --bare "`+at+`"`)
		}
		if err := os.WriteFile(kept, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	lays()
	if err := os.Symlink(other, filepath.Join(dir, "elsewhere")); err != nil {
		t.Fatal(err)
	}
	starts := func(on string, stays bool) {
		t.Helper()
		t.Setenv("CHEPHERD_AGENTS_APART", on)
		if err := Copies(dir, "*/mirror.git"); err != nil {
			t.Error(err)
		}
		if _, err := os.Stat(copied); (err == nil) != stays {
			t.Errorf("with %q: %v", on, err)
		}
		for _, at := range []string{kept, far} {
			if _, err := os.Stat(at); err != nil {
				t.Error(err)
			}
		}
	}
	starts("", true)
	starts("1", false)
	lays()
	starts("1", true) // it was made since then
	starts("", true)
	starts("1", false)
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	if err := Copies(filepath.Join(dir, "none"), "*.git"); err != nil {
		t.Error(err)
	}
}
