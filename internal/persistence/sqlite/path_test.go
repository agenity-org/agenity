package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// The database lies where its path says, with the settings of Open, and nowhere else.
func TestTheDatabaseLiesWhereItsPathSays(t *testing.T) {
	for _, name := range []string{"plain", "C#", "what?", "100%", "a%41", "a b", "ü&x=1"} {
		beside := filepath.Join(t.TempDir(), "in")
		dir := filepath.Join(beside, name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		s, err := NewStore(context.Background(), filepath.Join(dir, "agenity.db"))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var mode string
		if err := s.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
			t.Errorf("%s: the journal is %q, %v", name, mode, err)
		}
		if err := s.Close(); err != nil {
			t.Error(err)
		}
		if is, err := os.Stat(filepath.Join(dir, "agenity.db")); err != nil || is.Size() == 0 {
			t.Errorf("%s: %v", name, err)
		}
		if all, err := os.ReadDir(beside); err != nil || len(all) != 1 {
			t.Errorf("%s: beside it lies %v, %v", name, all, err)
		}
	}
}
