package ledger

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"
)

// evenly is a project of so many tickets with 1 point, of which one is proven at every step.
func evenly(tickets int, step time.Duration, proven int) (events []Event) {
	for n := 1; n <= tickets; n++ {
		events = append(events, event(fmt.Sprint("c", n), n, TicketCreated, noon, Data{}), event(fmt.Sprint("s", n), n, TicketSized, noon, Data{Points: 1}))
	}
	for n := 1; n <= proven; n++ {
		events = append(events, event(fmt.Sprint("p", n), n, ProofPassed, noon.Add(time.Duration(n)*step), Data{}))
	}
	return events
}

// Whoever proves a point each hour and has 60 left after 60 hours needs 60 more. This can be counted by hand.
func TestTheEndOfAnEvenProject(t *testing.T) {
	now := noon.Add(60*time.Hour + 25*time.Minute)
	w := Fold(evenly(120, time.Hour, 60), now).Course.When(now)
	if end := noon.Add(120 * time.Hour); !w.Likely.Equal(end) || !w.Safe.Equal(end) || w.Of != 0 || w.No != "" {
		w.Ends = nil
		t.Errorf("%+v, and it ends at %s", w, end) // the first dates have nothing to say of others before them
	}
	// What came in ten minutes ago is counted already.
	come := evenly(120, time.Hour, 60)
	for n := 121; n <= 130; n++ {
		come = append(come, event(fmt.Sprint("c", n), n, TicketCreated, now.Add(-10*time.Minute), Data{}), event(fmt.Sprint("s", n), n, TicketSized, now.Add(-10*time.Minute), Data{Points: 1}))
	}
	if w := Fold(come, now).Course.When(now); !w.Likely.Equal(noon.Add(130 * time.Hour)) {
		t.Errorf("with 10 more the likely end is %s", w.Likely)
	}
	// Later some of the dates that were said have come due, and all of them held. What is dropped takes no time.
	now = noon.Add(120*time.Hour + 25*time.Minute)
	more := evenly(240, time.Hour, 120)
	if w := Fold(more, now).Course.When(now); !w.Likely.Equal(noon.Add(240*time.Hour)) || w.Held != w.Of || w.Of == 0 {
		w.Ends = nil
		t.Errorf("with 120 left: %+v", w)
	}
	for n := 181; n <= 240; n++ {
		more = append(more, event(fmt.Sprint("d", n), n, TicketDropped, now.Add(-time.Hour), Data{}))
	}
	if w := Fold(more, now).Course.When(now); !w.Likely.Equal(noon.Add(180 * time.Hour)) {
		t.Errorf("after 60 are dropped the likely end is %s", w.Likely)
	}
}

// What stands there instead of a date.
func TestWhyThereIsNoDate(t *testing.T) {
	hours := func(n float64) time.Time { return noon.Add(time.Duration(n * float64(time.Hour))) }
	back := evenly(30, 2*time.Hour, 12)
	for n := 1; n <= 12; n++ { // all of it comes back, and nothing is proven any more
		back = append(back, event(fmt.Sprint("b", n), n, TicketReopened, hours(25), Data{}))
	}
	for what, c := range map[string]struct {
		events []Event
		at     time.Time
		want   When
	}{
		"nothing is there":           {nil, hours(3), When{}},
		"before the first ticket":    {evenly(9, time.Hour, 9), hours(-3), When{}},
		"nothing is left":            {evenly(9, time.Hour, 9), hours(40), When{}},
		"in its first hour":          {evenly(9, time.Hour, 0), hours(0.6), When{No: Early, Day: NeedHours, Need: NeedDone}},
		"one ticket":                 {evenly(1, time.Hour, 0), hours(100), When{No: Early, Hours: 100, Need: NeedDone}},
		"it has just begun":          {evenly(90, time.Hour, 20), hours(20.5), When{No: Early, Hours: 20, Day: NeedHours, Done: 20}},
		"few are proven":             {evenly(90, 10*time.Hour, 4), hours(45), When{No: Early, Hours: 45, Done: 4, Need: NeedDone}},
		"the fifth, minutes ago":     {evenly(90, 4*time.Hour, 5), hours(20.5), When{No: Early, Hours: 20, Day: NeedHours, Done: 5}},
		"the first one, minutes ago": {evenly(90, 30*time.Hour+20*time.Minute, 1), hours(30.4), When{No: Early, Hours: 31, Done: 1, Need: NeedDone}},
		"nothing is proven any more": {evenly(90, time.Hour, 20), hours(70), When{No: Quiet, Since: hours(20)}},
		"too few dates came due":     {evenly(9000, time.Hour, 26), hours(26), When{No: Untested, Need: NeedTried}},
		"all of it came back":        {back, hours(26), When{No: Early, Hours: 26, Need: NeedDone}},
	} {
		if w := Fold(c.events, c.at).Course.When(c.at); !reflect.DeepEqual(w, c.want) {
			t.Errorf("%s: %+v, and not %+v", what, w, c.want)
		}
	}
	// One more is proven after a long rest: at once it goes on, and nobody reads that it stands still.
	rest := append(evenly(300, time.Hour, 60), event("again", 61, ProofPassed, hours(130.1), Data{}))
	if w := Fold(rest, hours(130)).Course.When(hours(130)); w.No != Quiet {
		t.Errorf("after a rest: %+v", w)
	}
	if w := Fold(rest, hours(130.2)).Course.When(hours(130.2)); w.No == Quiet || w.No == Early {
		t.Errorf("minutes after the next one is proven: %+v", w)
	}
	// All of its dates held, but at this pace it takes longer than 90 days: that is the reason, and no poor record.
	if w := Fold(evenly(2700, time.Hour, 400), hours(400)).Course.When(hours(400)); !reflect.DeepEqual(w, When{No: Uneven}) {
		t.Errorf("a long way at an even pace: %+v", w)
	}
	// It slows down more and more, so none of its dates held: it says so, and gives no other one.
	slow, at := evenly(400, time.Hour, 0), noon
	for n := 1; n <= 60; n++ {
		at = at.Add(time.Hour + time.Duration(n)*8*time.Minute)
		slow = append(slow, event(fmt.Sprint("p", n), n, ProofPassed, at, Data{}))
	}
	if w := Fold(slow, at).Course.When(at); w.No != Uneven || w.Of < NeedTried || w.Held*2 > w.Of || !w.Safe.IsZero() {
		t.Errorf("one that slows down: %+v", w)
	}
}

