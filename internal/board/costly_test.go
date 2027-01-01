package board

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
)

// What a ticket uses is looked at when its tokens are counted, and each step is said once, also by a program that has started again.
func TestACostlyTicketIsSaidOnce(t *testing.T) {
	h := boardtest.New(t, "github")
	s, ctx := scribe(t, h, nil), context.Background()
	at := time.Now().Add(-time.Hour)
	event := func(ticket int, kind ledger.Kind, d ledger.Data) ledger.Event {
		at = at.Add(time.Second)
		return ledger.Event{ID: ledger.NewID(), At: at, Project: h.Repo(), From: ledger.Own, Ticket: ticket, Kind: kind, By: ledger.By{Agent: "ada"}, Data: d}
	}
	var before []ledger.Event
	for n := 1; n <= 6; n++ {
		before = append(before, event(n, ledger.TicketCreated, ledger.Data{}), event(n, ledger.TicketSized, ledger.Data{Points: 3}), event(n, ledger.WorkStarted, ledger.Data{}))
		if n < 6 {
			before = append(before, event(n, ledger.TokensUsed, ledger.Data{Activity: ledger.Build, In: 100}), event(n, ledger.ProofPassed, ledger.Data{How: ledger.Seen}))
		}
	}
	if err := s.log.Append(ctx, before...); err != nil {
		t.Fatal(err)
	}
	heard := make(chan string, 20)
	hears := func(project string, is ledger.Costly) {
		if project != h.Repo() {
			t.Errorf("it is said of %s", project)
		}
		heard <- fmt.Sprintf("#%d %d of %d, steps %v", is.Number, is.Used, is.Usual, is.Steps)
	}
	s.OnCostly(hears)
	uses := func(s *Scribe, in int64) (said []string) {
		t.Helper()
		if err := s.Log().Append(ctx, event(6, ledger.TokensUsed, ledger.Data{Activity: ledger.Build, In: in})); err != nil {
			t.Fatal(err)
		}
		for k := s.of(h.Repo()); ; time.Sleep(time.Millisecond) {
			s.mu.Lock()
			over := k.weighs == nil
			s.mu.Unlock()
			if over {
				break
			}
		}
		for len(heard) > 0 {
			said = append(said, <-heard)
		}
		return said
	}
	if said := uses(s.Scribe, 290); len(said) != 0 {
		t.Errorf("2.9 times: %q", said)
	}
	if said := strings.Join(uses(s.Scribe, 10), "; "); said != "#6 300 of 100, steps [{lead 3}]" {
		t.Errorf("3 times: %q", said)
	}
	if said := uses(s.Scribe, 100); len(said) != 0 {
		t.Errorf("4 times: %q", said)
	}
	again := NewScribe(s.stateDir, s.log, nil)
	again.OnCostly(hears)
	if said := strings.Join(uses(again, 150), "; "); said != "#6 550 of 100, steps [{person 5}]" {
		t.Errorf("5.5 times, after a start: %q", said)
	}
	if said := uses(again, 5000); len(said) != 0 {
		t.Errorf("55 times: %q", said)
	}
	if noted := s.kinds(0, ledger.TicketCostly); len(noted) != 2 {
		t.Errorf("in the log: %+v", noted)
	}
}
