package ledger

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"
)

func moved(m Moved) string {
	is := fmt.Sprintf("done %d, came %d, out %d, sized %d, left %+d:", m.Done, m.Came, m.Out, m.Sized, m.Left)
	for _, k := range m.Kinds {
		is += fmt.Sprintf(" %s %d/%d", k.Kind, k.Points, k.Tickets)
	}
	return is
}

// The numbers of the example, counted by hand from what moved on each day.
func TestWhatHappenedBetweenTwoDays(t *testing.T) {
	c := Fold(repairShop(t), endOf("2027-01-19")).Course
	for _, one := range []struct{ from, to, want string }{
		{"2027-01-09", "2027-01-10", "done 0, came 26, out 0, sized 0, left +26: story 21/6 test 2/1 research 2/1 text 1/1"},
		{"2027-01-10", "2027-01-13", "done 10, came 0, out 0, sized 2, left -8:"},
		{"2027-01-13", "2027-01-16", "done 15, came 7, out 2, sized 0, left -10: story 5/1 bug 2/1"},
		{"2027-01-16", "2027-01-17", "done -4, came 1, out 0, sized 0, left +5: bug 1/1"}, // what came back is done no longer
		{"2027-01-10", "2027-01-19", "done 34, came 8, out 2, sized 2, left -26: story 5/1 bug 3/2"},
		{"2027-01-19", "2027-01-19", "done 0, came 0, out 0, sized 0, left +0:"},
	} {
		if got := moved(c.Between(endOf(one.from), endOf(one.to))); got != one.want {
			t.Errorf("from %s to %s: %s\nand it is: %s", one.from, one.to, got, one.want)
		}
	}
}

// Whatever happens in whatever order: between any two moments the numbers add up to the lines of the chart, to the last
// point, and the tickets that are named are those that count.
func TestWhatHappenedAddsUp(t *testing.T) {
	for seed := range uint64(80) {
		r := rand.New(rand.NewPCG(seed, 11))
		now := noon.Add(16 * day)
		c := Show(anything(seed, 160), now).Course
		for range 40 {
			from := noon.Add(time.Duration(r.IntN(14*24)-12) * time.Hour)
			to := from.Add(time.Duration(r.IntN(9*24)) * time.Hour)
			var a, b Lines
			if i := c.At(from); i >= 0 {
				a = c.Moments[i].Lines
			}
			if i := c.At(to); i >= 0 {
				b = c.Moments[i].Lines
			}
			m := c.Between(from, to)
			came, tickets := 0, 0
			for _, k := range m.Kinds {
				came, tickets = came+k.Points, tickets+k.Tickets
			}
			if m.Done != b.Proven-a.Proven || m.Left != b.Left-a.Left || m.Came-m.Out+m.Sized != b.Scope-a.Scope || came != m.Came || tickets != m.Tickets || m.Came < 0 || m.Out < 0 {
				t.Fatalf("seed %d, from %s to %s: %+v\nfrom %+v\nto   %+v", seed, from, to, m, a, b)
			}
			back := 0 // of what was proven at first and is not any more
			for _, w := range c.Ways {
				before, was, _ := w.stood(c.At(from))
				now, is, _ := w.stood(c.At(to))
				if was {
					back += before
				}
				if was && is {
					back -= now
				}
			}
			done := 0
			for i, d := range c.Finished(from, to) {
				if done += d.Points; !d.At.After(from) || d.At.After(to) {
					t.Fatalf("seed %d: number %d was proven at %s, and that is not between %s and %s", seed, i, d.At, from, to)
				}
			}
			if done-back != m.Done {
				t.Fatalf("seed %d: %d points are finished and %d came back, and %d are done", seed, done, back, m.Done)
			}
		}
	}
}

// A ticket that is cut is the same work in pieces: nothing came in, but the pieces can be more than it was.
func TestWhatIsCutDoesNotComeIn(t *testing.T) {
	made := func(n, points int, at time.Time, cause string) []Event {
		return []Event{event(fmt.Sprint("c", n), n, TicketCreated, at, Data{Cause: cause}), event(fmt.Sprint("s", n), n, TicketSized, at, Data{Points: points})}
	}
	events := slices.Concat(made(1, 8, noon, ""), made(2, 3, noon, ""),
		made(3, 5, noon.Add(day), Split), made(4, 5, noon.Add(day), Split), []Event{event("cut", 1, TicketSplit, noon.Add(day), Data{Into: []int{3, 4}})},
		made(5, 1, noon.Add(2*day), Split), made(6, 1, noon.Add(2*day), Split), []Event{event("again", 4, TicketSplit, noon.Add(2*day), Data{Into: []int{5, 6}})})
	c := Fold(events, noon.Add(3*day)).Course
	for days, want := range map[int]string{1: "done 0, came 0, out 0, sized 2, left +2:", 2: "done 0, came 0, out 0, sized -1, left -1:"} {
		if got := moved(c.Between(noon, noon.Add(time.Duration(days)*day))); got != want {
			t.Errorf("after %d days: %s\nand it is: %s", days, got, want)
		}
	}
	// Whoever was not there before the ticket was, has never seen it whole.
	if got, want := moved(c.Between(noon.Add(-time.Hour), noon.Add(2*day))), "done 0, came 10, out 0, sized 0, left +10: story 10/4"; got != want {
		t.Errorf("from the beginning: %s\nand it is: %s", got, want)
	}
}

