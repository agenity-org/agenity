package ledger

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const day = 24 * time.Hour

func endOf(date string) time.Time {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		panic(err)
	}
	return t.Add(day - time.Nanosecond)
}

// repairShop is the worked example of the method: ten days of a booking page for a bicycle
// repair shop, with 12 tickets of nine types.
func repairShop(t *testing.T) []Event {
	t.Helper()
	text, err := os.ReadFile("testdata/repair-shop.json")
	if err != nil {
		t.Fatal(err)
	}
	var events []Event
	if err := json.Unmarshal(text, &events); err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if err := Check(e); err != nil {
			t.Fatalf("%s: %v", e.ID, err)
		}
	}
	if len(events) != 102 {
		t.Fatalf("the example has %d events", len(events))
	}
	return events
}

// The numbers of the example, counted by hand: scope, left, built and not proven, proven, and
// of these new, keep, repair and learn; then what moved.
var ofTheShop = []string{
	"2027-01-10 26 26 0 0 0/0/0/0: #1 plan +5, #2 plan +3, #3 plan +2, #4 plan +3, #5 plan +3, #6 plan +1, #7 plan +2, #8 plan +5, #9 plan +2",
	"2027-01-11 26 24 3 2 0/0/0/2: #3 proven -2",
	"2027-01-12 28 23 5 5 0/3/0/2: #4 sized_again +2, #2 proven -3",
	"2027-01-13 28 18 5 10 0/8/0/2: #8 proven -5",
	"2027-01-14 30 15 3 15 5/8/0/2: #1 proven -5, #10 found +2",
	"2027-01-15 35 15 5 20 8/8/2/2: #5 proven -3, #11 wish +5, #10 proven -2",
	"2027-01-16 33 8 0 25 13/8/2/2: #4 proven -5, #9 dropped -2",
	"2027-01-17 34 13 7 21 8/8/3/2: #4 reopened +5, #12 found +1, #12 proven -1",
	"2027-01-18 34 5 0 29 13/11/3/2: #4 proven -5, #7 proven -2, #6 proven -1",
	"2027-01-19 34 0 0 34 18/11/3/2: #11 proven -5",
}

func lines(s State) []string {
	var all []string
	for _, d := range s.Days {
		var moves []string
		for _, m := range d.Moves {
			moves = append(moves, fmt.Sprintf("#%d %s %+d", m.Ticket, m.Cause, m.Scope-m.Proven))
		}
		all = append(all, fmt.Sprintf("%s %d %d %d %d %d/%d/%d/%d: %s", d.Day, d.Scope, d.Left, d.Built, d.Proven, d.New, d.Keep, d.Repair, d.Learn, strings.Join(moves, ", ")))
	}
	return all
}

// faults are the rules that a way of counting breaks: the numbers of the example, a past that
// moves, moves that do not add up, and a state that is not the one the tickets are in.
func faults(t *testing.T, count func([]Event, time.Time) State) []string {
	t.Helper()
	var found []string
	shop := repairShop(t)
	if got := lines(count(shop, endOf("2027-01-19"))); !slices.Equal(got, ofTheShop) {
		found = append(found, "the example is\n"+strings.Join(got, "\n"))
	}
	for seed := range uint64(60) {
		events := anything(seed, 150)
		last := count(events, noon.Add(15*day))
		found = append(found, addsUp(last)...)
		for n := range 14 {
			evening := endOf(noon.AddDate(0, 0, n).Format(time.DateOnly))
			drawn := count(events, evening).Days
			if len(drawn) > len(last.Days) || len(drawn) > 0 && !reflect.DeepEqual(drawn, last.Days[:len(drawn)]) {
				found = append(found, fmt.Sprintf("seed %d: what was drawn after %d days is another thing later", seed, n))
				break
			}
		}
	}
	return found
}

