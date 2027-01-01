package ledger

import (
	"slices"
	"time"
)

// Release is a commit that has gone out to those who use the project (docs/adr/0082).
type Release struct {
	How    string // ByStep or ByTag
	Run    string // of the step, or the name of the tag
	Commit string
	Ticket int // for which somebody has asked for it, 0 for none
	At     time.Time
}

// Event is what the log gets of it. The same release stands there once, however often somebody tells it.
func (r Release) Event(project string, tickets []int) Event {
	e := Event{ID: ServerID(project, DeployDone, r.How, r.Run), Project: project, Kind: DeployDone, At: r.At, From: Own, Data: Data{How: r.How, Commit: r.Commit, Tickets: tickets}}
	if aName.MatchString(r.Run) { // it is one word, as a version is, and nothing that somebody has written
		e.Data.Run = r.Run
	}
	return e
}

// Before is the last release that went out in the same way, with false when there is none.
func (r Release) Before(events []Event) (last Event, there bool) {
	for i := range events {
		if e := &events[i]; e.Kind == DeployDone && e.Data.How == r.How && (!there || !e.At.Before(last.At)) {
			last, there = *e, true
		}
	}
	return last, there
}

// Named are the numbers that the messages of some commits name: each as "#7", and those of Pulls as "!7", where a server
// counts them apart.
type Named struct{ Tickets, Pulls []int }

// GoesOut are the tickets that are in the main branch and go out with a release whose commits name these numbers. A number
// that is no ticket is that of its pull request.
func (r Release) GoesOut(events []Event, tickets map[int]Ticket, named Named) []int {
	of := map[int][]int{}
	for i := range events {
		if e := &events[i]; e.Ticket > 0 && e.Data.Pull > 0 && !slices.Contains(of[e.Data.Pull], e.Ticket) {
			of[e.Data.Pull] = append(of[e.Data.Pull], e.Ticket)
		}
	}
	out := []int{}
	add := func(numbers ...int) {
		for _, n := range numbers {
			if t := tickets[n]; t.merged && !t.Gone && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	add(r.Ticket)
	for _, n := range named.Tickets {
		if tickets[n].Come {
			add(n)
		} else {
			add(of[n]...)
		}
	}
	for _, n := range named.Pulls {
		add(of[n]...)
	}
	slices.Sort(out)
	return out
}

// OutWith is the last release that has a ticket, false when it is not out, or not any more.
func OutWith(events []Event, ticket int) (is Event, out bool) {
	for i := range events {
		e := &events[i]
		if (e.Kind == DeployDone || e.Kind == DeployRestored) && !e.At.Before(is.At) && slices.Contains(e.Data.Tickets, ticket) {
			is, out = *e, e.Kind == DeployDone
		}
	}
	return is, out
}

// IsCommit says whether the log takes this as the name of a commit.
func IsCommit(s string) bool { return aCommit.MatchString(s) }
