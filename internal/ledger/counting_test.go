package ledger

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"
)

// asLearned is a history in the order in which a log gets it, each event a single time.
func asLearned(events []Event) (all []Event) {
	for _, e := range once(events) {
		all = append(all, *e)
	}
	slices.SortStableFunc(all, func(a, b Event) int { return a.Learned.Compare(b.Learned) })
	return all
}

// histories are some as a log gets them, by their names.
func histories(t *testing.T) map[string][]Event {
	all := map[string][]Event{"the example": repairShop(t)}
	for seed := range uint64(12) {
		all[fmt.Sprint("anything ", seed)] = anything(seed, 200)
		all[fmt.Sprint("busy ", seed)] = busy(seed)
	}
	noSizes := slices.DeleteFunc(slices.Clone(all["the example"]), func(e Event) bool { return e.Kind == TicketSized && e.Ticket < 9 })
	for i := range noSizes { // the first size comes when seven tickets are there: until then it is shown in tickets
		if noSizes[i].Kind == TicketSized {
			noSizes[i].Learned = noSizes[i].Learned.Add(3 * day)
		}
	}
	all["sizes come late"] = noSizes
	for name, events := range all {
		all[name] = asLearned(events)
	}
	return all
}

// Whoever counts on when something is new has the same as whoever counts all of it again, at every step; and what
// somebody got before stays as it was, also while they read it.
func TestCountingGoesOn(t *testing.T) {
	type gave struct {
		events []Event
		until  time.Time
		is     State
	}
	in := time.FixedZone("", 4*3600)
	went, again := 0, 0
	for name, events := range histories(t) {
		r := rand.New(rand.NewPCG(uint64(len(events)), 3))
		var c Counting
		var all []gave
		var reads sync.WaitGroup
		inTickets, inPoints := false, false
		for n := 0; n < len(events); {
			n = min(n+1+r.IntN(4)*r.IntN(4), len(events))
			until := events[n-1].Learned.Add(time.Duration(r.IntN(2)*r.IntN(40)) * time.Minute).In(in)
			if n < len(events) && events[n].Learned.Before(until) {
				until = events[n-1].Learned.In(in)
			}
			shows := func(until time.Time) State {
				is := c.Show(events[:n:n], until)
				is.Of = "" // which counting it was is in no other one
				if want := Show(events[:n], until); !reflect.DeepEqual(is, want) {
					t.Fatalf("%s: after %d of %d events it is another state:\n%s\n%s", name, n, len(events), short(is), short(want))
				}
				return is
			}
			had := c.points
			is := shows(until)
			if c.points == had {
				went++
			} else {
				again++
			}
			if r.IntN(4) == 0 { // and then nothing happens for a while: a day ends, or two
				next := until.Add(50 * time.Hour)
				if n < len(events) && events[n].Learned.Before(next) {
					next = events[n].Learned.Add(-time.Nanosecond).In(in)
				}
				if next.After(until) {
					shows(next)
				}
			}
			if d := len(is.Days); d > 0 {
				inTickets, inPoints = inTickets || is.Days[d-1].InTickets(), inPoints || is.Days[d-1].Scope > 0 && !is.Days[d-1].InTickets()
			}
			all = append(all, gave{events[:n], until, is})
			reads.Go(func() { // the race detector says when the counting touches it
				if _, err := json.Marshal(is); err != nil {
					t.Error(err)
				}
				for _, way := range is.Course.Ways {
					_ = way.At(len(is.Course.Moments) / 2)
				}
				_ = is.Cost.Until(until)
			})
		}
		reads.Wait()
		for _, g := range all {
			if want := Show(g.events, g.until); !reflect.DeepEqual(g.is, want) {
				t.Fatalf("%s: what was said after %d events has changed since:\n%s\n%s", name, len(g.events), short(g.is), short(want))
			}
		}
		if name == "sizes come late" && (!inTickets || !inPoints) {
			t.Errorf("%s: it was shown in tickets %v and in points %v", name, inTickets, inPoints)
		}
	}
	if went < 5*again || again == 0 {
		t.Errorf("it went on %d times and began again %d times", went, again)
	}
}

func short(s State) string {
	text, _ := json.Marshal(s)
	return string(text[:min(len(text), 1500)])
}

// News comes every few seconds in a project with agents at work, and each open page asks then.
func TestNewsCostsWhatIsNew(t *testing.T) {
	events := asLearned(aBigProject())
	end := events[len(events)-1].Learned
	for n := range events { // a log has no events that were learned at one moment in several batches
		if n > 0 && !events[n].Learned.After(events[n-1].Learned) {
			events[n].Learned = events[n-1].Learned.Add(time.Millisecond)
			end = events[n].Learned
		}
	}
	var c Counting
	whole := works(func() { c.Show(events, end) })
	for i := range 5 {
		end = end.Add(time.Second)
		events = append(events, event(fmt.Sprint("new", i), 4990+i, TokensUsed, end, Data{Activity: Build, Out: 100}))
		news := works(func() { c.Show(events, end) })
		t.Logf("%d events: all of them %s, one more %s", len(events), whole, news)
		if news.allocs > whole.allocs/50 || news.bytes > whole.bytes/20 {
			t.Errorf("one more event costs %s, and all of them %s", news, whole)
		}
		again := works(func() { c.Show(events, end) })
		if again.allocs > 10 { // counted is what the whole program asks for, Go itself too: so the same once more, from the beginning
			var c Counting
			c.Show(events[:len(events)-1], end.Add(-time.Second))
			c.Show(events, end)
			again = works(func() { c.Show(events, end) })
		}
		if again.allocs > 10 {
			t.Errorf("nothing new costs %s", again)
		}
	}
}