// addsUp compares each line with what moved it, and the last day with the tickets themselves.
func addsUp(s State) (found []string) {
	var before Day
	for _, d := range s.Days {
		scope, proven := before.Scope, before.Proven
		for _, m := range d.Moves {
			scope, proven = scope+m.Scope, proven+m.Proven
			if m.Cause == "" {
				found = append(found, d.Day+": a move without a cause")
			}
		}
		if scope != d.Scope || proven != d.Proven || d.Left != d.Scope-d.Proven || d.New+d.Keep+d.Repair+d.Learn != d.Proven || d.Built > d.Left || min(d.Scope, d.Left, d.Built, d.Proven, d.Guessed) < 0 {
			found = append(found, fmt.Sprintf("%+v does not add up, after %+v", d, before))
		}
		before = d
	}
	var now Day
	for _, t := range s.Tickets {
		c := t.counts()
		now.Scope, now.Proven, now.Guessed = now.Scope+c.scope, now.Proven+c.proven, now.Guessed+c.guessed
		if c.place == Unproven {
			now.Built += c.scope
		}
		now.Mends += c.mends
		if now.Own += c.own; c.place != Proven {
			now.OwnLeft += c.own
		}
	}
	all := slices.Collect(maps.Values(s.Tickets))
	if on := asCharted(Sums(all)); on[3] != before.Built || on[4] != before.Proven || on[0]+on[1]+on[2]+on[3] != before.Left {
		found = append(found, fmt.Sprintf("the board has %+v, and the last day is %+v", on, before))
	}
	if now.Scope != before.Scope || now.Proven != before.Proven || now.Built != before.Built || now.Guessed != before.Guessed || now.Mends != before.Mends || now.Own != before.Own || now.OwnLeft != before.OwnLeft {
		found = append(found, fmt.Sprintf("the last day is %+v, and the tickets are %+v", before, now))
	}
	return found
}

// anything is a history of any events in any order, a third of them learned up to three days late.
func anything(seed uint64, many int) []Event {
	r := rand.New(rand.NewPCG(seed, 7))
	of := []Kind{TicketCreated, TicketSized, TicketSized, TicketTyped, TicketSplit, TicketParked, TicketDropped, TicketReopened, WorkStarted, WorkHandedOver, WorkSubmitted, WorkBuilt, ReviewReturned, ProofPassed, ProofPassed, ProofFailed, TokensUsed, LimitReached, TicketReady, WorkLaidDown, ProofAsked, ProofsBegan, TicketOwn, WorkTraced}
	pick := func(words ...string) string { return words[r.IntN(len(words))] }
	var events []Event
	for i := range many {
		// Whole hours, so that several happen at once.
		e := event(fmt.Sprintf("e%03d", i), 1+r.IntN(12), of[r.IntN(len(of))], noon.Add(time.Duration(r.IntN(10*24))*time.Hour), Data{})
		if i < 12 {
			e.Kind, e.Ticket = TicketCreated, i+1
		}
		if r.IntN(3) == 0 {
			e.Learned = e.At.Add(time.Duration(r.IntN(72)) * time.Hour)
		}
		if r.IntN(2) == 0 {
			e.By = By{Agent: pick("ada", "ben")}
		}
		switch e.Kind {
		case TicketCreated:
			e.By.Person = e.By.Agent == ""
			e.Data.Cause = pick("", "", Plan, Found, Wish, Split)
		case TicketTyped:
			e.Data.Type = pick("story", "bug", "task", "spike")
		case TicketSized:
			e.Data.Points, e.Data.Why = r.IntN(9), pick("", Asked)
		case TicketParked:
			e.Data.Back = r.IntN(2) == 0
		case WorkTraced:
			if e.Data.CausedBy = r.IntN(13); e.Data.CausedBy == e.Ticket {
				e.Data.CausedBy = 0
			}
		case ProofPassed:
			e.Data.How = pick("", Closed)
		case TokensUsed:
			e.Data.Activity, e.Data.Out = Build, 5
		case WorkSubmitted:
			e.Data.How = pick("", Uat, Completed)
		case WorkLaidDown:
			e.Data.How = pick(InWork, Uat, Completed, Back)
		case LimitReached, ProofsBegan:
			e.Ticket = 0
		}
		events = append(events, e)
		if r.IntN(10) == 0 { // somebody tells it again
			e.Learned = e.Learned.Add(30 * time.Hour)
			events = append(events, e)
		}
	}
	return events
}

func TestEachDayShowsWhatWasKnown(t *testing.T) {
	for _, fault := range faults(t, Fold) {
		t.Error(fault)
	}
}

