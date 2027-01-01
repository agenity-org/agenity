package foryou

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// aBook is an Inbox in a database of this test.
func aBook(t *testing.T) persistence.InboxRepository {
	t.Helper()
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "agenity.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store.Inbox()
}

// watched counts what is written, and fails while it shall.
type watched struct {
	persistence.InboxRepository
	fails bool
	last  persistence.InboxChange
}

func (w *watched) Change(ctx context.Context, c persistence.InboxChange) error {
	if w.last = c; w.fails {
		return errors.New("no space left")
	}
	return w.InboxRepository.Change(ctx, c)
}

func (l *List) all(t *testing.T) string {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	b, err := json.Marshal(l.kept)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func filled(l *List) {
	at := noon.UTC()
	l.Ask(asks("q1", "shop", "Which colour?", at))
	l.Ask(asks("q2", "shop", "Which name?", at.Add(time.Second)))
	l.End("q1", Answered, "Blue", at.Add(time.Minute))
	l.Belongs("m1", "q1")
	l.Belongs("m2", "q2")
	l.AnsweredFirst("m3", First{Text: "It works on it.", At: at})
	l.Went("a", Step{Text: "builds", At: at})
	l.Visits("ada", "shop", at)
	l.Put(Item{ID: "n1", Kind: News, Key: "epic.done/shop/7", Team: "shop", Title: "Done", At: at.Add(2 * time.Second)})
}

func TestTheListIsTheSameAfterARestart(t *testing.T) {
	dir, book := t.TempDir(), &watched{InboxRepository: aBook(t)}
	l := In(dir, book)
	filled(l)
	if after := In(dir, book).all(t); after != l.all(t) {
		t.Errorf("after a restart:\n%s\nbefore it:\n%s", after, l.all(t))
	}
	l.End("q2", Answered, "Anna", noon.Add(time.Hour))
	if c := book.last; len(c.Items) != 1 || c.Items[0].ID != "q2" || c.Items[0].Ended == 0 || len(c.Notes)+len(c.RemoveItems)+len(c.RemoveNotes) != 0 {
		t.Errorf("an answer writes more than its row: %+v", c)
	}
}

func TestWhatStoodInTheFileComesAlongOnce(t *testing.T) {
	dir, book := t.TempDir(), aBook(t)
	path := filepath.Join(dir, "for-you.json")
	write := func(text string) {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const was = `{"items":[{"id":"q1","kind":"question","team":"shop","by":"a","from":"ann","text":"Which colour?","at":"2026-12-31T08:00:00Z","asked":"2026-12-31T08:00:00Z","times":1},` +
		`{"id":"l1","kind":"look","team":"shop","by":"a","from":"ann","text":"See it","at":"2026-12-31T08:01:00Z","asked":"2026-12-31T08:01:00Z","files":[{"name":"a.png","type":"image/png","size":3}]}],` +
		`"of":{"m2":"q1","m1":"q0"},"late":["m2","m1"],"steps":{"a":{"text":"builds","at":"2026-12-31T08:00:00Z"}},"visits":{"/":{"last":"2026-12-31T08:00:00Z"}},"firsts":{"m3":{"text":"Soon","at":"2026-12-31T08:00:00Z"}}}`
	write(was)
	l := In(dir, book)
	if got := l.Waiting(Question); len(got) != 1 || got[0].Text != "Which colour?" {
		t.Fatalf("the question is gone: %+v", got)
	}
	if got, _ := l.One("l1"); len(got.Files) != 1 || l.To("m1") != "q0" || l.LastStep("a").Text != "builds" || l.First("m3") == nil {
		t.Errorf("a part of it is gone: %s", l.all(t))
	}
	if !reflect.DeepEqual(l.kept.Late, []string{"m2", "m1"}) {
		t.Errorf("they lose their order: %v", l.kept.Late)
	}
	l.End("q1", Answered, "Blue", noon)
	if _, err := os.Stat(path); err == nil {
		t.Error("the file is taken again at the next start")
	}
	if again := In(dir, book); len(again.Waiting(Question)) != 0 || again.all(t) != l.all(t) {
		t.Errorf("after a restart: %s", again.all(t))
	}

	// The end came before the file was put aside: what is newer in the database wins.
	write(was)
	if again := In(dir, book); len(again.Waiting(Question)) != 0 || len(again.Waiting(Look)) != 1 {
		t.Errorf("the old file wins over the database: %s", again.all(t))
	}
}

func TestADatabaseThatCannotWrite(t *testing.T) {
	dir, book := t.TempDir(), &watched{InboxRepository: aBook(t), fails: true}
	l := In(dir, book)
	l.Ask(asks("q1", "shop", "Which colour?", noon))
	if len(l.Waiting(Question)) != 1 {
		t.Error("what could not be written is not there")
	}
	book.fails = false
	l.Ask(asks("q2", "shop", "Which name?", noon))
	if after := In(dir, book); len(after.Waiting(Question)) != 2 {
		t.Errorf("the next change does not write what is missing: %s", after.all(t))
	}
}
