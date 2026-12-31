package ledger

import (
	"fmt"
	"testing"
	"time"
)

// waiting is a project with tickets that took ten hours each, and one that waited for another project meanwhile.
func waiting(t *testing.T, waits ...Event) State {
	t.Helper()
	at := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	events := []Event{{ID: "proofs", At: at, Kind: ProofsBegan}}
	for n := 1; n <= NeedDone; n++ {
		is := func(kind Kind, hours int, d Data) {
			events = append(events, Event{ID: fmt.Sprint(kind, n), Ticket: n, Kind: kind, Data: d, By: By{Agent: "lead"}, At: at.Add(time.Duration(hours) * time.Hour)})
		}
		is(TicketCreated, 0, Data{})
		is(TicketSized, 0, Data{Points: 2})
		is(WorkStarted, 1, Data{})
		is(ProofPassed, 11, Data{How: Seen})
	}
	for i, e := range waits {
		e.ID, e.Kind = fmt.Sprint("w", i), TicketWaits
		events = append(events, e)
	}
	for i := range events {
		events[i].Project, events[i].From = "git/shop", Own
		if events[i].Learned.IsZero() {
			events[i].Learned = events[i].At
		}
		if err := Check(events[i]); err != nil {
			t.Fatal(err)
		}
	}
	return Fold(events, at.Add(30*time.Hour))
}

func TestTimeThatATicketWaitedIsNoWork(t *testing.T) {
	hour := func(h int) time.Time { return time.Date(2026, 12, 20, 8+h, 0, 0, 0, time.UTC) }
	begins, ends := func(n, h int) Event { return Event{Ticket: n, At: hour(h), Data: Data{Project: "bank"}} }, func(n, h int) Event {
		return Event{Ticket: n, At: hour(h), Data: Data{Project: "bank", Back: true}}
	}
	var all []Event // each ticket waits from the third hour until the seventh
	for n := 1; n <= NeedDone; n++ {
		all = append(all, begins(n, 3), ends(n, 7))
	}
	const h = 3600
	for _, one := range []struct {
		name  string
		waits []Event
		half  int
	}{
		{"none waits", nil, 10 * h},
		{"four hours in the middle", all, 6 * h},
		{"for two projects at the same time, the hours count once", append([]Event{begins(1, 5), ends(1, 9)}, all...), 6 * h},
		{"it is proven while it waits", append([]Event{begins(1, 9)}, all...), 6 * h},
		{"before it began", []Event{begins(1, 0), ends(1, 1)}, 10 * h},
	} {
		if got := waiting(t, one.waits...); got.Days[len(got.Days)-1].Half != one.half {
			t.Errorf("%s: half took %d s, want %d", one.name, got.Days[len(got.Days)-1].Half, one.half)
		}
	}
	s := waiting(t, all...)
	for _, w := range s.Course.Ways {
		if got := w.waited.within(hour(1), hour(11)); got != 4*time.Hour {
			t.Errorf("the way of #%d waited %s", w.Number, got)
		}
	}
	if last := s.Days[len(s.Days)-1]; last.Scope != 2*NeedDone || last.Proven != 2*NeedDone {
		t.Errorf("waiting moved a line: %+v", last)
	}
}

func TestHowLongATicketHasWaited(t *testing.T) {
	at := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	is := func(id string, minutes int, back bool) Event {
		return Event{ID: id, Ticket: 3, Kind: TicketWaits, At: at.Add(time.Duration(minutes) * time.Minute), Data: Data{Project: "bank", Back: back}}
	}
	all := []Event{is("a", 0, false), is("a", 0, false), is("b", 10, false), is("a-over", 20, true), is("b-over", 30, true), is("c", 60, false)}
	if got := Waited(all, 3, at.Add(70*time.Minute)); got != 40*time.Minute {
		t.Errorf("it waited %s", got)
	}
	if got := Waited(all, 4, at.Add(time.Hour)); got != 0 {
		t.Errorf("another one waited %s", got)
	}
}