// Whoever counts the easy way is found out.
func TestTheEasyWaysToCountAreWrong(t *testing.T) {
	present := func(events []Event, until time.Time) State {
		var known []Event
		for _, e := range events {
			if !e.Learned.After(until) {
				known = append(known, e)
			}
		}
		return Fold(known, until)
	}
	for how, count := range map[string]func([]Event, time.Time) State{
		"nothing is ever left": func(events []Event, until time.Time) State {
			s := present(events, until)
			for i := range s.Days {
				s.Days[i].Left = 0
			}
			return s
		},
		"each day is as today": func(events []Event, until time.Time) State {
			s := present(events, until)
			for i := range s.Days {
				at := s.Days[i].Day
				s.Days[i] = s.Days[len(s.Days)-1]
				s.Days[i].Day = at
			}
			return s
		},
		"there are no days": func(events []Event, until time.Time) State {
			s := present(events, until)
			s.Days = nil
			return s
		},
		"late news change the past": func(events []Event, until time.Time) State {
			var known []Event
			for _, e := range events {
				if !e.Learned.After(until) {
					e.Learned = e.At
					known = append(known, e)
				}
			}
			return Fold(known, until)
		},
		"late news are passed over": func(events []Event, until time.Time) State {
			s := present(events, until)
			s.Tickets = Tickets(slices.DeleteFunc(slices.Clone(events), func(e Event) bool { return e.Learned.After(e.At) || e.Learned.After(until) }))
			return s
		},
		"built is as good as proven": func(events []Event, until time.Time) State {
			s := present(events, until)
			for i, d := range s.Days {
				s.Days[i].Left, s.Days[i].Proven, s.Days[i].Built = d.Left-d.Built, d.Proven+d.Built, 0
			}
			return s
		},
	} {
		if found := faults(t, count); len(found) == 0 {
			t.Errorf("%s, and nobody sees it", how)
		}
	}
	if found := faults(t, present); len(found) != 0 {
		t.Errorf("and what is not known yet makes a difference: %s", found[0])
	}
}

// What is learned a day late moves the day on which it is learned, with the day of its
// happening beside it. The state is the one that timely news would have given.
func TestLateNews(t *testing.T) {
	events := []Event{
		event("1", 1, TicketCreated, noon, Data{}),
		event("2", 1, TicketSized, noon, Data{Points: 5}),
		event("3", 2, TicketCreated, noon, Data{}),
		event("4", 2, TicketSized, noon, Data{Points: 3}),
		event("5", 1, WorkStarted, noon.Add(day), Data{}),
	}
	was := Fold(events, noon.Add(2*day))
	late := event("6", 1, ProofPassed, noon.Add(day+time.Hour), Data{})
	late.Learned = noon.Add(2*day + time.Hour)
	events = append(events, late)
	s := Fold(events, noon.Add(2*day+2*time.Hour))
	if got := s.Days; len(got) != 3 || got[1].Left != 8 || !reflect.DeepEqual(got[:2], was.Days[:2]) {
		t.Errorf("the days before have moved: %+v", got)
	}
	if got := s.Days[2]; got.Left != 3 || !reflect.DeepEqual(got.Moves, []Move{{Ticket: 1, Cause: Proven, Proven: 5, Happened: "2027-01-11"}}) {
		t.Errorf("the day on which it was learned: %+v", got)
	}

	// It was opened again before that was heard of: that it was proven is older news.
	events[5] = event("6", 1, TicketReopened, noon.Add(day+2*time.Hour), Data{})
	events = append(events, late)
	events[6].ID = "7"
	s = Fold(events, noon.Add(3*day))
	if got := s.Days[len(s.Days)-1]; got.Left != 8 || got.Proven != 0 {
		t.Errorf("the older news won: %+v", got)
	}
}

// The first reading of a Git server tells what happened before this Agenity was there. Nothing
// had been drawn, so each day gets its own.
func TestTheDaysBeforeTheLogBegan(t *testing.T) {
	learned := noon.Add(30 * day)
	history := []Event{
		event("1", 1, TicketCreated, noon, Data{}), event("2", 1, ProofPassed, noon.Add(9*day), Data{How: Closed}),
		event("3", 2, TicketCreated, noon.Add(5*day), Data{Estimated: true}),
	}
	for i := range history {
		history[i].Learned, history[i].From = learned, "github"
	}
	early := event("0", 2, WorkStarted, noon.Add(29*day), Data{}) // Agenity itself saw it a day before that
	s := Fold(append(history, early), learned.Add(day))
	if len(s.Days) != 32 || s.Days[0].Scope != 2 || s.Days[4].Scope != 2 || s.Days[5].Scope != 4 || s.Days[8].Left != 4 || s.Days[9].Left != 2 || s.Days[31].Left != 2 {
		t.Errorf("the days: %+v", s.Days)
	}
	if !s.Opened.Equal(learned) || s.FromBefore != 2 || !s.Estimated {
		t.Errorf("opened %s, %d points from before, estimated %v", s.Opened, s.FromBefore, s.Estimated)
	}
	if empty := Fold([]Event{early}, learned); empty.Days != nil || !empty.Opened.IsZero() {
		t.Errorf("a project of which no ticket is known: %+v", empty)
	}
}

