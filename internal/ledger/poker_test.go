package ledger

import (
	"maps"
	"testing"
	"time"
)

func TestWhatATicketWasLikeInTheEnd(t *testing.T) {
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	var events []Event
	add := func(ticket int, kind Kind, d Data) {
		start = start.Add(time.Minute)
		events = append(events, Event{ID: NewID(), At: start, Learned: start, Project: "p", From: Own, Ticket: ticket, Kind: kind, Data: d})
	}
	proven := func(ticket, points int, tokens int64) {
		add(ticket, TicketCreated, Data{})
		add(ticket, TicketSized, Data{Points: points})
		add(ticket, TokensUsed, Data{Activity: Build, In: tokens / 2})
		add(ticket, TokensUsed, Data{Activity: Rework, Out: tokens / 2})
		add(ticket, TokensUsed, Data{Activity: Poker, In: 9_000_000}) // belongs to no size
		add(ticket, ProofPassed, Data{How: Seen})
	}
	like := func(what string, ticket, want int) {
		t.Helper()
		points, ok := WasLike(events, Tickets(events), ticket)
		if points != want || ok != (want != 0) {
			t.Errorf("%s: #%d was like a %d (%v), and not a %d", what, ticket, points, ok, want)
		}
	}
	proven(1, 1, 100_000)
	proven(2, 1, 140_000)
	proven(9, 1, 900_000)
	like("two others of one size", 9, 0)
	proven(3, 1, 90_000)
	like("three others of one size", 9, 0)
	proven(4, 5, 1_000_000)
	like("three and one of another size", 9, 5)
	like("its own size", 1, 1)
	add(8, TicketCreated, Data{})
	add(8, TokensUsed, Data{Activity: Build, In: 100})
	like("one that is not proven", 8, 0)
	add(7, TicketCreated, Data{})
	add(7, ProofPassed, Data{How: Seen})
	like("one of which nobody knows the tokens", 7, 0)

	if poker, all := PokerUses(events, time.Time{}); poker != 45_000_000 || all != 45_000_000+2_230_100 {
		t.Errorf("poker used %d of %d", poker, all)
	}
	if poker, _ := PokerUses(events, start.Add(time.Hour)); poker != 0 {
		t.Errorf("poker used %d since later", poker)
	}
}

func TestWhatThePersonSaid(t *testing.T) {
	at := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	sized := func(minute int, d Data) Event {
		return Event{Ticket: 1, Kind: TicketSized, Learned: at.Add(time.Duration(minute) * time.Minute), At: at.Add(-time.Duration(minute) * time.Hour), Data: d}
	}
	poker, label, again, gone := sized(1, Data{Points: 5}), sized(2, Data{Points: 8, Was: 5, How: Person}), sized(3, Data{Points: 8}), sized(3, Data{Was: 5})
	for name, c := range map[string]struct {
		events []Event
		want   int
	}{
		"nobody": {nil, 0}, "others": {[]Event{poker}, 0}, "the person": {[]Event{poker, label}, 8},
		"the server tells it once more": {[]Event{poker, label, again, gone}, 8}, "in another order": {[]Event{gone, again, label, poker}, 8},
		"an agent since then":  {[]Event{poker, label, again, gone, sized(4, Data{Points: 3, Why: Asked})}, 0},
		"it is taken away":     {[]Event{poker, label, again, gone, sized(4, Data{Was: 8})}, 0},
		"of another ticket":    {[]Event{{Ticket: 2, Kind: TicketSized, Data: Data{Points: 8, How: Person}}}, 0},
		"the same as the vote": {[]Event{poker, sized(2, Data{Points: 5, Was: 5, How: Person})}, 5},
	} {
		if got := PersonSaid(c.events, 1); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

func TestWhatOnlyAgentsHaveSized(t *testing.T) {
	now := time.Now()
	vote := func(ticket, points, minute int) Event {
		at := now.Add(time.Duration(minute) * time.Minute)
		return Event{Ticket: ticket, Kind: TicketVoted, At: at, Learned: at, Data: Data{Points: points}}
	}
	got := Dealt([]Event{{Ticket: 2, Kind: TicketSized, Data: Data{Points: 3, How: Person}}, vote(1, 5, 2), vote(1, 3, 1), vote(2, 5, 1), vote(3, 0, 1), {Ticket: 1, Kind: TicketSized, Data: Data{Points: 5}}})
	if want := map[int]int{1: 5, 3: 0}; !maps.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

func TestTheLogTakesOnlyCardsThatThereAre(t *testing.T) {
	vote := func(cards ...Card) Event {
		return Event{ID: "x", At: time.Now(), Project: "p", From: Own, Ticket: 1, Kind: TicketVoted, Data: Data{Points: 3, Cards: cards}}
	}
	good := Card{Question: "count", Model: "M", Card: "3", Round: 1}
	if err := Check(vote(good, Card{Question: "risk", Card: "?", Round: 2})); err != nil {
		t.Error(err)
	}
	for _, wrong := range [][]Card{nil, {{Question: "count", Card: "4", Round: 1}}, {{Question: "why", Card: "3", Round: 1}}, {good, {Question: "count", Card: "3"}}, {{Question: "count", Card: "3", Round: 3}}} {
		if Check(vote(wrong...)) == nil {
			t.Errorf("the log takes %+v", wrong)
		}
	}
	first, second := vote(good), vote(good)
	first.ID, second.At, second.Data.Points = "y", first.At.Add(time.Second), 0
	if last := Votes([]Event{second, first}); len(last) != 1 || last[1].ID != "x" {
		t.Errorf("the last vote is %+v", last)
	}
}
