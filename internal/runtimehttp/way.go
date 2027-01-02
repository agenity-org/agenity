package runtimehttp

import (
	"context"
	"slices"

	"github.com/agenity-org/agenity/internal/board"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/steps"
)

// What goes on for a ticket at this moment, which the log does not say: it says what has happened (docs/adr/0082).

// wayNow reads it once for all cards of a repository. goes is by the ticket and the step of its way, and has are the steps
// that the project can go, whether or not a ticket has gone one.
type wayNow struct {
	goes  map[int]map[string]string
	has   map[string]bool
	round map[int]checks.Round // the newest one of each ticket
	reads *secondReads         // nil where nothing is checked
}

// How a step is, where a program of Agenity is at it. A page knows the rest from the card.
const (
	goesWaits  = "waits" // for its turn
	goesRuns   = "runs"
	goesAsks   = "asks" // the person
	goesOn     = "passed"
	goesRed    = "failed"
	goesSpared = "spared" // it does not need this step
)

func (s *Server) wayNow(ctx context.Context, repo string) wayNow {
	repo = runtime.RepoAddress(repo)
	is := wayNow{goes: map[int]map[string]string{}, has: map[string]bool{}, round: map[int]checks.Round{}}
	if s.Rounds != nil {
		shown := s.Rounds.Show(repo)
		for _, r := range shown.Rounds { // the newest first
			is.has[ledger.Checked], is.has[ledger.Safe] = true, is.has[ledger.Safe] || r.Step == ledger.Safe
			if len(r.Tickets) == 0 {
				continue
			}
			of := r.Tickets[0]
			if _, newer := is.round[of]; !newer {
				is.round[of] = r
				is.roundGoes(of, r)
			}
		}
		if is.has[ledger.Tried] = shown.Off == ""; is.has[ledger.Tried] {
			is.has[ledger.Read], is.reads = true, s.secondReads(repo)
		}
		for _, t := range shown.Tries {
			switch {
			case t.Ticket == 0:
			case t.State == checks.Waits:
				is.says(t.Ticket, ledger.Tried, goesWaits)
			case t.State == checks.Runs:
				is.says(t.Ticket, ledger.Tried, goesRuns)
			}
		}
	}
	if s.Steps != nil {
		shown := s.Steps.Show(ctx, repo)
		for _, step := range shown.Steps {
			if step.Accepted != nil && step.Undoes == "" {
				is.has[ledger.RolledOut] = true
			}
		}
		newer := map[int]bool{}
		for _, r := range slices.DeleteFunc(shown.Runs, func(r steps.Run) bool { return r.Ticket == 0 || r.Undoes != "" }) { // the newest first
			if newer[r.Ticket] {
				continue
			}
			newer[r.Ticket] = true
			switch r.State {
			case steps.Asked:
				is.says(r.Ticket, ledger.RolledOut, goesAsks)
			case steps.Waits:
				is.says(r.Ticket, ledger.RolledOut, goesWaits)
			case steps.Makes, steps.Runs:
				is.says(r.Ticket, ledger.RolledOut, goesRuns)
			case steps.Failed, steps.Stopped, steps.Unknown:
				is.says(r.Ticket, ledger.RolledOut, goesRed)
			}
		}
	}
	return is
}

// roundGoes is for the newest round of a ticket. How one ended says the log, unless it waits for a yes of the person.
func (n wayNow) roundGoes(ticket int, r checks.Round) {
	switch {
	case r.State == checks.Runs && r.Step == ledger.Safe:
		n.says(ticket, ledger.Safe, goesRuns)
	case r.State == checks.Runs:
		n.says(ticket, ledger.Checked, goesRuns)
		if slices.ContainsFunc(r.Took, func(t checks.Took) bool { return t.Step == ledger.Safe }) { // that one is over
			n.says(ticket, ledger.Safe, goesOn)
		}
	case r.State == checks.Waits:
		n.says(ticket, ledger.Checked, goesWaits)
	case r.State == checks.Red && r.Ask != nil && r.Ask.Of == "" && r.Ask.No == "":
		n.says(ticket, ledger.Checked, goesAsks)
	}
}

func (n wayNow) says(ticket int, step, is string) {
	if n.goes[ticket] == nil {
		n.goes[ticket] = map[string]string{}
	}
	if _, newer := n.goes[ticket][step]; !newer {
		n.goes[ticket][step] = is
	}
}

// at says it at the cards, and gives the steps of the project with those that it has beside them. A ticket that is out
// does not show a run that failed before.
func (n wayNow) at(before []string, cards ...*board.Card) []string {
	for _, c := range cards {
		if n.reads != nil {
			if goes := n.reads.goes(c, n.round[c.Number]); goes != "" {
				n.says(c.Number, ledger.Read, goes)
			}
		}
		if c.Now = n.goes[c.Number]; c.Now[ledger.RolledOut] == goesRed && slices.Contains(c.Passed, ledger.RolledOut) {
			delete(c.Now, ledger.RolledOut)
		}
	}
	return ledger.StepsWith(before, func(step string) bool { return n.has[step] })
}
