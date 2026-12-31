package ledger

import (
	"slices"
	"time"
)

// A ticket can wait for another project (docs/adr/0054). That time is no work at it: how long it took is
// counted without it, here and nowhere else.

// waited is when a ticket waited, the first time first. One that has no end goes on.
type waited []span

type span struct{ from, to time.Time }

// hears notes from when on it waits, or that it waits no more.
func (w waited) hears(waits bool, on time.Time) waited {
	open := len(w) > 0 && w[len(w)-1].to.IsZero()
	switch {
	case waits && !open:
		return append(slices.Clip(w), span{from: on})
	case !waits && open:
		w = slices.Clone(w)
		w[len(w)-1].to = on
	}
	return w
}

// within is how much of a time that was.
func (w waited) within(from, to time.Time) (all time.Duration) {
	for _, s := range w {
		end := s.to
		if end.IsZero() || end.After(to) {
			end = to
		}
		if s.from.Before(from) {
			s.from = from
		}
		all += max(0, end.Sub(s.from))
	}
	return all
}

// Waited is how long a ticket has waited for other projects until now.
func Waited(events []Event, ticket int, now time.Time) time.Duration {
	all := once(events)
	slices.SortFunc(all, before)
	var w waited
	t := Ticket{}
	for _, e := range all {
		if e.Ticket == ticket && e.Kind == TicketWaits {
			t.apply(e)
			w = w.hears(t.Waits > 0, e.At)
		}
	}
	return w.within(time.Time{}, now)
}
