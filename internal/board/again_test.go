package board

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
)

func TestWhatACommitNames(t *testing.T) {
	w := Worked{Tickets: map[int]bool{7: false, 9: true}, Pulls: map[int][]int{30: {9}, 9: {7}}}
	for said, want := range map[string]struct {
		tickets []int
		unknown bool
	}{
		"a basket (#7)": {[]int{7}, false},
		"Merge pull request #30 from ada/fix/9-it": {[]int{9}, false},
		"fix: it, see ada/shop#9\n\nRefs #7":       {[]int{9, 7}, false},
		"See merge request ada/shop!30":            {[]int{9}, false},
		"See merge request !9, which is a ticket":  {[]int{7}, false},
		"a hat (#31)": {nil, true},
		"the colour #123456 and no number at all #": {nil, true},
		"no number": {nil, false},
	} {
		if tickets, unknown := w.Named(said); !reflect.DeepEqual(tickets, want.tickets) || unknown != want.unknown {
			t.Errorf("%q names %v, unknown %v", said, tickets, unknown)
		}
	}
}

// What git says of a repair stands in the log once, and the ticket shows it.
func TestARepairStandsAtTheWorkThatItChanges(t *testing.T) {
	h := boardtest.New(t, "github")
	s, ctx, at := scribe(t, h, nil), context.Background(), time.Now().Add(-time.Hour)
	event := func(ticket int, kind ledger.Kind, d ledger.Data) ledger.Event {
		at = at.Add(time.Second)
		return ledger.Event{ID: ledger.NewID(), At: at, Project: h.Repo(), From: ledger.Own, Ticket: ticket, Kind: kind, Data: d}
	}
	if err := s.Log().Append(ctx, event(7, ledger.TicketCreated, ledger.Data{}), event(7, ledger.WorkSubmitted, ledger.Data{Pull: 30}), event(7, ledger.WorkBuilt, ledger.Data{Pull: 30}),
		event(9, ledger.TicketCreated, ledger.Data{Type: "bug"}), event(9, ledger.WorkSubmitted, ledger.Data{Pull: 31}), event(11, ledger.WorkSubmitted, ledger.Data{Pull: 31})); err != nil {
		t.Fatal(err)
	}
	want := Worked{Tickets: map[int]bool{7: false, 9: true}, Pulls: map[int][]int{30: {7}, 31: {9, 11}}}
	if got, err := s.Worked(ctx, h.Repo()); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("the log knows %+v, %v", got, err)
	}
	for range 2 {
		if err := s.Traced(ctx, h.Repo(), 9, 7, "a commit"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Traced(ctx, h.Repo(), 9, 0, "another one"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Worked(ctx, h.Repo()); err != nil {
		t.Fatal(err)
	}
	is, n := s.standing(h.Repo()), 0
	for _, e := range is.events {
		if e.Kind == ledger.WorkTraced {
			n++
		}
	}
	if is.tickets[9].Mends != 7 || n != 2 {
		t.Errorf("#9 repairs #%d, in %d events", is.tickets[9].Mends, n)
	}
}

// How much was done again is measured by sprints, and by what the one before has used as long as the one that runs has used less.
func TestWhatWasDoneAgainInASprint(t *testing.T) {
	h := boardtest.New(t, "github")
	s, ctx := scribe(t, h, nil), context.Background()
	noon := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	event := func(ticket int, kind ledger.Kind, at time.Time, d ledger.Data) ledger.Event {
		return ledger.Event{ID: ledger.NewID(), At: at, Learned: at, Project: h.Repo(), From: ledger.Own, Ticket: ticket, Kind: kind, By: ledger.By{Agent: "ada"}, Data: d}
	}
	adds := func(all ...ledger.Event) {
		t.Helper()
		if err := s.Log().Append(ctx, all...); err != nil {
			t.Fatal(err)
		}
	}
	looks := func(hours int) Repeats {
		t.Helper()
		r, err := s.Repeats(ctx, h.Repo(), noon.Add(time.Duration(hours)*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := looks(0); r.Much || r.Judged || !r.Begin.IsZero() {
		t.Errorf("an empty project: %+v", r)
	}
	yesterday := noon.AddDate(0, 0, -1)
	for n := 1; n <= 5; n++ {
		at := yesterday.Add(time.Duration(n) * time.Minute)
		adds(event(n, ledger.TicketCreated, at, ledger.Data{}), event(n, ledger.WorkStarted, at, ledger.Data{}), event(n, ledger.TokensUsed, at, ledger.Data{Activity: ledger.Build, In: 100}))
		if n == 5 {
			if r := looks(-20); r.Judged || r.Much {
				t.Errorf("four tickets are finished: %+v", r)
			}
		}
		adds(event(n, ledger.ProofPassed, at.Add(time.Second), ledger.Data{How: ledger.Seen}))
	}
	uses := func(minute int, in int64) {
		adds(event(6, ledger.TokensUsed, noon.Add(time.Duration(minute)*time.Minute), ledger.Data{Activity: ledger.Build, In: in}))
	}
	adds(event(6, ledger.TicketCreated, noon.Add(time.Minute), ledger.Data{}), event(6, ledger.WorkStarted, noon.Add(time.Minute), ledger.Data{}))
	uses(2, 40)
	adds(event(6, ledger.RoundRed, noon.Add(3*time.Minute), ledger.Data{How: "check"}))
	uses(4, 100)
	r := looks(1)
	if r.Much || !r.Judged || r.Share != 71 || r.Again != 100 || !r.Begin.Equal(time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local)) {
		t.Errorf("exactly 20 of 100 of what the day before has used: %+v", r)
	}
	if !r.Proven[5] || r.Proven[6] || len(r.Aside) != 0 || r.Used(yesterday)[6] != (ledger.UsedAt{All: 140, Again: 100}) || r.Used(noon.Add(3 * time.Minute))[6] != (ledger.UsedAt{All: 100, Again: 100}) || len(r.Used(noon.Add(time.Hour))) != 0 {
		t.Errorf("%+v %v, used %v", r.Proven, r.Aside, r.Used(yesterday))
	}
	uses(5, 1)
	if r = looks(1); !r.Much || len(r.Dearest) != 1 || r.Dearest[0].Ticket != 6 || r.Dearest[0].Cost() != 101 {
		t.Errorf("one token more: %+v", r)
	}
	// An agent that puts it aside opens nothing by that.
	adds(event(6, ledger.TicketParked, noon.Add(6*time.Minute), ledger.Data{}))
	if r = looks(1); r.Aside[6] {
		t.Error("an agent has put it aside")
	}
	adds(event(6, ledger.TicketParked, noon.Add(7*time.Minute), ledger.Data{Back: true}))
	they := event(6, ledger.TicketParked, noon.Add(8*time.Minute), ledger.Data{})
	they.By = ledger.By{Person: true}
	adds(they)
	if r = looks(1); !r.Aside[6] {
		t.Error("the person has put it aside")
	}
}