// The first plan is the evening of the day on which most tickets have a size, whoever asks and whenever.
func TestTheFirstPlan(t *testing.T) {
	var events []Event
	made := func(n int, at time.Time, points int) {
		events = append(events, event(fmt.Sprint("c", n), n, TicketCreated, at, Data{}))
		if points > 0 {
			events = append(events, event(fmt.Sprint("s", n), n, TicketSized, at, Data{Points: points}))
		}
	}
	sized := func(n int, at time.Time, points int) {
		events = append(events, event(fmt.Sprint("z", n), n, TicketSized, at, Data{Points: points}))
	}
	at := func(days, hours int) time.Time { return noon.Add(time.Duration(days*24+hours) * time.Hour) }
	made(1, at(0, 0), 3) // the first day: one ticket, which has a size
	for n := 2; n <= 6; n++ {
		made(n, at(1, 0), 0) // the second one: five more, and nobody knows how big they are
	}
	sized(2, at(2, 0), 5) // two of six
	sized(3, at(3, 0), 5) // three of six are not most of them
	sized(4, at(4, 0), 8) // and now they are
	events = append(events, event("p1", 1, ProofPassed, at(4, 1), Data{}))
	made(7, at(4, 3), 13) // still on the same day, so it is in the plan
	for n := 8; n <= 30; n++ {
		made(n, at(5, 0), 0) // what comes later has no size: the plan stays what it is
	}
	midnight := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	stands := FirstPlan{Is: Stands, At: midnight, Scope: 3 + 5 + 5 + 8 + 13 + 2 + 2, Left: 5 + 5 + 8 + 13 + 2 + 2, Tickets: 7, Sized: 5}
	for _, one := range []struct {
		now  time.Time
		want FirstPlan
	}{
		{at(-1, 0), FirstPlan{Is: Few, Need: NeedTickets}},
		{at(0, 5), FirstPlan{Is: Few, Need: NeedTickets, Tickets: 1, Sized: 1}},
		{at(1, 5), FirstPlan{Is: Unsized, Tickets: 6, Sized: 1}},
		{at(3, 5), FirstPlan{Is: Unsized, Tickets: 6, Sized: 3}},
		{at(4, 5), FirstPlan{Is: Today, At: midnight, Tickets: 7, Sized: 5}},
		{midnight, stands},
		{at(5, 1), stands},
		{at(300, 0), stands},
	} {
		if got := Fold(events, one.now).Course.FirstPlan(one.now); got != one.want {
			t.Errorf("at %s: %+v\nand it is %+v", one.now, got, one.want)
		}
	}
	// It ends at the midnight of the person, and what Agenity itself has put there is no part of it.
	own := append(slices.Clone(events), event("own", 7, TicketOwn, at(4, 4), Data{}))
	now := at(6, 0).In(time.FixedZone("", 4*3600))
	got := Fold(own, now).Course.FirstPlan(now)
	if got.Tickets != 6 || got.Scope != stands.Scope-13 || !got.At.Equal(midnight.Add(-4*time.Hour)) {
		t.Errorf("for somebody four hours ahead: %+v", got)
	}
	// Nobody ever sizes anything: then there is none, and it is said why.
	var none []Event
	for n := range 9 {
		none = append(none, event(fmt.Sprint("n", n), n+1, TicketCreated, noon, Data{}))
	}
	if got := Show(none, at(9, 0)).Course.FirstPlan(at(9, 0)); got != (FirstPlan{Is: Unsized, Tickets: 9}) {
		t.Errorf("without any size: %+v", got)
	}
}

