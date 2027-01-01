package board

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
)

// A release turns the last step of each ticket that is in it, once, however often somebody tells of it. One that is undone
// takes it back.
func TestAReleaseTurnsItsTickets(t *testing.T) {
	h := boardtest.New(t, "github")
	s, ctx := scribe(t, h, map[int]string{1: "hand"}), context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s.read()
	h.Add(boardtest.Issue{Title: "The door opens", Labels: []string{"status/in-progress"}})
	s.read()
	b, err := Open(s.stateDir, h.Repo())
	must(err)
	h.Push("ada", "ticket-1-door")
	where, err := b.Fork(ctx)
	must(err)
	pull, err := b.Offer(ctx, where, "ticket-1-door", "Oil", "Refs #1.")
	must(err)
	must(b.Merge(ctx, pull.Number, pull.Commit))
	s.read()

	const first, second = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	var from []string
	names := func(numbers ...int) func(string) ledger.Named {
		return func(since string) ledger.Named { from = append(from, since); return ledger.Named{Tickets: numbers} }
	}
	passed := func() []string {
		t.Helper()
		is, err := s.Table(ctx, h.Repo(), false)
		must(err)
		return is.Cards[0].Passed
	}
	news := 0
	s.OnNews(func(string) { news++ })
	if is := passed(); !slices.Equal(is, []string{ledger.Merged}) {
		t.Fatalf("before it, ticket 1 has passed %v", is)
	}
	one := ledger.Release{How: ledger.ByStep, Run: "s1", Commit: first, At: time.Now()}
	must(s.Released(ctx, h.Repo()+".git", one, names(pull.Number)))
	must(s.Released(ctx, h.Repo(), one, names(pull.Number)))
	if is := passed(); !slices.Equal(is, []string{ledger.Merged, ledger.RolledOut}) || len(from) != 1 || from[0] != "" || news != 1 {
		t.Errorf("after it, it has passed %v; asked from %q, %d news", is, from, news)
	}
	sheet, err := s.Sheet(ctx, h.Repo(), 1)
	must(err)
	if !slices.Equal(sheet.Card.Passed, passed()) {
		t.Errorf("on its sheet it has passed %v", sheet.Card.Passed)
	}
	if sheet.Out == nil || sheet.Out.Run != "s1" || sheet.Out.How != ledger.ByStep || sheet.Out.Commit != first || !slices.Contains(sheet.Steps, ledger.RolledOut) {
		t.Errorf("its sheet says %+v of %v", sheet.Out, sheet.Steps)
	}

	// The next one begins where that one ended, and a tag on an older commit is no release.
	must(s.Released(ctx, h.Repo(), ledger.Release{How: ledger.ByStep, Run: "s2", Commit: second, At: time.Now()}, names()))
	must(s.Released(ctx, h.Repo(), ledger.Release{How: ledger.ByTag, Run: "v2", Commit: second, At: time.Now()}, names()))
	must(s.Released(ctx, h.Repo(), ledger.Release{How: ledger.ByTag, Run: "v1", Commit: first, At: time.Now().Add(-time.Hour)}, names()))
	if !slices.Equal(from, []string{"", first, ""}) {
		t.Errorf("they were asked from %q", from)
	}
	must(s.TakenBack(ctx, h.Repo(), "s9", "s7")) // of which nobody knows
	must(s.TakenBack(ctx, h.Repo(), "s3", "s1"))
	must(s.TakenBack(ctx, h.Repo(), "s3", "s1"))
	if is := passed(); !slices.Equal(is, []string{ledger.Merged}) {
		t.Errorf("when it is taken back, it has passed %v", is)
	}
}