func TestAnyOrderGivesOneState(t *testing.T) {
	until := noon.Add(15 * day)
	for name, events := range map[string][]Event{"the example": repairShop(t), "anything": anything(3, 200)} {
		want := Fold(events, until)
		r := rand.New(rand.NewPCG(1, 2))
		mixed := slices.Clone(events)
		for i := range 1000 {
			r.Shuffle(len(mixed), func(a, b int) { mixed[a], mixed[b] = mixed[b], mixed[a] })
			if got := Fold(mixed, until); !reflect.DeepEqual(got, want) {
				t.Fatalf("%s: another state in the order %d", name, i)
			}
		}
		if got := Fold(slices.Concat(mixed, events), until); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: another state when each event is there twice", name)
		}
		for n, ticket := range Tickets(mixed) {
			ticket.Guess = want.Tickets[n].Guess
			if !reflect.DeepEqual(ticket, want.Tickets[n]) {
				t.Errorf("%s: ticket #%d is %+v in one place and %+v in the other", name, n, ticket, want.Tickets[n])
			}
		}
	}
}

func TestHowEachEventCounts(t *testing.T) {
	ada, person := By{Agent: "ada"}, By{Person: true}
	type did struct {
		kind Kind
		by   By
		d    Data
	}
	made := func(points int) []did {
		return []did{{TicketCreated, ada, Data{}}, {TicketSized, ada, Data{Points: points}}}
	}
	for what, c := range map[string]struct {
		first []did
		next  did // a day later
		want  string
	}{
		"sized again before the start":      {made(3), did{TicketSized, ada, Data{Points: 5}}, "5 0 0 0: sized_again 2 0"},
		"it was more work":                  {append(made(3), did{WorkStarted, ada, Data{}}), did{TicketSized, ada, Data{Points: 8}}, "3 0 0 0:"},
		"another thing was asked for":       {append(made(3), did{WorkStarted, ada, Data{}}), did{TicketSized, ada, Data{Points: 8, Why: Asked}}, "8 0 0 0: sized_again 5 0"},
		"a person sizes it after the start": {append(made(3), did{WorkStarted, ada, Data{}}), did{TicketSized, person, Data{Points: 8}}, "8 0 0 0: sized_again 5 0"},
		"nobody has sized it":               {[]did{{TicketCreated, ada, Data{}}}, did{WorkStarted, ada, Data{}}, "2 0 0 2:"},
		"sized for the first time later":    {[]did{{TicketCreated, ada, Data{}}, {WorkStarted, ada, Data{}}}, did{TicketSized, ada, Data{Points: 5}}, "5 0 0 0: sized 3 0"},
		"the size is taken away":            {made(5), did{TicketSized, ada, Data{Was: 5}}, "2 0 0 2: sized_again -3 0"},
		"an older size is taken away":       {made(5), did{TicketSized, ada, Data{Was: 3}}, "5 0 0 0:"},
		"merged":                            {made(5), did{WorkBuilt, ada, Data{}}, "5 0 5 0:"},
		"proven":                            {append(made(5), did{WorkBuilt, ada, Data{}}), did{ProofPassed, ada, Data{}}, "5 5 0 0: proven 0 5"},
		"the proof fails":                   {append(made(5), did{WorkBuilt, ada, Data{}}), did{ProofFailed, ada, Data{}}, "5 0 0 0:"},
		"opened again":                      {append(made(5), did{ProofPassed, ada, Data{}}), did{TicketReopened, ada, Data{}}, "5 0 0 0: reopened 0 -5"},
		"dropped":                           {made(5), did{TicketDropped, person, Data{}}, "0 0 0 0: dropped -5 0"},
		"wanted again":                      {append(made(5), did{TicketDropped, person, Data{}}), did{TicketReopened, person, Data{}}, "5 0 0 0: reopened 5 0"},
		"cut":                               {made(5), did{TicketSplit, ada, Data{Into: []int{2, 3}}}, "0 0 0 0: split -5 0"},
		"laid aside":                        {made(5), did{TicketParked, ada, Data{}}, "0 0 0 0: parked -5 0"},
		"taken up again":                    {append(made(5), did{TicketParked, ada, Data{}}), did{TicketParked, ada, Data{Back: true}}, "5 0 0 0: parked 5 0"},
		"taken up by its work":              {append(made(5), did{TicketParked, ada, Data{}}), did{WorkStarted, ada, Data{}}, "5 0 0 0: parked 5 0"},
		"its round is green":                {append(made(5), did{WorkStarted, ada, Data{}}), did{RoundGreen, ada, Data{}}, "5 0 0 0:"},
		"its round is red":                  {append(made(5), did{WorkBuilt, ada, Data{}}), did{RoundRed, ada, Data{How: "check"}}, "5 0 5 0:"},
		"given to another one":              {append(made(5), did{WorkStarted, ada, Data{}}), did{WorkHandedOver, ada, Data{To: "ben"}}, "5 0 0 0:"},
	} {
		var events []Event
		for i, e := range append(slices.Clone(c.first), c.next) {
			at := noon.Add(time.Duration(i) * time.Minute)
			if i == len(c.first) {
				at = at.Add(day)
			}
			next := event(fmt.Sprint(i), 1, e.kind, at, e.d)
			next.By = e.by
			events = append(events, next)
		}
		s := Fold(events, noon.Add(day+time.Hour))
		d := s.Days[len(s.Days)-1]
		got := fmt.Sprintf("%d %d %d %d:", d.Scope, d.Proven, d.Built, d.Guessed)
		for _, m := range d.Moves {
			got += fmt.Sprintf(" %s %d %d", m.Cause, m.Scope, m.Proven)
		}
		if got != c.want {
			t.Errorf("%s: %s, and not %s", what, got, c.want)
		}
	}
}