// Everybody sees the same date, in the whole hour, wherever they are; and what was said is what was known then.
func TestADateIsTheSameForAll(t *testing.T) {
	events := aYear(t)
	end := events[len(events)-1].At
	whole := Fold(events, end).Course
	r, dates := rand.New(rand.NewPCG(3, 9)), 0
	for range 40 {
		at := events[0].At.Add(time.Duration(r.Int64N(int64(20 * day)))).Truncate(time.Hour)
		w := whole.When(at)
		later := whole.When(at.Add(59 * time.Minute).In(time.FixedZone("", 4*3600)))
		if whole.At(at) != whole.At(at.Add(59*time.Minute)) {
			later = w // something happened meanwhile, and that may move the date
		}
		if !w.Likely.Equal(later.Likely) || !w.Safe.Equal(later.Safe) || w.No != later.No || !slices.Equal(w.Ends, later.Ends) {
			t.Errorf("%s: %+v, and in the same hour somewhere else %+v", at, w, later)
		}
		if then := Fold(events, at).Course.When(at); !reflect.DeepEqual(w, then) {
			t.Errorf("%s: it says %+v, and then it said %+v", at, w, then)
		}
		if w.No == "" && w.Of > 0 {
			dates++
			if w.Of >= fewDates && w.Held*5 < w.Of*4 {
				t.Errorf("%s: a safe date, and of the last %d only %d held", at, w.Of, w.Held)
			}
			if w.Safe.Before(w.Likely) || !w.Likely.After(at) || len(w.Ends) != courses || !slices.IsSorted(w.Ends) || w.Late < 1 {
				t.Errorf("%s: %+v", at, w)
			}
		}
	}
	if dates < 5 {
		t.Errorf("only %d of 40 moments have a date, so this says little", dates)
	}
}

// held asks at each third hour of a history for a date, and counts how often one was given and it was done by then.
func held(c Course, end time.Time, says func(time.Time) time.Time) (given, kept int) {
	for at := c.Moments[0].At.Truncate(time.Hour).Add(time.Hour); at.Before(end); at = at.Add(3 * time.Hour) {
		date := says(at)
		i := c.At(at)
		if date.IsZero() || i < 0 {
			continue
		}
		done := time.Time{}
		for _, m := range c.Moments[i:] {
			if m.Proven-c.Moments[i].Proven >= c.Moments[i].Left {
				done = m.At
				break
			}
		}
		if done.IsZero() && !date.Before(end) {
			continue // nobody knows yet
		}
		given++
		if !done.IsZero() && !done.After(date) {
			kept++
		}
	}
	return given, kept
}

// How often a safe date held in the history of a real repository. The simple ways are worse, so whoever puts one
// of them here is found out. All that was measured stands in docs/adr/0037.
func TestHowOftenASafeDateHeld(t *testing.T) {
	events := aYear(t)
	end := events[len(events)-1].At
	c := Fold(events, end).Course
	given, kept := held(c, end, func(at time.Time) time.Time { return c.When(at).Safe })
	t.Logf("%d dates, %d held: %d of 100", given, kept, 100*kept/max(1, given))
	if given < 30 || 100*kept < 75*given { // a program that does not move them comes to 70
		t.Errorf("of %d safe dates %d held", given, kept)
	}
	// The earlier dates move the safe one, and that does not make it worse.
	n, k := held(c, end, func(at time.Time) time.Time {
		w := c.When(at)
		if w.Likely.IsZero() {
			return time.Time{}
		}
		return w.At.Add(time.Duration(safe(w.Ends)) * time.Hour)
	})
	t.Logf("not moved: %d dates, %d held: %d of 100", n, k, 100*k/max(1, n))
	if k*given > kept*n {
		t.Errorf("not moved by the earlier ones it holds in %d of %d, so moving it is good for nothing", k, n)
	}
	average := func(at time.Time) time.Time { // so much for each hour until now, and so it goes on
		m := c.Moments[c.At(at)]
		if m.Done < NeedDone || m.Left == 0 {
			return time.Time{}
		}
		return at.Add(time.Duration(math.Ceil(at.Sub(c.Moments[0].At).Hours()*float64(m.Left)/float64(m.Proven))) * time.Hour)
	}
	if n, k := held(c, end, average); k*given >= kept*n {
		t.Errorf("the average holds in %d of %d, so the courses are good for nothing", k, n)
	}
}

func BenchmarkWhen(b *testing.B) {
	r, events, at := rand.New(rand.NewPCG(1, 2)), []Event(nil), noon
	for n := 1; n <= 3000; n++ {
		at = at.Add(time.Duration(r.IntN(80)) * time.Minute)
		events = append(events, event(fmt.Sprint("c", n), n, TicketCreated, at, Data{}))
		if n > 300 && n%10 != 0 {
			events = append(events, event(fmt.Sprint("p", n), n-300, ProofPassed, at, Data{}))
		}
	}
	c := Fold(events, at).Course
	for b.Loop() {
		c.When(at)
	}
}