// Read again later, or counted on instead of all at once, it is the same plan.
func TestTheFirstPlanStays(t *testing.T) {
	found := 0
	for name, events := range histories(t) {
		events = asLearned(events)
		var first *FirstPlan
		counting := &Counting{}
		for n := range 40 {
			now := noon.Add(time.Duration(n) * 11 * time.Hour)
			known := slices.IndexFunc(events, func(e Event) bool { return e.Learned.After(now) })
			if known < 0 {
				known = len(events)
			}
			for how, s := range map[string]State{"at once": Show(events[:known], now), "going on": counting.Show(events[:known], now)} {
				is := s.Course.FirstPlan(now)
				if s.Days != nil && s.Days[len(s.Days)-1].InTickets() {
					continue // nothing that counts has a size any more: then all of it is drawn in tickets, see Show
				}
				if first != nil && s.Course.Moments[0].Tickets > 0 && *first != is && first.Scope != 0 {
					t.Fatalf("%s, %s, after %d hours: %+v\nand it was %+v", name, how, n*11, is, *first)
				}
				if is.Is == Stands && first == nil {
					first = &is
					found++
				}
			}
		}
	}
	if found < 2 {
		t.Errorf("only %d of these histories have a first plan", found)
	}
}

// What is said of the end, and against which plan.
func TestHowAProjectEnds(t *testing.T) {
	at := func(hours int) time.Time { return noon.Add(time.Duration(hours) * time.Hour) }
	first := at(12)
	come := func(events []Event, from, many int, when time.Time) []Event {
		for n := from; n < from+many; n++ {
			events = append(events, event(fmt.Sprint("c", n), n, TicketCreated, when, Data{}), event(fmt.Sprint("s", n), n, TicketSized, when, Data{Points: 1}))
		}
		return events
	}
	for what, one := range map[string]struct {
		events []Event
		now    time.Time
		plan   Line
		want   End
	}{
		"nothing is there":      {nil, at(3), Line{}, End{Is: NoWork}},
		"all is done":           {evenly(9, time.Hour, 9), at(40), Line{}, End{Is: AllDone}},
		"it has just begun":     {evenly(90, time.Hour, 3), at(4), Line{}, End{Is: Early}},
		"nobody has a plan":     {evenly(120, time.Hour, 60), at(60), Line{}, End{Is: ADate, Likely: at(120), Safe: at(120)}},
		"it goes as planned":    {evenly(120, time.Hour, 60), at(60), Line{at(130), leastSpread}, End{Is: ADate, Likely: at(120), Safe: at(120), Plan: 2}},
		"two days after it":     {evenly(120, time.Hour, 60), at(60), Line{at(72), leastSpread}, End{Is: ADate, Likely: at(120), Safe: at(120), Plan: 2, Days: 2, Leaves: true}},
		"three days before it":  {evenly(120, time.Hour, 60), at(60), Line{at(192), leastSpread}, End{Is: ADate, Likely: at(120), Safe: at(120), Plan: 2, Days: -3, Leaves: true}},
		"it is usually so late": {evenly(120, time.Hour, 60), at(60), Line{at(72), 3 * day}, End{Is: ADate, Likely: at(120), Safe: at(120), Plan: 2, Days: 2}},
		"as much came in":       {come(evenly(120, time.Hour, 60), 121, 48, at(30)), at(60), Line{at(72), leastSpread}, End{Is: Grows}},
		"less came in":          {come(evenly(120, time.Hour, 60), 121, 47, at(30)), at(60), Line{}, End{Is: Untested}}, // the dates from before all proved wrong
		"nothing is proven":     {come(evenly(120, time.Hour, 60), 121, 48, at(80)), at(90), Line{at(72), leastSpread}, End{Is: Quiet}},
	} {
		c := Fold(one.events, one.now).Course
		got := c.EndOf(one.now, c.When(one.now), first, one.plan, 2)
		if pace := got.Pace; pace != nil && pace.Moved.Left != c.Between(first, one.now).Left {
			t.Errorf("%s: it looks at %+v", what, pace)
		}
		if got.Is == Grows && (got.Pace == nil || got.Pace.Came != 48 || got.Pace.Done != 48 || got.Pace.Hours != 48) {
			t.Errorf("%s: %+v does not say why", what, got.Pace)
		}
		got.Pace = nil
		got.Likely, got.Safe = got.Likely.UTC(), got.Safe.UTC()
		if one.want.Likely.IsZero() {
			got.Likely, got.Safe = time.Time{}, time.Time{}
		}
		if !reflect.DeepEqual(got, one.want) {
			t.Errorf("%s: %+v\nand it is %+v", what, got, one.want)
		}
	}
	// What came in on the days of the first plan is the plan, and makes no project grow.
	c := Fold(evenly(120, time.Hour, 60), at(60)).Course
	if p := c.PaceOf(at(12), at(35)); p != nil {
		t.Errorf("after 23 hours it says %+v", p)
	}
	if p := c.PaceOf(at(12), at(60)); p == nil || p.Came != 0 || p.Done != 48 {
		t.Errorf("after two days: %+v", p)
	}
}

