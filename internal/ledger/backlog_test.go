package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestEachTypeHasASign(t *testing.T) {
	for _, kind := range append([]string{""}, Types...) {
		if !slices.Contains(Signs, SignOf(kind)) {
			t.Errorf("%q has the sign %q", kind, SignOf(kind))
		}
		if (SignOf(kind) == "bug") != (Colour(kind) == Repair) {
			t.Errorf("%q is a bug as a sign or in the charts, and not in both", kind)
		}
	}
	if SignOf("wish") != "" {
		t.Error("what is no type has a sign")
	}
}

// inTurn writes them as "now 3 15 4, next 5 6".
func inTurn(turns map[int]Turn) string {
	var all []string
	for _, when := range Comes {
		var its []int
		for n, turn := range turns {
			if turn.When == when {
				its = append(its, n)
			}
		}
		if slices.SortFunc(its, func(a, b int) int {
			if d := turns[a].Rank - turns[b].Rank; d != 0 {
				return d
			}
			return a - b
		}); len(its) > 0 {
			all = append(all, when+" "+strings.Trim(fmt.Sprint(its), "[]"))
		}
	}
	return strings.Join(all, ", ")
}

func TestTheOrderOfTheBacklog(t *testing.T) {
	w := &looked{t: t, in: zone(t, "Asia/Muscat")}
	at := func(clock string) time.Time {
		hour, err := time.ParseInLocation("2006-01-02 15:04", "2027-01-11 "+clock, w.in)
		if err != nil {
			t.Fatal(err)
		}
		return hour
	}
	w.ready(at("09:00"), 1, 14, 3)
	w.ready(at("09:00"), 15, 15, 5)
	w.did(at("09:00"), 15, TicketOwn, Data{})
	w.did(at("09:00"), 14, TicketTyped, Data{Type: "bug"})
	w.did(at("09:00"), 20, TicketCreated, Data{}) // nobody has said how big it is
	w.did(at("09:00"), 13, TicketParked, Data{})
	w.did(at("09:00"), 5, TicketWaits, Data{Project: "shop"})
	w.did(at("09:01"), 1, WorkStarted, Data{})
	turns := func(now time.Time) (string, time.Time) {
		is := Show(w.events, now)
		var all []Ticket
		for _, n := range slices.Sorted(maps.Keys(is.Tickets)) {
			all = append(all, is.Tickets[n])
		}
		by, begins := Turns(w.events, is, now, Runs(w.events, is, now), 80, all)
		return inTurn(by), begins
	}

	// While nobody knows what a sprint brings nothing is promised for the next one either.
	w.until(at("09:01"), at("11:59"))
	if got, begins := turns(at("11:59")); got != "now 1, later 2 3 4 6 7 8 9 10 11 12 14 15 5, unsized 20, parked 13" || !begins.Equal(at("12:00")) {
		t.Errorf("in the first sprint: %s, and the next one begins at %s", got, begins)
	}
	w.did(at("11:59"), 1, ProofPassed, Data{How: Seen})
	w.did(at("11:59"), 2, ProofPassed, Data{How: Seen})
	w.did(at("11:59"), 3, WorkStarted, Data{})
	w.until(at("12:00"), at("12:01"))
	w.did(at("12:02"), 15, WorkStarted, Data{})
	if got, begins := turns(at("12:05")); got != "now 3 15 4, next 6 7, later 8 9 10 11 12 14 5, unsized 20, done 1 2, parked 13" || !begins.Equal(at("16:00")) {
		t.Errorf("in the second one: %s, and the next one begins at %s", got, begins)
	}

	w.did(at("12:10"), 0, FlowChosen, Data{Back: true})
	w.until(at("12:10"), at("12:12"))
	if got, begins := turns(at("12:15")); got != "now 3 15, next 4 6 7 8 9 10 11 12 14, later 5, unsized 20, done 1 2, parked 13" || !begins.IsZero() {
		t.Errorf("without sprints: %s, and the next one begins at %s", got, begins)
	}

	is := Show(w.events, at("12:15"))
	tickets := slices.Collect(maps.Values(is.Tickets))
	by, _ := Turns(w.events, is, at("12:15"), nil, 80, tickets)
	epics := map[int]int{1: 7, 2: 7, 14: 8, 13: 9, 4: 8}
	all, its := Backlog(tickets, by, func(n int) int { return epics[n] })
	if want := "{14 41 [{now 1 3} {next 9 27} {later 1 3} {unsized 1 2} {done 2 6} {parked 1 3}] map[bug:{1 1} story:{11 13}]}"; fmt.Sprint(all) != want { // #20 is guessed, and #15 is of Agenity itself
		t.Errorf("the whole is %v, and not %s", all, want)
	}
	if len(its) != 4 || its[0].Tickets != 10 || !its[7].Done() || its[8].Done() || its[9].Done() || its[8].Tickets != 2 || its[8].Points != 6 || its[8].Kinds["bug"] != (Share{1, 1}) || its[9].Tickets != 0 || NoTickets().Done() {
		t.Errorf("its epics are %v", its)
	}
}

// The board and the charts say the same number for the same thing.
func TestTheBacklogCountsAsTheCharts(t *testing.T) {
	events := aBigProject()[:20_000]
	now := noon.Add(100 * 24 * time.Hour)
	is := Show(events, now)
	tickets := slices.Collect(maps.Values(is.Tickets))
	turns, _ := Turns(events, is, now, nil, 80, tickets)
	all, _ := Backlog(tickets, turns, func(int) int { return 0 })
	last := is.Days[len(is.Days)-1]
	if all.Points != last.Scope || all.part(IsProven).Points != last.Proven || all.Tickets != last.Tickets || last.Scope == 0 {
		t.Errorf("the backlog has %d tickets with %d points, %d of them proven, and the charts say %+v", all.Tickets, all.Points, all.part(IsProven).Points, last.Lines)
	}
}