// Where a ticket comes from when nobody says it, and how big it counts when nobody has sized it.
// A new project begins with a ticket of Agenity itself. Nobody has asked for it, so it is in none of the numbers of the project:
// not in what is left, not in what is proven, not in the hours of the work or the tokens of a point. It stands beside them.
func TestWhatAgenityPutsThereCountsApart(t *testing.T) {
	var events []Event
	add := func(ticket int, kind Kind, d Data) {
		e := event(fmt.Sprintf("%03d", len(events)), ticket, kind, noon.Add(time.Duration(len(events))*time.Minute), d)
		e.By.Agent = "ada"
		events = append(events, e)
	}
	is := func(when, want string) State {
		t.Helper()
		s := Fold(events, noon.Add(36*time.Hour))
		l := s.Days[len(s.Days)-1].Lines
		if got := fmt.Sprintf("%d of %d proven in %d tickets, %d left, own %d, %d left", l.Proven, l.Scope, l.Tickets, l.Left, l.Own, l.OwnLeft); got != want {
			t.Errorf("%s: %s, and not %s", when, got, want)
		}
		for _, wrong := range addsUp(s) {
			t.Errorf("%s: %s", when, wrong)
		}
		return s
	}
	add(1, TicketCreated, Data{})
	add(1, TicketSized, Data{Points: 2})
	add(1, TicketOwn, Data{})
	is("a new project", "0 of 0 proven in 0 tickets, 0 left, own 2, 2 left")
	add(1, WorkStarted, Data{})
	add(1, TokensUsed, Data{Activity: Build, Out: 70})
	add(2, TicketCreated, Data{})
	add(2, TicketSized, Data{Points: 3})
	add(2, WorkStarted, Data{})
	add(2, TokensUsed, Data{Activity: Build, Out: 30})
	add(2, ProofPassed, Data{How: Seen})
	s := is("the wish is done", "3 of 3 proven in 1 tickets, 0 left, own 2, 2 left")
	if at := s.Course.Moments[s.Course.Begun].Event.Ticket; at != 2 {
		t.Errorf("the work of the project began at ticket %d", at)
	}
	add(1, ProofPassed, Data{How: Checks})
	s = is("and that of Agenity too", "3 of 3 proven in 1 tickets, 0 left, own 2, 0 left")
	if got := s.Cost.Until(noon.Add(36 * time.Hour)); got[OnProven] != 30 || got[Points] != 3 || got[OnNone] != 70 {
		t.Errorf("the tokens are %v", got)
	}
	if own := s.Course.Ways[0]; !own.Own || own.Steps[len(own.Steps)-1].Points != 2 || s.Course.Ways[1].Own {
		t.Errorf("the board shows %+v and %+v", own, s.Course.Ways[1])
	}
	if lies := Sums(slices.Collect(maps.Values(s.Tickets)))[4]; lies.ID != Proven || lies.Tickets != 2 || lies.Points != 3 {
		t.Errorf("the column has %+v", lies)
	}

	// A version before did not tell the log. The day on which it learns it says so, and the days before stay as they were drawn.
	events[2].Learned = noon.Add(26 * time.Hour)
	s = is("a project of before", "3 of 3 proven in 1 tickets, 0 left, own 2, 0 left")
	if s.Days[0].Scope != 5 || s.Days[0].Proven != 5 || !reflect.DeepEqual(s.Days[1].Moves, []Move{{Ticket: 1, Cause: Apart, Scope: -2, Proven: -2, Happened: "2027-01-10"}}) {
		t.Errorf("the days are %+v", s.Days)
	}
}

