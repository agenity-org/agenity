package runtime

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	mutual "github.com/agenity-org/agenity/internal/asks"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
)

// What the projects want of each other (docs/adr/0054). internal/asks says what happens next, internal/runtimehttp/asks.go
// does it, and here is what both have to know about the agents.

// Asks is the list of it.
func (r *Runtime) Asks() *mutual.List { return r.asks }

// AsksNews wakes whoever tells the leads: an ask is another one now, or somebody has ended a turn and can hear something.
func (r *Runtime) AsksNews() <-chan struct{} { return r.asksNews }

// AsksMoved says so.
func (r *Runtime) AsksMoved() {
	select {
	case r.asksNews <- struct{}{}:
	default: // it is awake already
	}
}

// inProjects are the agents of each project that can speak for it, the one that does so first. The caller holds mu.
func (r *Runtime) inProjectsLocked() map[string][]*desired {
	in := map[string][]*desired{}
	for _, d := range r.desired {
		is, _ := r.standingLocked(d.spec.Name)
		if is.Team == "" || is.Role == RoleShepherd || d.spec.itself || d.spec.trial != "" || d.spec.seat != nil || d.led != "" || d.took != nil && r.desired[d.took.From] != nil {
			continue
		}
		in[is.Team] = append(in[is.Team], d)
	}
	rank := func(d *desired) int {
		is, _ := r.standingLocked(d.spec.Name)
		return map[bool]int{true: 8}[r.whoMakesTicketsLocked(d) != nil] + map[bool]int{false: 4}[is.Leads()] + map[bool]int{false: 2}[makesTickets(is)] + map[bool]int{true: 1}[d.stopped || is.Off]
	}
	for _, all := range in {
		slices.SortFunc(all, func(a, b *desired) int {
			return cmp.Or(rank(a)-rank(b), strings.Compare(a.spec.Name, b.spec.Name))
		})
	}
	return in
}

// ProjectNames are the projects in which there are agents, also when none of them runs.
func (r *Runtime) ProjectNames() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Sorted(maps.Keys(r.inProjectsLocked()))
}

// SpeaksFor is who speaks for a project at this moment, and whether it can hear something.
func (r *Runtime) SpeaksFor(project string) mutual.Lead {
	r.mu.Lock()
	defer r.mu.Unlock()
	all := r.inProjectsLocked()[project]
	if len(all) == 0 {
		return mutual.Lead{Why: "nobody leads it now"}
	}
	d := all[0]
	lead := mutual.Lead{ID: d.id, Name: d.spec.Name, Why: r.whyItCannotLocked(d)}
	lead.Can = lead.Why == "" && r.sessions[r.byName[d.spec.Name]] != nil
	lead.Idle = d.work.Turn.IsZero() && len(d.work.Unread) == 0
	return lead
}

// whyItCannotLocked says in words why an agent does nothing now, "" when it can. The caller holds mu.
func (r *Runtime) whyItCannotLocked(d *desired) string {
	no := r.usedUpLocked(d)
	switch {
	case d.stopped, d.state == stateOff:
		return "its lead is stopped"
	case d.paused:
		return "its lead is paused"
	case r.itsPauseLocked(d) != nil:
		return "the project is paused"
	case d.halt != nil:
		return whyHalted(d.halt)
	case no != nil:
		return "its lead gets no answer of its model now, because the money is used up"
	case d.rests != nil, r.spentLocked(d) != nil:
		return "its lead rests until its subscription is fresh again"
	case d.state != stateRuns:
		return "its lead is starting"
	}
	return ""
}

// RepoOf is the repository of a project, "" when it has none.
func (r *Runtime) RepoOf(project string) string {
	is, _ := r.Standing(r.SpeaksFor(project).Name)
	return r.TicketRepo(is)
}

// LogsAsks lets the log know which tickets wait for another project, and which do so no more. The list is what it is written
// from, so what could not be written is written the next time, and nothing twice.
func (r *Runtime) LogsAsks() {
	if !r.keepsLog() {
		return
	}
	for _, a := range r.asks.All(func(a mutual.Ask) bool { return a.Ticket > 0 && (a.Logged == 0 || a.Logged == 1 && !a.Open()) }) {
		repo := RepoAddress(a.Repo)
		says := func(back bool) ledger.Event {
			at := a.At
			if back {
				at = a.Ended
			}
			return ledger.Event{ID: ledger.ServerID(repo, "ask", a.ID, a.At.UnixNano(), back), Project: repo, Ticket: a.Ticket, Kind: ledger.TicketWaits, By: ledger.By{Agent: Itself}, At: at, Data: ledger.Data{Project: a.To, Back: back}}
		}
		events, logged := []ledger.Event{says(false)}, 1
		if !a.Open() {
			events, logged = append(events, says(true)), 2
		}
		if r.logs(events...) == nil {
			r.asks.Change(a.ID, func(a *mutual.Ask) { a.Logged = logged })
		}
	}
}

// AskMoved ends the questions to the person about asks of which something came after all.
func (r *Runtime) AskMoved(moved func(ask string) (why string)) {
	why := ""
	for _, q := range r.forYou.Waiting(foryou.Question) {
		if q.Ask == "" {
			continue
		}
		if why = moved(q.Ask); why != "" {
			r.endsAll(foryou.Found, why, func(i foryou.Item) bool { return i.ID == q.ID })
		}
	}
}
