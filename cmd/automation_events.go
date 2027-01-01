package cmd

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
)

// projectEvents tells the automations what has happened in a project. It asks nobody: the log, the rounds and the pull
// requests are there anyway. What somebody outside has written is not in its words, only the number to look it up with.
type projectEvents struct {
	log   ledger.Log
	holds limits.Reads // by the address of the repository
	reds  func(repo string) []delivery.Round
	pulls func(project string, since time.Time) []board.NewPull
	now   func() time.Time

	mu     sync.Mutex
	first  map[string]time.Time // when it saw each of those for which nobody notes when Agenity came to know it
	looked map[string]time.Time // when it looked at a project for tickets that wait
	from   map[string]*origins
}

// origins is where the tickets and the pull requests of a project come from, as its log has it.
type origins struct {
	newest time.Time        // of what was read of it
	own    map[int]bool     // tickets that Agenity itself has put there
	made   map[int]bool     // of them those that an automation has made, of any Agenity
	pulls  map[int]*pullFor // by their numbers
}

type pullFor struct {
	tickets []int
	agent   bool // that has one of these tickets here
}

func newProjectEvents(log ledger.Log, rounds *delivery.Rounds, librarian *board.Librarian, holds limits.Reads) *projectEvents {
	reds := func(string) []delivery.Round { return nil }
	if rounds != nil {
		reds = func(repo string) []delivery.Round { return rounds.Show(repo).Rounds }
	}
	return &projectEvents{log: log, holds: holds, reds: reds, pulls: librarian.Opened, now: time.Now, first: map[string]time.Time{}, looked: map[string]time.Time{}, from: map[string]*origins{}}
}

const (
	eachLook      = 5 * time.Minute // for tickets that wait: it reads the whole log
	rememberFirst = 48 * time.Hour  // twice as long as an event can be learned late
	readTicket    = "Read it with agenity.ticket."
)

func (p *projectEvents) Since(ctx context.Context, project string, wanted []automations.Event, since time.Time) (all []automations.Happened, err error) {
	news, err := p.log.Read(ctx, project, since)
	if err != nil {
		return nil, err
	}
	from, err := p.origins(ctx, project) // after the news, so it has all of them
	if err != nil {
		return nil, err
	}
	add := func(h automations.Happened) {
		if slices.Contains(wanted, h.Event) {
			h.Made = slices.ContainsFunc(append([]int{h.Ticket}, h.From...), func(n int) bool { return from.made[n] })
			all = append(all, h)
		}
	}
	for _, e := range news {
		h := automations.Happened{Key: e.ID, At: e.At, Learned: e.Learned, Ticket: e.Ticket}
		what := func(event automations.Event, words string) {
			h.Event, h.Why = event, fmt.Sprintf("ticket #%d %s", e.Ticket, words)
			h.What, h.Look = fmt.Sprintf("Ticket #%d %s.", e.Ticket, words), readTicket
			add(h)
		}
		switch {
		case e.Kind == ledger.TicketCreated:
			if what(automations.TicketMade, "was made"); e.By.Agent == "" && !from.own[e.Ticket] {
				add(automations.Happened{Key: "issue " + e.ID, Event: automations.IssueOpened, At: e.At, Learned: e.Learned, Ticket: e.Ticket, Why: fmt.Sprintf("issue #%d was opened", e.Ticket),
					What: fmt.Sprintf("Issue #%d was opened at the Git server.", e.Ticket), Look: readTicket})
			}
		case e.Kind == ledger.WorkBuilt && !e.Data.Back:
			what(automations.TicketMerged, "was merged")
		case e.Kind == ledger.ProofPassed && e.Data.How != ledger.Closed:
			what(automations.TicketProven, "is proven")
		case e.Kind == ledger.LimitReached: // one event for each agent on the plan, and it is full once
			h.Event, h.Key, h.Why = automations.PlanFull, "plan "+e.Data.Until.UTC().Format(time.RFC3339), "a plan is nearly used up"
			if e.Data.Until.IsZero() {
				h.Key = "plan at " + e.At.UTC().Format("2006-01-02T15")
			}
			h.What = "A subscription on which agents of this project work is nearly used up."
			if !e.Data.Until.IsZero() {
				h.What += " It is fresh again at " + e.Data.Until.UTC().Format("Monday 15:04") + " UTC."
			}
			add(h)
		}
	}
	if slices.Contains(wanted, automations.RoundRed) {
		for _, r := range p.reds(project) {
			if r.State != delivery.Red || r.Onto != "" || r.Over == nil || r.Over.Before(since) { // Onto: it is not of the main branch
				continue
			}
			add(automations.Happened{Key: "round " + r.ID, Event: automations.RoundRed, At: *r.Over, Learned: *r.Over, From: r.Tickets, Why: "the checks are red on the main branch",
				What: fmt.Sprintf("The checks of the main branch are red at the commit %s, which %s has pushed. They ended in the step %q. Their first error:\n%s", r.Commit, r.Agent, r.Step, r.First)})
		}
	}
	if slices.Contains(wanted, automations.PullOpened) {
		for _, one := range p.pulls(project, p.now().Add(-rememberFirst/2)) {
			key, is := fmt.Sprintf("pull %d", one.Number), from.pulls[one.Number]
			if is == nil {
				is = &pullFor{}
			}
			if at := p.firstSeen(project + " " + key); !at.Before(since) && !one.Agent && !is.agent {
				add(automations.Happened{Key: key, Event: automations.PullOpened, At: one.Opened, Learned: at, From: is.tickets, Why: fmt.Sprintf("pull request #%d was opened", one.Number),
					What: fmt.Sprintf("Pull request #%d was opened at the Git server.", one.Number), Look: fmt.Sprintf("Read it with agenity.fetch and the ID \"change:%d\".", one.Number)})
			}
		}
	}
	if slices.Contains(wanted, automations.TicketWaits) {
		waits, err := p.waits(ctx, project)
		if err != nil {
			return nil, err
		}
		for _, h := range waits {
			add(h)
		}
	}
	return all, nil
}