func TestWhereATicketComesFrom(t *testing.T) {
	var events []Event
	add := func(ticket int, kind Kind, by By, d Data) {
		e := event(fmt.Sprintf("%03d", len(events)), ticket, kind, noon.Add(time.Duration(len(events))*time.Minute), d)
		e.By = by
		events = append(events, e)
	}
	add(1, TicketCreated, By{Person: true}, Data{})
	add(1, TicketSized, By{}, Data{Points: 3})
	add(2, TicketCreated, By{}, Data{})
	add(2, TicketSized, By{}, Data{Points: 8})
	add(1, ProofPassed, By{}, Data{})
	add(2, ProofPassed, By{}, Data{})
	add(3, TicketCreated, By{Person: true}, Data{})
	add(4, TicketCreated, By{Agent: "ada"}, Data{})
	add(5, TicketCreated, By{Person: true}, Data{})
	add(5, TicketTyped, By{Person: true}, Data{Type: "bug"})
	add(6, TicketCreated, By{Agent: "ada"}, Data{Cause: Split})
	var got []string
	for _, m := range Fold(events, noon.Add(time.Hour)).Days[0].Moves {
		got = append(got, fmt.Sprintf("%d %s %d", m.Ticket, m.Cause, m.Scope))
	}
	if want := []string{"1 plan 3", "2 plan 8", "1 proven 0", "2 proven 0", "3 wish 8", "4 plan 8", "5 found 8", "6 split 8"}; !slices.Equal(got, want) {
		t.Errorf("%q, and not %q", got, want)
	}
}

func TestTheDayEndsWhereThePersonIs(t *testing.T) {
	events := []Event{event("1", 1, TicketCreated, noon.Add(10*time.Hour), Data{}), event("2", 1, ProofPassed, noon.Add(13*time.Hour), Data{})}
	for zone, want := range map[int]string{0: "[2027-01-10 2027-01-11]", 4: "[2027-01-11]"} {
		var days []string
		for _, d := range Fold(events, noon.Add(14*time.Hour).In(time.FixedZone("", zone*3600))).Days {
			days = append(days, d.Day)
		}
		if fmt.Sprint(days) != want {
			t.Errorf("%d hours east: %v", zone, days)
		}
	}
}

// Who works at what, and what it took: nobody knows is not the same as none.
func TestWhoWorksAtWhat(t *testing.T) {
	by := func(name string, e Event) Event {
		e.By.Agent = name
		return e
	}
	events := []Event{
		by("ada", event("1", 1, WorkStarted, noon, Data{})), by("ben", event("2", 2, WorkStarted, noon, Data{})), by("eli", event("3", 3, WorkStarted, noon, Data{})),
		by("ada", event("4", 1, WorkHandedOver, noon.Add(time.Hour), Data{To: "ada-2"})),
		event("5", 2, WorkSubmitted, noon.Add(time.Hour), Data{}),
		event("6", 3, TokensUsed, noon, Data{Activity: Build, Calls: 1, In: 10, Cached: 4, Out: 2}),
		event("7", 3, TokensUsed, noon, Data{Activity: Build, Calls: 2, In: 5, Out: 1}),
	}
	if got := Busy(events); !reflect.DeepEqual(got, map[string]int{"ada-2": 1, "eli": 3}) {
		t.Errorf("who works at what: %v", got)
	}
	tickets := Tickets(events)
	if got := tickets[3].Tokens; got == nil || *got != (Tokens{3, 15, 4, 3}) || tickets[1].Tokens != nil {
		t.Errorf("the tokens: %+v, and %+v where nobody knows", got, tickets[1].Tokens)
	}
}

