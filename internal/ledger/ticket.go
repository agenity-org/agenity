package ledger

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"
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
	case "bug", "incident", "security", "debt":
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

	Come                   bool   // the log knows that it was made; before that it counts nothing
	Shut                   bool   // it is closed at its Git server
	Named                  bool   // its text says when it is proven
	Needs                  bool   // and what it needs before the work can begin, also when that is nothing
	Started, Built, Proven bool   // Built: it is in. As long as it is not Proven, nobody has seen it work
	Handed                 bool   // its work was handed in, and nobody gave it back
	Parked, Gone           bool   // Gone: it was dropped or cut into others
	Own                    bool   // Agenity itself has put it there. It counts apart, see counts
	Mends                  int    // it repairs what this ticket had built a few days before. Then it brings no points, see counts
	Again                  bool   // it was handed in or closed before
	Proof                  string // How it was proven
	Asked                  string // who was asked to look whether it works: an agent, or Person
	AskedID                string // of that agent, "" when nobody has noted it
	Back                   int    // how often it came back: from a review, a proof, or opened again
	Once, Undid            bool   // it was proven, also when it is not now, and came back after that
	Waits                  int    // for so many things of other projects
	Walked, Failed         int    // how often somebody who did not build it looked whether it works, and how often it did not
	Lies                   string // whose label it has at the Git server: InWork, Uat, Completed or ""
	Who, Model             string // the agent that has it, or had it last
	Estimated              bool
	Tokens                 *Tokens // nil when nobody knows, and never 0 for that

	person bool      // who made it
	whoID  string    // of the agent Who, "" when nobody knows
	taken  bool      // somebody works at it now
	said   string    // Uat or Completed, by whoever built it
	offer  int       // the pull request that is open for it
	merged bool      // it is in by a pull request
	proofs time.Time // since then closing does not prove, zero while it does
}

// in says whether it is built: merged, closed or called done; or handed in where no pull request
// of it is open, because then nobody else will say so.
func (t *Ticket) in() bool {
	return !t.Gone && (t.Proven || t.merged || t.Shut || t.said == Completed || t.said == Uat && t.offer == 0)
}

// again puts it back to where nobody has built it.
func (t *Ticket) again() { t.said, t.merged, t.offer, t.Handed, t.Asked = "", false, 0, false, "" }

// Where a ticket stands, beside Parked and Proven. It is in no place before it comes and after it is gone.
const (
	Wishes   = "wishes" // nobody has said how it is proven, or how big it is
	Ready    = "ready"  // nobody has begun
	InWork   = "work"   //
	InReview = "review" // handed in
	Unproven = "built"  // it is in, and nobody has seen it work
)

// Place is where it stands (docs/adr/0035).
func (t *Ticket) Place() string {
	switch {
	case !t.Come || t.Gone:
		return ""
	case t.Parked:
		return Parked
	case t.Proven:
		return Proven
	case t.Built:
		return Unproven
	case t.Handed:
		return InReview
	case t.taken:
		return InWork
	case t.Named && t.Points > 0:
		return Ready
	}
	return Wishes
}

// OfPerson is whether a person has made it.
func (t *Ticket) OfPerson() bool { return t.person }

// Looks is who was asked to look whether it works, "" when it is not in: there is nothing to look at then.
func (t *Ticket) Looks() string {
	if t.Place() != Unproven {
		return ""
	}
	return t.Asked
}

// Tokens is what was used.
type Tokens struct {
	Calls  int64 `json:"calls"`
	In     int64 `json:"in"` // with Cached
	Cached int64 `json:"cached"`
	Out    int64 `json:"out"`
}

// Plus is both together.
func (t Tokens) Plus(more Tokens) Tokens {
	return Tokens{Calls: t.Calls + more.Calls, In: t.In + more.In, Cached: t.Cached + more.Cached, Out: t.Out + more.Out}
}

// before is the order in which things happened. A second of a Git server can have several: a
// ticket is there before anything happens to it, what is merged was offered and handed in before,
// and the server counts what it writes down.
func before(a, b *Event) int {
	place := func(e *Event) int {
		switch e.Kind {
		case TicketCreated:
			return 0
		case WorkBuilt:
			return 2
		}
		return 1
	}
	return cmp.Or(a.At.Compare(b.At), place(a)-place(b), cmp.Compare(a.Data.Nr, b.Data.Nr), strings.Compare(string(a.Kind), string(b.Kind)), strings.Compare(a.ID, b.ID))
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
	proofs := proofsBegan(all)
	for _, e := range all {
		if e.Ticket > 0 {
			t := tickets[e.Ticket]
			t.Number, t.proofs = e.Ticket, proofs
			t.apply(e)
			tickets[e.Ticket] = t
		}
	}
	return tickets
}

// proofsBegan is since when closing a ticket does not prove it, zero while it does. It is the time
// at which this was learned: until then a closed ticket was drawn as proven, and it stays that.
func proofsBegan(all []*Event) (since time.Time) {
	for _, e := range all {
		if e.Kind == ProofsBegan && (since.IsZero() || e.Learned.Before(since)) {
			since = e.Learned
		}
	}
	return since
}

