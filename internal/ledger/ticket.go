package ledger

import (
	"cmp"
	"slices"
	"strings"
)

// Where a ticket comes from.
const (
	Plan  = "plan"  // the work was cut into it
	Found = "found" // a fault that somebody has found
	Wish  = "wish"  // a person wanted it
	Split = "split" // a bigger one was cut
)

// The four colours of what is proven: "18 points, of which 4 new" is the sentence that matters.
const (
	New    = "new"
	Keep   = "keep"
	Repair = "repair"
	Learn  = "learn"
)

// Colour is what a type of ticket is good for, "" when there is no such type. A ticket without
// a type is a story.
func Colour(kind string) string {
	switch kind {
	case "", "story":
		return New
	case "task", "chore", "test", "document", "pipeline", "deployment":
		return Keep
	case "bug", "incident", "debt":
		return Repair
	case "spike", "review":
		return Learn
	}
	return ""
}

// Ticket is what the log knows of one. What each event does to it stands in apply, and how it
// counts in counts: nowhere else (docs/adr/0032).
type Ticket struct {
	Number int
	Type   string // "" counts as a story
	Cause  string // as its first event says it; see origin
	Points int    // how big it is, 0 while nobody has sized it
	Label  int    // the size that stands at the Git server; it can be one that does not count, see apply
	Guess  int    // how big it counts until then

	Come                   bool // the log knows that it was made; before that it counts nothing
	Shut                   bool // it is closed at its Git server
	Started, Built, Proven bool
	Parked, Gone           bool // Gone: it was dropped or cut into others
	Again                  bool // it was handed in or closed before
	Proof                  string
	Estimated              bool
	Tokens                 *Tokens // nil when nobody knows, and never 0 for that

	person bool // who made it
}

// Tokens is what was used.
type Tokens struct {
	Calls, In, Cached, Out int64 // In is with Cached
}

// before is the order in which things happened. A second of a Git server can have several: a
// ticket is there before anything happens to it, and the server counts what it writes down.
func before(a, b *Event) int {
	first := func(e *Event) int {
		if e.Kind == TicketCreated {
			return 0
		}
		return 1
	}
	return cmp.Or(a.At.Compare(b.At), first(a)-first(b), cmp.Compare(a.Data.Nr, b.Data.Nr), strings.Compare(string(a.Kind), string(b.Kind)), strings.Compare(a.ID, b.ID))
}

// once is each event a single time. Of one that is there twice the one counts that was learned first.
func once(events []Event) []*Event {
	at, all := make(map[string]int, len(events)), make([]*Event, 0, len(events))
	for i := range events {
		e := &events[i]
		n, there := at[e.ID]
		switch {
		case !there:
			at[e.ID] = len(all)
			all = append(all, e)
		case cmp.Or(e.Learned.Compare(all[n].Learned), before(e, all[n])) < 0:
			all[n] = e
		}
	}
	return all
}

// Tickets is what the events of one project say of its tickets, by their numbers.
func Tickets(events []Event) map[int]Ticket {
	all, tickets := once(events), map[int]Ticket{}
	slices.SortFunc(all, before)
	for _, e := range all {
		if e.Ticket > 0 {
			t := tickets[e.Ticket]
			t.Number = e.Ticket
			t.apply(e)
			tickets[e.Ticket] = t
		}
	}
	return tickets
}

// apply is what an event does to its ticket. They come in the order in which they happened.
func (t *Ticket) apply(e *Event) {
	d := &e.Data
	t.Estimated = t.Estimated || d.Estimated
	switch e.Kind {
	case TicketCreated:
		t.Come, t.person, t.Cause = true, e.By.Person, d.Cause
		if d.Type != "" {
			t.Type = d.Type
		}
	case TicketTyped:
		if d.Type != "" || d.WasType == t.Type { // else another one has taken its place already
			t.Type = d.Type
		}
	case TicketSized:
		if d.Points == 0 && d.Was != 0 && d.Was != t.Label { // the same
			return
		}
		t.Label = d.Points
		// Once the work has begun an agent changes the size only when what was asked for is another
		// thing. That it was more than somebody thought shows beside the size and not in it. What a
		// person says counts always.
		if t.Points == 0 || !t.Started || e.By.Agent == "" || d.Why == Asked {
			t.Points = d.Points
		}
	case TicketParked:
		t.Parked = !d.Back
	case TicketDropped, TicketSplit:
		t.Gone, t.Proven, t.Built, t.Shut = true, false, false, e.Kind == TicketDropped
	case TicketReopened:
		t.Gone, t.Proven, t.Built, t.Shut, t.Proof, t.Again = false, false, false, false, "", true
	case WorkStarted: // what lay aside is taken up
		t.Started, t.Parked = true, false
	case WorkSubmitted:
		t.Started, t.Again = true, true
	case WorkBuilt:
		t.Started, t.Built, t.Again = true, true, true
	case ProofPassed:
		t.Started, t.Built, t.Proven, t.Gone, t.Again, t.Proof = true, true, true, false, true, d.How
		t.Shut, t.Parked = t.Shut || d.How == Closed, false
	case ProofFailed: // one that was proven comes back when it is opened again
		t.Built, t.Again = t.Proven, true
	case TokensUsed:
		if t.Tokens == nil {
			t.Tokens = &Tokens{}
		}
		t.Tokens = &Tokens{t.Tokens.Calls + d.Calls, t.Tokens.In + d.In, t.Tokens.Cached + d.Cached, t.Tokens.Out + d.Out}
	}
}

// Busy says at which ticket each agent works, by its name.
func Busy(events []Event) map[string]int {
	all, busy := once(events), map[string]int{}
	slices.SortFunc(all, before)
	for _, e := range all {
		switch {
		case e.Ticket == 0:
			continue
		case e.Kind == WorkStarted && e.By.Agent != "":
			busy[e.By.Agent] = e.Ticket
		}
		switch e.Kind {
		case WorkHandedOver:
			if busy[e.By.Agent] == e.Ticket {
				delete(busy, e.By.Agent)
			}
			if e.Data.To != "" {
				busy[e.Data.To] = e.Ticket
			}
		case WorkSubmitted, ProofPassed, TicketDropped, TicketParked:
			for name, at := range busy {
				if at == e.Ticket {
					delete(busy, name)
				}
			}
		}
	}
	return busy
}