// The first date after a plan is that of the first day on which one can be said.
func TestTheFirstDate(t *testing.T) {
	now := noon.Add(100 * time.Hour)
	c := Fold(evenly(240, time.Hour, 100), now).Course
	var want When
	var since time.Time
	for n := 0; n < 4 && want.Likely.IsZero(); n++ {
		since = noon.Add(time.Duration(12+24*n) * time.Hour)
		want = c.When(since)
	}
	if w, at := c.FirstDate(noon.Add(12*time.Hour), now); want.Likely.IsZero() || !reflect.DeepEqual(w, want) || !at.Equal(since) {
		t.Errorf("%s at %s, and it is %s at %s", w.Likely, at, want.Likely, since)
	}
	if w, at := c.FirstDate(noon.Add(12*time.Hour), noon.Add(20*time.Hour)); !w.Likely.IsZero() || !at.Equal(noon.Add(36*time.Hour)) {
		t.Errorf("after 20 hours: %s, and on it goes at %s", w.Likely, at)
	}
	// 120 more came in on the second day: the end of the first plan is that of its own work.
	now = noon.Add(160 * time.Hour)
	events := evenly(240, time.Hour, 160)
	for n := 301; n <= 420; n++ {
		events = append(events, event(fmt.Sprint("c", n), n, TicketCreated, noon.Add(30*time.Hour), Data{}), event(fmt.Sprint("s", n), n, TicketSized, noon.Add(30*time.Hour), Data{Points: 1}))
	}
	more := Fold(events, now).Course
	date, at := more.FirstDate(noon.Add(12*time.Hour), now)
	if all, own := date.Likely.Sub(noon).Hours(), more.OfFirst(noon.Add(12*time.Hour), 240-12, date, at).Ends.Sub(noon).Hours(); all < 355 || own < 238 || own > 242 {
		t.Errorf("all of it ends after %v hours, and the first plan alone after %v", all, own)
	}
	is := Line{noon, 40 * time.Hour}
	for hours, want := range map[int][2]bool{0: {false, true}, 20: {false, true}, -20: {false, true}, 21: {false, false}, 40: {false, false}, 41: {true, false}, -41: {true, false}} {
		if w := (When{Likely: noon.Add(time.Duration(hours) * time.Hour)}); is.Leaves(w) != want[0] || is.Fits(w) != want[1] {
			t.Errorf("%d hours after the plan: it leaves it %v, and it fits %v", hours, is.Leaves(w), is.Fits(w))
		}
	}
}

