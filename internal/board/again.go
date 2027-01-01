package board

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
)

// This file is what the log and the Git repository of a project tell each other about work that is done again (docs/adr/0081).

// Worked is what the log knows of the tickets of a project, for whoever looks into its repository.
type Worked struct {
	Tickets map[int]bool  // all of them, and whether one repairs something
	Pulls   map[int][]int // the tickets of each pull request
}

// commitNames are the numbers of tickets and of pull requests in the message of a commit. Which of both one is differs from server to server.
var commitNames = regexp.MustCompile(`(?:^|[\s(\[,:/\w-])([#!])(\d{1,7})\b`)

// Named are the tickets that the message of a commit names, and whether it names a number that nobody knows yet.
func (w Worked) Named(message string) (tickets []int, unknown bool) {
	for _, m := range commitNames.FindAllStringSubmatch(message, -1) {
		n, _ := strconv.Atoi(m[2])
		if _, is := w.Tickets[n]; is && m[1] == "#" {
			tickets = append(tickets, n)
		} else if of := w.Pulls[n]; len(of) > 0 {
			tickets = append(tickets, of...)
		} else {
			unknown = true
		}
	}
	return tickets, unknown
}

// Worked is that of a project now.
func (s *Scribe) Worked(ctx context.Context, repo string) (Worked, error) {
	project := runtime.RepoAddress(repo)
	if _, err := s.events(ctx, project, s.of(project)); err != nil {
		return Worked{}, err
	}
	is, w := s.standing(project), Worked{Tickets: map[int]bool{}, Pulls: map[int][]int{}}
	for n, t := range is.tickets {
		if t.Come {
			w.Tickets[n] = t.Repairs()
		}
	}
	for _, e := range is.events {
		if n := e.Data.Pull; n > 0 && e.Ticket > 0 && !slices.Contains(w.Pulls[n], e.Ticket) {
			w.Pulls[n] = append(w.Pulls[n], e.Ticket)
		}
	}
	return w, nil
}

// Repeats is what was done again in a project, for whoever tells the one who leads and shuts a place for it.
type Repeats struct {
	Begin   time.Time     // of the sprint that runs, or of the day where a project has none
	Share   int           // of 100 tokens that were used in it, so many went into something that was done again
	Much    bool          // that is so much that whoever leads hears it
	Judged  bool          // enough tickets were finished lately to judge by it
	Dearest []ledger.Anew // the tickets of this sprint
	Again   int64         // so many tokens it was since the beginning. While it stays nothing has to be looked at again
	Proven  map[int]bool
	Aside   map[int]bool // tickets that the person has put aside, or taken away
	Used    func(from time.Time) map[int]ledger.UsedAt
}

// Repeats is that of a project now. What the first minutes of a sprint bring is no rule yet: it is measured by what the sprint before
// has used, until this one has used more.
func (s *Scribe) Repeats(ctx context.Context, repo string, now time.Time) (Repeats, error) {
	events, is, err := s.history(ctx, repo, now)
	if err != nil {
		return Repeats{}, err
	}
	r := Repeats{Again: is.OnceUntil(now).Again, Proven: map[int]bool{}, Aside: map[int]bool{}, Used: func(from time.Time) map[int]ledger.UsedAt { return is.UsedSince(events, from) }}
	for n, t := range is.Tickets {
		r.Proven[n] = t.Place() == ledger.Proven
	}
	for _, e := range events {
		if t := is.Tickets[e.Ticket]; (e.Kind == ledger.TicketDropped || e.Kind == ledger.TicketParked) && e.By.Person && (t.Gone || t.Place() == ledger.Parked) {
			r.Aside[e.Ticket] = true
		}
	}
	lately, _ := is.OnceLately(now)
	r.Judged = lately.Tickets >= s.Limits.Of(repo, limits.AgainFew)
	flow, all := ledger.Sprints(events, is, now)
	last := ledger.OnceOf(is, flow, all, now)
	if len(last) == 0 {
		return r, nil
	}
	this, used := last[len(last)-1], int64(0)
	if len(last) > 1 {
		used = last[len(last)-2].All()
	}
	used = max(used, this.All())
	r.Begin, r.Much = this.From, 100*this.Again > int64(s.Limits.Of(repo, limits.AgainTell))*used
	if share, known := this.Share(); known {
		r.Share = 100 - share
	}
	if r.Much {
		r.Dearest = is.Dearest(this.From, now)
	}
	return r, nil
}

// Traced writes down whose work the repair of a ticket changes, 0 for nobody's of the last days.
func (s *Scribe) Traced(ctx context.Context, repo string, ticket, causedBy int, commit string) error {
	project := runtime.RepoAddress(repo)
	return s.Log().Append(ctx, ledger.Event{ID: ledger.ServerID(project, "traced", ticket, commit), At: time.Now(), Project: project, Ticket: ticket, Kind: ledger.WorkTraced, From: ledger.Own,
		Data: ledger.Data{CausedBy: causedBy}})
}