// A page that waits longer than a moment for its chart is not looked at.
func TestAHundredThousandEvents(t *testing.T) {
	events := aBigProject()
	best := work{time: time.Hour}
	for range 3 {
		is := works(func() {
			if s := Fold(events, noon.Add(400*day)); len(s.Days) != 401 || len(s.Tickets) != 5000 {
				t.Fatalf("%d days, %d tickets", len(s.Days), len(s.Tickets))
			}
		})
		if is.time < best.time {
			best = is
		}
	}
	t.Logf("%d events with %s", len(events), best)
	best.within(t, "to fold", 8*len(events), 160<<20, time.Second)
}

func BenchmarkFold(b *testing.B) {
	events := aBigProject()
	for b.Loop() {
		Fold(events, noon.Add(400*day))
	}
}

// aBigProject is more than a year with 5,000 tickets and 100,000 events, some of them late.
func aBigProject() []Event {
	r := rand.New(rand.NewPCG(5, 5))
	all := []Kind{TicketCreated, TicketSized, TicketTyped, WorkStarted, WorkSubmitted, WorkBuilt, ProofPassed, TicketReopened, WorkSubmitted, WorkBuilt, ProofPassed}
	var events []Event
	for i := range 100_000 {
		step := i % 20
		ticket := 1 + i/20
		at := noon.Add(time.Duration(ticket)*time.Hour + time.Duration(step*r.IntN(600))*time.Minute)
		e := event(fmt.Sprintf("%032x", r.Uint64()), ticket, TokensUsed, at, Data{Activity: Build, Out: 100})
		if step < len(all) {
			e.Kind, e.Data = all[step], Data{}
		}
		switch e.Kind {
		case TicketSized:
			e.Data.Points = 1 + r.IntN(8)
		case TicketTyped:
			e.Data.Type = []string{"story", "bug", "task", "spike"}[r.IntN(4)]
		}
		if r.IntN(10) == 0 {
			e.Learned = e.At.Add(time.Duration(r.IntN(3000)) * time.Minute)
		}
		events = append(events, e)
	}
	return events
}

// asCharted are the columns as the charts count them.
func asCharted(sums []Sum) (all []int) {
	for _, s := range sums {
		all = append(all, s.Points+s.Guessed)
	}
	return all
}

// While nobody has sized a ticket a project is counted in tickets, and nobody reads of points that nobody gave.
func TestWhileNobodyHasSizedATicket(t *testing.T) {
	events := []Event{
		event("1", 1, TicketCreated, noon, Data{}), event("2", 2, TicketCreated, noon, Data{}), event("3", 3, TicketCreated, noon, Data{}),
		event("4", 3, TicketSized, noon.Add(time.Hour), Data{Points: 5}), event("5", 3, TicketDropped, noon.Add(2*time.Hour), Data{}),
		event("6", 1, ProofPassed, noon.Add(3*time.Hour), Data{}),
	}
	lines := func(at time.Time, count func([]Event, time.Time) State) Lines {
		is := count(events, at)
		if m := is.Course.Moments[len(is.Course.Moments)-1].Lines; m != is.Days[len(is.Days)-1].Lines {
			t.Errorf("the day says %+v, and the moment %+v", is.Days[len(is.Days)-1].Lines, m)
		}
		return is.Days[len(is.Days)-1].Lines
	}
	end := noon.Add(4 * time.Hour)
	if l := lines(end, Show); l.Scope != 2 || l.Proven != 1 || l.Left != 1 || l.Guessed != 2 || l.Done != 1 || l.Tickets != 2 {
		t.Errorf("the one with a size is dropped, and it says %+v", l)
	}
	if l := lines(end, Fold); l.Scope != 4 || l.Proven != 2 {
		t.Errorf("the log counts on: %+v", l)
	}
	if a, b := lines(noon.Add(90*time.Minute), Show), lines(noon.Add(90*time.Minute), Fold); a != b || a.Scope != 9 {
		t.Errorf("one has a size, so it is points: %+v and %+v", a, b)
	}
	if is := Show(nil, end); len(is.Days) != 0 {
		t.Errorf("without a ticket: %+v", is)
	}
}