// What a point costs and how long the kinds took is what the other pages say, counted in another way.
func TestVelocityPriceAndTime(t *testing.T) {
	now := noon.Add(50 * time.Hour)
	c := Fold(evenly(120, time.Hour, 50), now).Course
	of := func(net ...int) (all []Sprint) {
		for i, n := range net {
			all = append(all, Sprint{From: noon.Add(time.Duration(i*4) * time.Hour), Until: noon.Add(time.Duration(i*4+4) * time.Hour), Over: true, Net: n})
		}
		return all
	}
	runs := append(of(4, 4), Sprint{From: noon.Add(48 * time.Hour), Until: noon.Add(52 * time.Hour), Promise: 9, Kept: 2, Net: 7})
	for what, one := range map[string]struct {
		flow Flow
		all  []Sprint
		plan Line
		want Velocity
	}{
		"none yet":      {Flow{Hours: 4}, nil, Line{}, Velocity{Hours: 4, Last: []int{}}},
		"two and one":   {Flow{Hours: 4}, runs, Line{}, Velocity{Hours: 4, Last: []int{4, 4}, Mean: 4}},
		"faster":        {Flow{Hours: 4}, of(2, 2, 2, 5, 5, 5), Line{}, Velocity{Hours: 4, Last: []int{2, 2, 2, 5, 5, 5}, Mean: 3.5, Trend: Faster}},
		"slower":        {Flow{Hours: 4}, of(5, 5, 5, 2, 2, 2), Line{}, Velocity{Hours: 4, Last: []int{5, 5, 5, 2, 2, 2}, Mean: 3.5, Trend: Slower}},
		"steady":        {Flow{Hours: 4}, of(4, 5, 4, 5), Line{Ends: now.Add(40 * time.Hour)}, Velocity{Hours: 4, Last: []int{4, 5, 4, 5}, Mean: 4.5, Trend: Steady, Needs: 7}},
		"days, not off": {Flow{Off: true, Hours: 4}, nil, Line{Ends: now.Add(48 * time.Hour)}, Velocity{Hours: 24, Days: true, Last: []int{12, 24}, Mean: 18, Needs: 35}},
	} {
		if got := VelocityOf(c, one.flow, one.all, now, one.plan); !reflect.DeepEqual(got, one.want) {
			t.Errorf("%s: %+v\nand it is %+v", what, got, one.want)
		}
	}
	if got := RunningOf(c, runs, now); got == nil || got.Proven != 2 || got.Of != 9 || got.Even != 5 {
		t.Errorf("half of its time is over: %+v", got)
	}
	// Ticket 47 is proven in its first hour, and 60 is still to do. What was proven before it began was no promise.
	promised := Sprint{From: noon.Add(46*time.Hour + time.Minute), Until: noon.Add(50 * time.Hour), Promised: []int{47, 60, 3}, Promise: 2}
	if got := RunningOf(c, []Sprint{promised}, now); !reflect.DeepEqual(got.Steps, []LeftAt{{promised.From, 2}, {c.Moments[c.At(noon.Add(47*time.Hour))].At, 1}}) {
		t.Errorf("what was left of the promise: %+v", got.Steps)
	}
	if RunningOf(c, of(4), now) != nil || RunningOf(c, nil, now) != nil {
		t.Error("one that is over does not run")
	}

	s := Fold(repairShop(t), endOf("2027-01-19"))
	all := 0
	for _, took := range s.Course.TookOf(endOf("2027-01-19")) {
		all += took.Tickets
	}
	many := int64(0)
	for _, name := range within {
		many += s.Took.Until(endOf("2027-01-19"))[name]
	}
	if int64(all) != many || all == 0 {
		t.Errorf("%d tickets were timed here, and %d there", all, many)
	}
	two := TookTogether(s.Course.TookOf(endOf("2027-01-19")), s.Course.TookOf(endOf("2027-01-19")))
	if one := s.Course.TookOf(endOf("2027-01-19")); len(two) != len(one) || two[0].Tickets != 2*one[0].Tickets {
		t.Errorf("two together: %+v", two)
	}

	used := func(id string, ticket int, tokens int64, on string) Event {
		return event(id, ticket, TokensUsed, noon.Add(time.Hour), Data{Activity: Build, In: tokens, Account: on})
	}
	events := append(evenly(9, time.Hour, 3), used("a", 1, 700, "one"), used("b", 2, 200, "two"), used("c", 9, 50, "one"), used("d", 0, 50, ""))
	cost := Fold(events, now).Cost
	p := PriceOf(cost, now)
	if p.Tokens != 900 || p.Points != 2 || p.One != 450 || p.Used != 1000 || !reflect.DeepEqual(p.On, map[string]int64{"one": 750, "two": 200}) {
		t.Errorf("the price: %+v", p)
	}
}

// All that a page needs of a project with 500 tickets and 50,000 events, beside folding it.
func TestThePlanOfABigProject(t *testing.T) {
	var events []Event
	r := rand.New(rand.NewPCG(3, 3))
	for n := 1; n <= 500; n++ {
		at := noon.Add(time.Duration(n/20) * day)
		events = append(events, event(fmt.Sprint("c", n), n, TicketCreated, at, Data{}), event(fmt.Sprint("s", n), n, TicketSized, at, Data{Points: 1 + r.IntN(8)}))
		for k := range 98 {
			e := event(fmt.Sprint(n, "-", k), n, []Kind{WorkStarted, WorkSubmitted, ReviewReturned}[k%3], at.Add(time.Duration(k)*time.Hour), Data{})
			if k == 97 && n < 400 {
				e.Kind = ProofPassed
			}
			events = append(events, e)
		}
	}
	now := noon.Add(26 * day)
	s := Fold(events, now)
	is := works(func() {
		first := s.Course.FirstPlan(now)
		for _, days := range []int{1, 7, 30} {
			from := now.AddDate(0, 0, -days)
			s.Course.Between(from, now)
			s.Course.Finished(from, now)
		}
		for d := range 14 {
			s.Course.Between(now.AddDate(0, 0, -d-1), now.AddDate(0, 0, -d))
		}
		s.Course.EndOf(now, When{}, first.At, Line{}, 1)
		s.Course.TookOf(now)
		VelocityOf(s.Course, Flow{Off: true}, nil, now, Line{})
	})
	t.Logf("%d events: %s", len(events), is)
	is.within(t, "to look all of it up", 5000, 8<<20, 60*time.Millisecond)
}
