package sqlite

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
)

// The daemon and a command of the same version open the database of an earlier one at the same moment.
func TestSeveralOpenItAtOnce(t *testing.T) {
	for range 20 {
		path := filepath.Join(t.TempDir(), "agenity.db")
		earlier, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := earlier.Close(); err != nil {
			t.Fatal(err)
		}
		var all sync.WaitGroup
		for range 6 {
			all.Go(func() {
				s, err := NewStore(context.Background(), path)
				if err != nil {
					t.Error(err)
					return
				}
				if err := s.Close(); err != nil {
					t.Error(err)
				}
			})
		}
		all.Wait()
	}
}
