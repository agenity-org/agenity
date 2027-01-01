package equivalence

import (
	"context"
	"reflect"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence"
)

func inbox(t *testing.T, r persistence.InboxRepository) {
	ctx := context.Background()
	const at = int64(1798732800123456789) // in nanoseconds: more than fits into 32 bits
	item := func(id string, at int64) persistence.InboxItemRow {
		return persistence.InboxItemRow{ID: id, Person: "ada", Project: "shop", Kind: "question", At: at, Body: []byte(`{"text": "` + id + ` “ä”"}`)}
	}
	note := func(what, id string, at int64) persistence.InboxNoteRow {
		return persistence.InboxNoteRow{What: what, ID: id, At: at, Body: []byte(`"m1"`)}
	}
	change := func(c persistence.InboxChange) {
		t.Helper()
		if err := r.Change(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	is := func(items []persistence.InboxItemRow, notes []persistence.InboxNoteRow) {
		t.Helper()
		gotItems, err := r.Items(ctx)
		if err != nil || !reflect.DeepEqual(gotItems, items) {
			t.Errorf("the items: %+v, %v", gotItems, err)
		}
		gotNotes, err := r.Notes(ctx)
		if err != nil || !reflect.DeepEqual(gotNotes, notes) {
			t.Errorf("the notes: %+v, %v", gotNotes, err)
		}
	}
	is(nil, nil)
	change(persistence.InboxChange{
		Items: []persistence.InboxItemRow{item("b", at+1), item("c", at), item("a", at)},
		Notes: []persistence.InboxNoteRow{note("of", "m2", at+1), note("step", "m2", at)}, // the same ID for two things
	})
	is([]persistence.InboxItemRow{item("a", at), item("c", at), item("b", at+1)}, []persistence.InboxNoteRow{note("step", "m2", at), note("of", "m2", at+1)})

	over := item("a", at)
	over.Ended, over.Project, over.Body = at+5, "store", []byte(`{"said": "yes"}`)
	moved := note("of", "m2", at-1)
	change(persistence.InboxChange{Items: []persistence.InboxItemRow{over}, Notes: []persistence.InboxNoteRow{moved},
		RemoveItems: []string{"c", "not there"}, RemoveNotes: []persistence.InboxNoteRow{{What: "step", ID: "m2"}}})
	is([]persistence.InboxItemRow{over, item("b", at+1)}, []persistence.InboxNoteRow{moved})
}
