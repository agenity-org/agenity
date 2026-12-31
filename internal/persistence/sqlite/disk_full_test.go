package sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/trouble"
)

// The database says by a number that the disk takes nothing more, and a person reads a sentence. Here the file may not grow.
func TestAFullDiskIsKnown(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "full.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE ledger (id TEXT PRIMARY KEY, at TIMESTAMP, learned TIMESTAMP, project TEXT, ticket INT, kind TEXT, who TEXT, data TEXT, origin TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA max_page_count = 20`); err != nil {
		t.Fatal(err)
	}
	for i := range 200 {
		err = NewLedgerRepository(db).Append(ctx, []persistence.LedgerRow{{ID: fmt.Sprint(i), At: time.Now(), Learned: time.Now(), Data: []byte(strings.Repeat("x", 4000))}})
		if err != nil {
			break
		}
	}
	if err == nil || !trouble.IsFull(err) || trouble.NotKept(err) != trouble.Full {
		t.Fatalf("%v: known as full %v", err, trouble.IsFull(err))
	}
	if _, err := db.Exec(`SELECT nothing FROM nowhere`); err == nil || trouble.IsFull(err) || !trouble.OfTheStore(err) {
		t.Fatalf("%v is not a full disk", err)
	}
}