// origins reads what is new in the log of a project, and says what is known now.
func (p *projectEvents) origins(ctx context.Context, project string) (*origins, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	is := p.from[project]
	if is == nil {
		is = &origins{own: map[int]bool{}, made: map[int]bool{}, pulls: map[int]*pullFor{}}
		p.from[project] = is
	}
	since := is.newest
	if !since.IsZero() {
		since = since.Add(-time.Minute) // somebody else can have added one a moment later
	}
	news, err := p.log.Read(ctx, project, since)
	for _, e := range news {
		switch {
		case e.Kind == ledger.TicketOwn:
			is.own[e.Ticket], is.made[e.Ticket] = true, is.made[e.Ticket] || e.Data.How == ledger.Automated
		case e.Kind == ledger.WorkSubmitted && e.Data.Pull > 0:
			pull := cmp.Or(is.pulls[e.Data.Pull], &pullFor{})
			if is.pulls[e.Data.Pull] = pull; !slices.Contains(pull.tickets, e.Ticket) {
				pull.tickets = append(pull.tickets, e.Ticket)
			}
			pull.agent = pull.agent || e.By.Agent != ""
		}
		if e.Learned.After(is.newest) {
			is.newest = e.Learned
		}
	}
	return is, err
}

func (p *projectEvents) firstSeen(key string) time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	maps.DeleteFunc(p.first, func(_ string, seen time.Time) bool { return now.Sub(seen) > rememberFirst })
	if p.first[key].IsZero() {
		p.first[key] = now
	}
	return p.first[key]
}

// waits are the tickets at which nothing has happened for too long. The same ticket comes again after something has
// happened at it and nothing after that.
func (p *projectEvents) waits(ctx context.Context, project string) (all []automations.Happened, err error) {
	now := p.now()
	p.mu.Lock()
	due := now.Sub(p.looked[project]) >= eachLook
	p.mu.Unlock()
	if !due {
		return nil, nil
	}
	events, err := p.log.Read(ctx, project, time.Time{})
	if err != nil {
		return nil, err
	}
	last := map[int]ledger.Event{}
	for _, e := range events {
		if e.Kind != ledger.TokensUsed && e.At.After(last[e.Ticket].At) {
			last[e.Ticket] = e
		}
	}
	tickets, still := ledger.Tickets(events), p.holds.Long(project, limits.QuietTicket)
	long := "for " + p.holds.Says(project, limits.QuietTicket)
	for _, n := range slices.Sorted(maps.Keys(tickets)) {
		is, e := tickets[n], last[n]
		place := map[string]string{ledger.Ready: "nobody has begun it", ledger.InWork: "it is in work", ledger.InReview: "it was handed in", ledger.Unproven: "it is in, and nobody has seen it work"}[is.Place()]
		at := e.At.Add(still)
		if place == "" || at.After(now) {
			continue
		}
		all = append(all, automations.Happened{Key: "waits " + e.ID, Event: automations.TicketWaits, At: at, Learned: now, Ticket: n, Why: fmt.Sprintf("nothing has happened at ticket #%d %s", n, long),
			What: fmt.Sprintf("Nothing has happened at ticket #%d %s: %s.", n, long, place), Look: readTicket})
	}
	p.mu.Lock()
	p.looked[project] = now
	p.mu.Unlock()
	return all, nil
}
