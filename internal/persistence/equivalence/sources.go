package equivalence

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// sources are the documents that lie elsewhere: what a round found is taken in one step, and goes with its connection.
func sources(t *testing.T, r persistence.SourceRepository) {
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if body, err := r.Registration(ctx, "microsoft"); err != nil || body != "" {
		t.Errorf("before anybody has said it: %q, %v", body, err)
	}
	must(r.SetRegistration(ctx, "microsoft", "one"))
	must(r.SetRegistration(ctx, "microsoft", "two"))
	if body, err := r.Registration(ctx, "microsoft"); err != nil || body != "two" {
		t.Errorf("%q, %v", body, err)
	}

	at := time.Date(2026, 12, 31, 8, 0, 0, 123e6, time.UTC)
	c := persistence.SourceConnection{ID: "c1", Since: at, Body: "first"}
	var many []persistence.SourceItem
	for i := range 250 { // more than one statement takes
		many = append(many, persistence.SourceItem{Drive: "b!d", ID: fmt.Sprintf("i%03d", i), Parent: "top", Name: "Vertrag ü.docx", URL: "https://files.example.com/1", Sum: "s1", Size: 1 << 33, Changed: at})
	}
	many[0].Folder = true
	must(r.Take(ctx, c, persistence.SourceChange{Place: "p1", Put: many}, persistence.SourceChange{Place: "p2", Put: many[:3]}))
	all, err := r.Items(ctx, "p1")
	must(err)
	if !reflect.DeepEqual(all, many) {
		t.Errorf("%d items came back, and not as they were: %+v", len(all), all[:min(len(all), 1)])
	}
	if files, unread, err := r.Count(ctx, "p1"); err != nil || files != 249 || unread != 249 {
		t.Errorf("%d files, %d to read, %v", files, unread, err)
	}
	must(r.Learned(ctx, "p1", "i001", "s1"))
	must(r.Learned(ctx, "p1", "i002", "s1"))
	changed := many[2]
	changed.Learned, changed.Sum = "s1", "s2"
	c.Body = "second"
	must(r.Take(ctx, c, persistence.SourceChange{Place: "p1", Put: []persistence.SourceItem{changed}, Gone: []string{"i004", "i005"}}))
	next, err := r.Unread(ctx, "p1", "", 3)
	must(err)
	var ids []string
	for _, i := range next {
		ids = append(ids, i.ID)
	}
	if !reflect.DeepEqual(ids, []string{"i002", "i003", "i006"}) {
		t.Errorf("to read are %v: one was learned, one has changed, two are gone, and a folder is no file", ids)
	}
	if more, err := r.Unread(ctx, "p1", "i248", 3); err != nil || len(more) != 1 || more[0].ID != "i249" {
		t.Errorf("after a file: %+v, %v", more, err)
	}
	if in, err := r.Holders(ctx, "b!d", "i001"); err != nil || !reflect.DeepEqual(in, []string{"p1", "p2"}) {
		t.Errorf("a file lies in %v, %v", in, err)
	}
	if in, err := r.Holders(ctx, "another", "i001"); err != nil || len(in) != 0 {
		t.Errorf("the same ID in another library is another file: %v, %v", in, err)
	}
	two, err := r.Found(ctx, "b!d", "i001", "i000", "i004", "i006", "nothing")
	must(err)
	ids = nil
	for _, i := range two {
		ids = append(ids, i.ID+" "+i.Parent+" "+i.Name)
	}
	if !reflect.DeepEqual(ids, []string{"i001 top Vertrag ü.docx", "i001 top Vertrag ü.docx", "i006 top Vertrag ü.docx"}) {
		t.Errorf("found are %q: one file lies in two places, one in one, one is a folder, one is gone", ids)
	}
	var every []string
	for _, i := range many {
		every = append(every, i.ID)
	}
	if of, err := r.Found(ctx, "b!d", every...); err != nil || len(of) != 249 { // one is a folder, two are gone, and two lie in both
		t.Errorf("of all %d are found, %v", len(of), err)
	}
	for drive, ids := range map[string][]string{"another": {"i001"}, "b!d": nil} {
		if of, err := r.Found(ctx, drive, ids...); err != nil || len(of) != 0 {
			t.Errorf("of %q in %s there are %+v, %v", ids, drive, of, err)
		}
	}
	must(r.Take(ctx, c, persistence.SourceChange{Place: "p2", All: true, Put: many[1:2]}))
	if files, _, err := r.Count(ctx, "p2"); err != nil || files != 1 {
		t.Errorf("a complete round left %d, %v", files, err)
	}

	// All of a step or nothing: the second change cannot be written.
	ended, end := context.WithCancel(ctx)
	end()
	if err := r.Take(ended, persistence.SourceConnection{ID: "c1", Since: at, Body: "third"}, persistence.SourceChange{Place: "p1", All: true}); err == nil {
		t.Error("a step that was broken off says nothing")
	}
	must(r.Take(ctx, persistence.SourceConnection{ID: "c0", Since: at.Add(-time.Hour), Body: "older"}))
	is, err := r.Connections(ctx)
	must(err)
	if len(is) != 2 || is[0].ID != "c0" || is[1].Body != "second" || !is[1].Since.Equal(at) {
		t.Errorf("the connections are %+v", is)
	}
	must(r.RemoveConnection(ctx, "c1", []string{"p1", "p2"}))
	if is, err := r.Connections(ctx); err != nil || len(is) != 1 {
		t.Errorf("after one was taken away: %+v, %v", is, err)
	}
	if in, err := r.Holders(ctx, "b!d", "i001"); err != nil || len(in) != 0 {
		t.Errorf("its items are still there: %v, %v", in, err)
	}
}
