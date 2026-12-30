package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// The index of the words has no text of its own. That it lost those of a source that was removed
// shows only when it is asked itself, and not by what the search returns.
func TestTheIndexOfTheMemoryForgetsWhatWasRemoved(t *testing.T) {
	store, err := NewStore(t.Context(), filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := func(address, words string) persistence.MemorySource {
		return persistence.MemorySource{Address: address, Readers: persistence.Everybody, Kind: "text", Title: address, Changed: time.Now(), Learned: time.Now(),
			Passages: []persistence.MemoryPassage{{Place: "L1", Body: words, Terms: words, Size: 1}}}
	}
	in := func(word string) (n int) {
		t.Helper()
		if err := store.db.QueryRow(`SELECT count(*) FROM memory_index WHERE memory_index MATCH $1`, word).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	whole := func() {
		t.Helper()
		if _, err := store.db.Exec(`INSERT INTO memory_index (memory_index, rank) VALUES ('integrity-check', 1)`); err != nil {
			t.Errorf("the index has other words than the passages: %v", err)
		}
	}
	if err := store.Memory().Put(t.Context(), "shop", []persistence.MemorySource{source("file:a.md", "heliotrope"), source("file:b.md", "violet")}); err != nil {
		t.Fatal(err)
	}
	whole()
	if in("heliotrope") != 1 || in("violet") != 1 {
		t.Fatal("the words are not in the index")
	}
	if err := store.Memory().Put(t.Context(), "shop", []persistence.MemorySource{source("file:a.md", "turquoise")}); err != nil {
		t.Fatal(err)
	}
	if err := store.Memory().Remove(t.Context(), "shop", []string{"file:b.md"}); err != nil {
		t.Fatal(err)
	}
	whole()
	if in("heliotrope") != 0 || in("violet") != 0 || in("turquoise") != 1 {
		t.Errorf("the index knows heliotrope %d times, violet %d, turquoise %d", in("heliotrope"), in("violet"), in("turquoise"))
	}
}
