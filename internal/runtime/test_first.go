package runtime

import (
	"cmp"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/rules"
)

// The test of a ticket is written before the ticket is built, by somebody else (docs/adr/0072). Which ticket that is, who writes it and whether
// it is there says internal/delivery. Here the one that builds it waits for that, and the one that writes it does so in a conversation of its
// own, as an agent does with each of its tickets (anew.go). The wait ends by itself: it is a lease, and the row says until when.

// held is whether a ticket waits for its test.
func (b nextOne) held(now time.Time) bool { return b.Until.After(now) }

// sorts lets what waits for a test come after everything else. What comes back then is the order in which they were given.
func (a *about) sorts(now time.Time) {
	after := func(b nextOne) int {
		if b.held(now) {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(a.Next, func(b, c nextOne) int { return cmp.Compare(after(b), after(c)) })
}

// waitsForTest is whether an agent waits for the test of its ticket.
func (r *Runtime) waitsForTest(name string, t Ticket) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	return d != nil && slices.ContainsFunc(d.about.Next, func(b nextOne) bool { return b.Ticket == t && !b.Test && b.held(time.Now()) })
}

// TestIsThere lets an agent begin with its ticket, whose test is written, or comes no more. It is false when the agent has begun already.
func (r *Runtime) TestIsThere(name string, t Ticket) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil {
		return false
	}
	a := &d.about
	i := slices.IndexFunc(a.Next, func(b nextOne) bool { return b.Ticket == t && !b.Test })
	if i < 0 {
		return false
	}
	a.Next = slices.Clone(a.Next)
	a.Next[i].Until = time.Time{}
	a.sorts(time.Now())
	_ = r.saveLocked(d)
	r.wakeShifts()
	return true
}

// WhoTests is who writes the test of a ticket that an agent builds: a helper of the same lead, first one whose work
// that is by the rules and then the oldest, that has nothing to do and no ticket in
// its hands but those that wait for a test themselves. Without one it is "", and busy says that there are others that work now. not are those
// that were asked before.
func (r *Runtime) WhoTests(builder string, t Ticket, not []string) (name string, busy bool) {
	lead := r.LeadOf(builder)
	names, busy := r.freeOf(lead, t.Repo, false, func(o *desired) bool { return o.spec.Name == builder || slices.Contains(not, o.spec.Name) })
	if len(names) == 0 {
		return "", busy
	}
	is, _ := r.Standing(lead)
	return r.DoersFirst(is.Team, rules.TestFirst, names)[0], false
}

// freeOf are the agents of a lead in a repository that have nothing to do and no ticket in their hands but those that wait for a test, the oldest
// first, without those that not names. busy says that there are others that work now. Those that a person works with count when persons is set.
func (r *Runtime) freeOf(lead, repo string, persons bool, not func(o *desired) bool) (names []string, busy bool) {
	now := time.Now()
	var idle []*desired
	r.mu.Lock()
	if d := r.wantedLocked(lead); d != nil {
		for _, o := range r.agentsOfLocked(d) {
			does, only := r.beginsLocked(o)
			if !does || only && !persons || !o.hearsOfLocked() || o.stopped || o.state == stateFailed || o.state == stateOff || not(o) {
				continue
			}
			free := r.hasNothingToDoLocked(o, now) && !r.talksWithPersonLocked(o, now) && !r.isDueLocked(o, now) && !o.begunLocked()
			if a := &o.about; free && (a.In || a.Ticket == Ticket{}) {
				idle = append(idle, o)
			} else if r.quietLockedWhy(o) == "" {
				busy = true
			}
		}
	}
	r.mu.Unlock()
	for _, d := range idle {
		if at, err := r.whichRepo(d); err == nil && at == repo {
			names = append(names, d.spec.Name)
		}
	}
	return names, busy
}

// WritesTest lets an agent write the test of a ticket in a new conversation, before its own next ticket. It is false when it cannot begin one.
func (r *Runtime) WritesTest(name string, t Ticket) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil {
		return false
	}
	a := &d.about
	if a.Test && a.Ticket == t || slices.ContainsFunc(a.Next, func(b nextOne) bool { return b.Ticket == t && b.Test }) {
		return true
	}
	if does, only := r.beginsLocked(d); !does || only || a.Ticket == t || a.waitsFor(t) {
		return false
	}
	a.Next = append([]nextOne{{Ticket: t, Test: true}}, a.Next...)
	_ = r.saveLocked(d)
	r.wakeShifts()
	return true
}

// HowTest says of an agent that writes a test whether it still does, or can, and whether its turn is over.
func (r *Runtime) HowTest(name string, t Ticket) (works, over bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil || d.stopped || d.state == stateFailed || d.state == stateOff || r.quietLockedWhy(d) != "" {
		return false, false
	}
	a := &d.about
	at := a.Test && a.Ticket == t && !a.In
	works = at || slices.ContainsFunc(a.Next, func(b nextOne) bool { return b.Ticket == t && b.Test })
	return works, at && a.Turns > 0 && r.hasNothingToDoLocked(d, time.Now())
}

// EndsTest lets an agent go on with what comes after the test that it has written, or writes no more.
func (r *Runtime) EndsTest(name string, t Ticket) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil {
		return
	}
	a := &d.about
	a.In = a.In || a.Test && a.Ticket == t
	a.Next = slices.DeleteFunc(slices.Clone(a.Next), func(b nextOne) bool { return b.Ticket == t && b.Test })
	_ = r.saveLocked(d)
	r.wakeShifts()
}
