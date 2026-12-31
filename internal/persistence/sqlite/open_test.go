package sqlite

import (
	"os"
	"path/filepath"
	"testing"
)

// A folder may have any name. The store lies in it and nowhere else, so two folders never share one.
func TestAStoreLiesWhereItsPathSays(t *testing.T) {
	for _, name := range []string{"plain", "two words", "a#1", "a#2", "what?", "what?mode=ro", "100%", "a%231"} {
		path := filepath.Join(t.TempDir(), name, "test.db")
		if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		store, err := NewStore(t.Context(), path)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var mode string
		if err := store.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
			t.Errorf("%s: the journal is %q, %v", name, mode, err)
		}
		store.Close()
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
