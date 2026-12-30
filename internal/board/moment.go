package board

import (
	"context"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Worked is at what an agent was at a moment.
type Worked struct {
	Ticket int
	Since  time.Time // it began with that one
}

// At is a project as the log knew it at a moment, now or before, and at which ticket each agent was. It
// waits for nobody: State is what asks the server.
func (s *Scribe) At(ctx context.Context, repo string, at time.Time) (ledger.State, map[string]Worked, error) {
	if s == nil {
		return ledger.State{}, nil, nil
	}
	project := runtime.RepoAddress(repo)
	events, err := s.events(ctx, project, s.of(project))
	works := map[string]Worked{}
	// Before the log was opened nobody knew anything here. Such a moment shows what the log learned of it
	// when it opened, as Fold draws those days.
	var opened time.Time
	for _, e := range events {
		if e.Kind == ledger.TicketCreated && (opened.IsZero() || e.Learned.Before(opened)) {
			opened = e.Learned
		}
	}
	known := slices.DeleteFunc(slices.Clone(events), func(e ledger.Event) bool {
		return e.At.After(at) || e.Learned.After(at) && e.Learned.After(opened)
	})
	for i := range known {
		if known[i].Learned.After(at) {
			known[i].Learned = at
		}
	}
	for name, ticket := range ledger.Busy(known) {
		w := Worked{Ticket: ticket}
		for _, e := range known {
			begins := e.Kind == ledger.WorkStarted && e.By.Agent == name || e.Kind == ledger.WorkHandedOver && e.Data.To == name
			if begins && e.Ticket == ticket && e.At.After(w.Since) {
				w.Since = e.At
			}
		}
		works[name] = w
	}
	return ledger.Fold(known, at), works, err
}
