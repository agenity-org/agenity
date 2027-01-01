package runtime

import (
	"cmp"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/rules"
)

// Some changes are read a second time before they are merged (docs/adr/0085). Which ones, by whom, and what comes out says internal/delivery.
// Here somebody reads in a conversation of its own, as one that writes the test of another one's ticket does (test_first.go): what it has built
// itself stands in the other one. After a new push it begins one more, for what has changed since.

// helps is whether a conversation is about something at the ticket of another one: its test, or a second reading.
func (a *about) helps() bool { return a.Test || a.Reads }

func (b nextOne) helps() bool { return b.Test || b.Reads }

// LeadsReading is who leads the work of an agent, and where a person has put it beside a lead, who leads its project.
func (r *Runtime) LeadsReading(name string) string { return cmp.Or(r.LeadOf(name), r.LeadFor(name)) }

// WhoReads is who reads what another one has built: an agent of the same lead whose work that is by the rules, and that has nothing to do and no
// ticket in its hands. first comes before the others. Without one it is "", and busy says that there are others that work now. person is whether
// the rules give this to the person. Whoever leads is not named: that one hears that nobody is there.
func (r *Runtime) WhoReads(builder, repo, first string, not func(name string) bool) (name string, busy, person bool) {
	from := cmp.Or(r.LeadsReading(builder), builder) // without a lead it is one of the same project
	does, person := r.readersOf(from)
	var can []string
	r.mu.Lock()
	for _, id := range does {
		if d := r.desired[id]; d != nil && d.spec.Name != builder {
			can = append(can, d.spec.Name)
		}
	}
	r.mu.Unlock()
	can = slices.DeleteFunc(can, not) // without the lock: whoever answers that looks at the agents too
	names, busy := r.freeOf(from, repo, true, func(o *desired) bool { return !slices.Contains(can, o.spec.Name) })
	if slices.Contains(names, first) {
		return first, false, person
	} else if len(names) > 0 {
		return names[0], false, person
	}
	return "", busy, person
}

// readersOf are the IDs of those in the project of an agent whose work it is to read a second time, and whether it is the person's.
func (r *Runtime) readersOf(name string) (ids []string, person bool) {
	is, _ := r.Standing(name)
	ids = r.Rules().Of(is.Team, r.Crew(is.Team), rules.ReadAgain).Doers()
	return ids, slices.Contains(ids, rules.Person)
}

// MayRead says whether an agent that nobody has asked can read what another one has built: it has the same lead, or is that one, works in that
// repository, and it is its work by the rules. started is whether its lead has started it after since, and it is there for nothing else: then it
// is at this ticket from now on.
func (r *Runtime) MayRead(name, builder string, t Ticket, since time.Time) (may, started bool) {
	lead := r.LeadsReading(builder)
	does, _ := r.readersOf(cmp.Or(lead, builder))
	r.mu.Lock()
	d := r.wantedLocked(name)
	r.mu.Unlock()
	if d == nil || lead == "" || name != lead && r.LeadsReading(name) != lead || !slices.Contains(does, d.id) || r.repoOf(d) != t.Repo {
		return false, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	a := &d.about
	if started = name != lead && d.spec.startedBy != "" && d.created.After(since) && len(d.tickets) == 0 && len(a.Next) == 0; started && a.Ticket == (Ticket{}) {
		a.takes(t)
		a.Reads, d.promise.Gave = true, "" // Agenity looks at it itself, and nobody waits for its last words
		_ = r.saveLocked(d)
	}
	return true, started
}

// Reads lets an agent read a second time, in a new conversation. One that a person works with, and that has had no ticket yet, goes on in its own:
// then anew is false, and somebody has to tell it. may is false when it can do neither.
func (r *Runtime) Reads(name string, t Ticket) (anew, may bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil {
		return false, false
	}
	a := &d.about
	if a.Reads && a.Ticket == t && !a.In || slices.ContainsFunc(a.Next, func(b nextOne) bool { return b.Ticket == t && b.Reads }) {
		return true, true
	}
	does, only := r.beginsLocked(d)
	if !does || a.Ticket == t && !a.Reads || a.waitsFor(t) {
		return false, false
	}
	if anew = !only || a.Ticket != (Ticket{}); anew {
		a.Next = append([]nextOne{{Ticket: t, Reads: true}}, a.Next...)
	} else {
		a.takes(t)
		a.Reads = true
	}
	_ = r.saveLocked(d)
	r.wakeShifts()
	return anew, true
}

// HowReads says of an agent that reads whether it still does, or can, and whether its turn is over. One that came by itself and has something else
// in its hands as well reads as long as it runs.
func (r *Runtime) HowReads(name string, t Ticket) (works, over bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil || d.stopped || d.state == stateFailed || d.state == stateOff || r.quietLockedWhy(d) != "" {
		return false, false
	}
	a := &d.about
	if slices.ContainsFunc(a.Next, func(b nextOne) bool { return b.Ticket == t && b.Reads }) || r.isDueLocked(d, time.Now()) {
		return true, false
	}
	return true, a.Turns > 0 && r.hasNothingToDoLocked(d, time.Now())
}

// EndsRead lets an agent go on with what comes after the reading. One that its lead has started for that alone ends, unless it has got something
// else since, a person talks with it, or something of it is in no commit.
func (r *Runtime) EndsRead(name string, t Ticket, started bool) {
	r.mu.Lock()
	d := r.wantedLocked(name)
	if d == nil {
		r.mu.Unlock()
		return
	}
	a := &d.about
	a.In = a.In || a.Reads && a.Ticket == t
	a.Next = slices.DeleteFunc(slices.Clone(a.Next), func(b nextOne) bool { return b.Ticket == t && b.Reads })
	ends := started && d.spec.startedBy != "" && len(d.tickets) == 0 && len(a.Next) == 0 && !r.talksWithPersonLocked(d, time.Now())
	_ = r.saveLocked(d)
	r.wakeShifts()
	r.mu.Unlock()
	if ends {
		_ = r.RemoveNow(itDoes, name, false)
	}
}

// ReadsNow is whether the conversation of an agent is about reading a ticket a second time.
func (r *Runtime) ReadsNow(name string, t Ticket) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	return d != nil && d.about.Reads && !d.about.In && d.about.Ticket == t
}

// WasRead notes what came out of it. by is the name of an agent, "" for the person.
func (r *Runtime) WasRead(repo string, ticket int, by, commit string, passed bool, how string) {
	e := ledger.Event{Project: repo, Ticket: ticket, By: ledger.By{Person: true}, Kind: ledger.ReviewPassed, Data: ledger.Data{How: how}}
	if by != "" {
		e.By = r.By(by)
	}
	if !passed {
		e.Kind = ledger.ReviewReturned
	}
	if ledger.IsCommit(commit) {
		e.Data.Commit = commit
	}
	_ = r.logs(e)
}