// After is the ticket when these happen after all that is known of it.
func (t Ticket) After(events ...Event) Ticket {
	for i := range events {
		t.apply(&events[i])
	}
	return t
}

// apply is what an event does to its ticket. They come in the order in which they happened.
func (t *Ticket) apply(e *Event) {
	t.hears(e)
	t.Built = t.in()
}

func (t *Ticket) hears(e *Event) {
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
	case TicketReady:
		t.Named = !d.Back
	case TicketNeeds:
		t.Needs = !d.Back
	case TicketOwn:
		t.Own = true
	case WorkTraced:
		t.Mends = cmp.Or(d.CausedBy, t.Mends) // another pull request of it can touch something else
	case TicketWaits:
		if t.Waits++; d.Back {
			t.Waits -= 2
		}
	case TicketParked:
		t.Parked = !d.Back
	case TicketDropped, TicketSplit:
		t.Gone, t.Proven, t.Shut, t.Asked = true, false, e.Kind == TicketDropped, ""
	case TicketReopened:
		if t.Proven {
			t.Back++
			t.Undid = true
		}
		t.Gone, t.Proven, t.Shut, t.Proof, t.Again = false, false, false, "", true
		t.taken = t.Lies == InWork
		t.again()
	case WorkStarted: // what lay aside is taken up, and what was in is repaired
		t.Started, t.Parked, t.Lies, t.taken = true, false, InWork, true
		t.said, t.merged, t.Handed, t.Asked = "", false, false, ""
		t.has(e.By)
	case WorkHandedOver:
		t.has(By{Agent: d.To, ID: d.ToID, Model: d.ToModel})
	case WorkLaidDown:
		switch {
		case d.How == Back:
			t.again()
		case d.How != t.Lies: // another label has taken its place already
			return
		}
		t.Lies, t.said, t.taken, t.Handed = "", "", false, false
	case WorkSubmitted:
		t.Started, t.Handed, t.Again, t.taken = true, true, true, true
		t.has(e.By)
		if d.Pull != 0 {
			t.offer = d.Pull
		}
		if d.How != "" {
			t.Lies, t.said = d.How, d.How
		}
	case WorkBuilt:
		t.Started, t.merged, t.Again = true, true, true
		if d.Pull == t.offer {
			t.offer = 0
		}
	case ReviewReturned:
		t.Handed = false
		t.Back++
	case ProofAsked:
		if t.Asked, t.AskedID = d.To, d.ToID; d.How == Person {
			t.Asked = Person
		}
	case ProofPassed:
		if d.How == Closed && !t.proofs.IsZero() && !e.At.Before(t.proofs) { // whoever closes it has not seen it work
			if t.Shut = true; !t.Gone {
				t.Started, t.Again, t.Parked = true, true, false
			}
			return
		}
		t.Started, t.Proven, t.Gone, t.Again, t.Proof = true, true, false, true, d.How
		t.Shut, t.Parked, t.Asked = true, false, "" // whoever proves it closes it first
		if t.Once = true; d.How == Seen || d.How == Person {
			t.Walked++
		}
	case ProofFailed: // with Back it was proven until then, and to open it again counts the same once
		if t.Proven || !d.Back {
			t.Back++
		}
		t.Walked, t.Failed, t.Undid = t.Walked+1, t.Failed+1, t.Undid || t.Proven
		t.Again, t.Asked, t.Proven, t.Proof, t.Shut, t.Lies, t.taken = true, "", false, "", false, InWork, true
		t.again()
	case TokensUsed:
		if t.Tokens == nil {
			t.Tokens = &Tokens{}
		}
		t.Tokens = &Tokens{t.Tokens.Calls + d.Calls, t.Tokens.In + d.In, t.Tokens.Cached + d.Cached, t.Tokens.Out + d.Out}
	}
}

// has notes which agent the ticket is with, when the log knows it.
func (t *Ticket) has(by By) {
	switch {
	case by.Agent == "":
	case by.Agent != t.Who:
		t.Who, t.whoID, t.Model = by.Agent, by.ID, by.Model
	default:
		t.whoID, t.Model = cmp.Or(by.ID, t.whoID), cmp.Or(by.Model, t.Model)
	}
}

// With says whether the ticket is with this agent, whatever its name is now.
func (t *Ticket) With(by By) bool {
	return t.Who == by.Agent || t.whoID != "" && t.whoID == by.ID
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
			maps.DeleteFunc(busy, func(_ string, at int) bool { return at == e.Ticket })
			if e.Data.To != "" {
				busy[e.Data.To] = e.Ticket
			}
		case WorkSubmitted, ProofPassed, TicketDropped, TicketParked:
			maps.DeleteFunc(busy, func(_ string, at int) bool { return at == e.Ticket })
		}
	}
	return busy
}
