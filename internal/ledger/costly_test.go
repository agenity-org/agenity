package ledger

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// costs is a log with proven tickets of 3 points that have used these tokens, and ticket 100 of the same size that is in work.
func costsOf(proven ...int64) (events []Event) {
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	add := func(ticket int, kind Kind, d Data) {
		at = at.Add(time.Minute)
		events = append(events, Event{ID: fmt.Sprint(len(events)), At: at, Learned: at, Project: "shop", From: Own, Ticket: ticket, Kind: kind, By: By{Agent: "ada"}, Data: d})
	}
	for n, used := range proven {
		add(n+1, TicketCreated, Data{})
		add(n+1, TicketSized, Data{Points: 3})
		add(n+1, WorkStarted, Data{})
		add(n+1, TokensUsed, Data{Activity: Build, In: used - 1, Out: 1})
		add(n+1, ProofPassed, Data{How: Seen})
	}
	add(100, TicketCreated, Data{})
	add(100, TicketSized, Data{Points: 3})
	add(100, WorkStarted, Data{})
	return events
}

func usesAt(activity string, in, cached int64) Event {
	return Event{ID: NewID(), At: time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC), Project: "shop", From: Own, Ticket: 100, Kind: TokensUsed, By: By{Agent: "ada"}, Data: Data{Activity: activity, In: in, Cached: cached}}
}

func costlyNoted(n int64, times int) Event {
	return Event{ID: NewID(), At: time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC), Project: "shop", From: Own, Kind: TicketCostly, Data: Data{Nr: n, Times: times}}
}

func TestATicketThatUsesFarMoreThanUsual(t *testing.T) {
	five := []int64{10, 1000, 100, 90, 110} // the middle one is 100, and one that ran away does not move it
	sized := func(points int) Event {
		return Event{ID: NewID(), At: time.Date(2026, 12, 2, 7, 0, 0, 0, time.UTC), Project: "shop", From: Own, Ticket: 100, Kind: TicketSized, By: By{Person: true}, Data: Data{Points: points, Was: 3}}
	}
	about := func(kind Kind) Event {
		return Event{ID: NewID(), At: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC), Project: "shop", From: Own, Ticket: 100, Kind: kind, By: By{Person: true}, Data: Data{How: Seen}}
	}
	for name, is := range map[string]struct {
		proven []int64
		more   []Event
		steps  []int
	}{
		"2.9 times":                    {five, []Event{usesAt(Build, 290, 0)}, nil},
		"3 times":                      {five, []Event{usesAt(Build, 300, 0)}, []int{3}},
		"all activities count":         {five, []Event{usesAt(Build, 100, 0), usesAt(Review, 100, 0), usesAt(Proving, 50, 0), usesAt(Poker, 50, 0)}, []int{3}},
		"3 times, and noted":           {five, []Event{usesAt(Build, 300, 0), costlyNoted(100, 3)}, nil},
		"4.9 times, and noted":         {five, []Event{usesAt(Build, 490, 0), costlyNoted(100, 3)}, nil},
		"5 times":                      {five, []Event{usesAt(Build, 500, 0), costlyNoted(100, 3)}, []int{5}},
		"5 times, and noted":           {five, []Event{usesAt(Build, 900, 0), costlyNoted(100, 3), costlyNoted(100, 5)}, nil},
		"5 times at once":              {five, []Event{usesAt(Build, 500, 0)}, []int{3, 5}},
		"another one is noted":         {five, []Event{usesAt(Build, 300, 0), costlyNoted(1, 3)}, []int{3}},
		"four are proven":              {five[:4], []Event{usesAt(Build, 5000, 0)}, nil},
		"nobody has sized it":          {five, []Event{sized(0), usesAt(Build, 5000, 0)}, nil},
		"no other one is as big":       {five, []Event{sized(5), usesAt(Build, 5000, 0)}, nil},
		"it is proven":                 {five, []Event{usesAt(Build, 500, 0), about(ProofPassed)}, nil},
		"it is put aside":              {five, []Event{usesAt(Build, 500, 0), about(TicketParked)}, nil},
		"nobody asked for it":          {five, []Event{usesAt(Build, 500, 0), about(TicketOwn)}, nil},
		"nobody has told of any token": {five, nil, nil},
	} {
		events := append(costsOf(is.proven...), is.more...)
		var steps []int
		for _, one := range CostlyOnes(events, Tickets(events), usualDear, 100) {
			for _, step := range one.Steps {
				steps = append(steps, step.Times)
			}
		}
		if !slices.Equal(steps, is.steps) {
			t.Errorf("%s: the steps %v, and not %v", name, steps, is.steps)
		}
	}
}

// Whoever has heard of a ticket does not hear of it again when a person sets another number.
func TestAnotherNumberTellsNobodyTwice(t *testing.T) {
	noted := costlyNoted(100, 4)
	noted.Data.To = ToLead
	for name, is := range map[string]struct {
		noted Event
		steps []Dear
		want  []string
	}{
		"from before, and later now": {costlyNoted(100, 3), []Dear{{ToLead, 6}, {ToPerson, 20}}, nil},
		"later now":                  {noted, []Dear{{ToLead, 6}, {ToPerson, 20}}, nil},
		"earlier now":                {noted, []Dear{{ToLead, 2}, {ToPerson, 5}}, []string{ToPerson}},
	} {
		events := append(costsOf(100, 100, 100, 100, 100), usesAt(Build, 900, 0), is.noted)
		var who []string
		for _, one := range CostlyOnes(events, Tickets(events), is.steps, 100) {
			for _, step := range one.Steps {
				who = append(who, step.To)
			}
		}
		if !slices.Equal(who, is.want) {
			t.Errorf("%s: %v hear of it, and not %v", name, who, is.want)
		}
	}
}

var usualDear = []Dear{{ToLead, 3}, {ToPerson, 5}}

func TestWhatIsSaidOfACostlyTicket(t *testing.T) {
	events := append(costsOf(100, 100, 100, 100, 100), usesAt(Build, 100, 40), usesAt(Rework, 260, 200))
	all := CostlyOnes(events, Tickets(events), usualDear, 1, 2, 100, 7)
	if len(all) != 1 {
		t.Fatalf("%+v", all)
	}
	if is := all[0]; is.Number != 100 || is.Points != 3 || is.Who != "ada" || is.Used != 360 || is.Usual != 100 || is.Repairing != 260 || is.Again != 240 {
		t.Errorf("%+v", is)
	}
}
