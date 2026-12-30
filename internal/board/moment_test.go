package board

import (
	"context"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Each moment has its own numbers and its own work, also one from before anybody kept a log. A program
// that shows today for all of them fails at the first one.
func TestAMomentOfAProject(t *testing.T) {
	git := boardtest.New(t, "github")
	now := time.Now()
	at := now.Add(-72 * time.Hour)
	git.Clock = func() time.Time { return at }
	git.Add(boardtest.Issue{Title: "Socks", Labels: []string{"points/5"}})
	at = now.Add(-48 * time.Hour)
	git.Add(boardtest.Issue{Title: "Shoes", Labels: []string{"points/3"}})
	at = now.Add(-24 * time.Hour)
	git.Edit(1, func(i *boardtest.Issue) { i.Closed = true })

	dir := t.TempDir()
	if err := runtime.SaveGitProviders(dir, []*runtime.GitProvider{{ID: "1", Kind: "github", RepoURL: git.URL, Token: git.Token}}); err != nil {
		t.Fatal(err)
	}
	log := newLog(t)
	s := NewScribe(dir, log, func(string) map[int]string { return nil })
	if err := s.Read(t.Context(), git.Repo()); err != nil {
		t.Fatal(err)
	}
	project := runtime.RepoAddress(git.Repo())
	begins, ends := time.Now(), time.Now().Add(20*time.Minute)
	for _, e := range []ledger.Event{
		{Ticket: 2, Kind: ledger.WorkStarted, By: ledger.By{Agent: "bob"}, At: begins, Learned: begins},
		{Ticket: 2, Kind: ledger.WorkSubmitted, By: ledger.By{Agent: "bob"}, At: ends, Learned: ends},
	} {
		e.ID, e.Project, e.From = ledger.NewID(), project, ledger.Own
		if err := log.Append(t.Context(), e); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]struct {
		at            time.Time
		scope, proven int
		bob           int // the ticket that it was at
	}{
		"before anything":  {now.Add(-80 * time.Hour), 0, 0, 0},
		"one ticket":       {now.Add(-60 * time.Hour), 5, 0, 0},
		"two of them":      {now.Add(-30 * time.Hour), 8, 0, 0},
		"one is proven":    {now.Add(-10 * time.Hour), 8, 5, 0},
		"bob works":        {begins.Add(10 * time.Minute), 8, 5, 2},
		"bob has ended it": {ends.Add(10 * time.Minute), 8, 5, 0},
	} {
		is, works, err := s.At(t.Context(), git.Repo(), want.at)
		if err != nil {
			t.Fatal(err)
		}
		var last ledger.Day
		if len(is.Days) > 0 {
			last = is.Days[len(is.Days)-1]
		}
		if last.Scope != want.scope || last.Proven != want.proven || works["bob"].Ticket != want.bob {
			t.Errorf("%s: %d of %d, bob is at %d", name, last.Proven, last.Scope, works["bob"].Ticket)
		}
	}
}

// oldLog is a log that is there already.
type oldLog []ledger.Event

func (w oldLog) Append(context.Context, ...ledger.Event) error { return nil }
func (w oldLog) Read(_ context.Context, _ string, since time.Time) (all []ledger.Event, _ error) {
	if since.IsZero() {
		return w, nil
	}
	return nil, nil
}

// How long the first page waits for its numbers, with 500 tickets and 50,000 events.
func BenchmarkAMoment(b *testing.B) {
	const project = "https://git.example.org/ada/shop"
	begins := time.Now().Add(-60 * 24 * time.Hour)
	var log oldLog
	add := func(n int, minutes int, kind ledger.Kind, d ledger.Data) {
		at := begins.Add(time.Duration(minutes) * time.Minute)
		log = append(log, ledger.Event{ID: ledger.NewID(), Project: project, Ticket: n, Kind: kind, Data: d, By: ledger.By{Agent: "bob"}, At: at, Learned: at, From: ledger.Own})
	}
	for n := 1; n <= 500; n++ {
		add(n, n*100, ledger.TicketCreated, ledger.Data{Type: "story"})
		add(n, n*100+1, ledger.TicketSized, ledger.Data{Points: 3})
		add(n, n*100+2, ledger.WorkStarted, ledger.Data{})
		for i := range 96 {
			add(n, n*100+3+i, ledger.TokensUsed, ledger.Data{Calls: 1, In: 1000, Out: 10})
		}
		if n%5 > 0 {
			add(n, n*100+99, ledger.ProofPassed, ledger.Data{How: ledger.Closed})
		}
	}
	s := NewScribe(b.TempDir(), log, func(string) map[int]string { return nil })
	for b.Loop() {
		is, _, err := s.At(b.Context(), project, time.Now())
		if last := is.Days[len(is.Days)-1]; err != nil || last.Scope != 1500 || last.Proven != 1200 {
			b.Fatal(err, last)
		}
	}
	b.ReportMetric(float64(len(log)), "events")
}
