package board

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
)

// OnCostly says who hears it, once for each ticket and step, when a ticket has used far more tokens than one of its size usually
// does (docs/adr/0070). There is one.
func (s *Scribe) OnCostly(hears func(project string, is ledger.Costly)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dear = hears
}

// weigh looks at the tickets of which tokens were counted just now, beside whoever has counted them: one look at a time in each
// project, and what comes meanwhile is in the next one.
func (s *Scribe) weigh(events []ledger.Event) {
	s.mu.Lock()
	hears := s.dear
	s.mu.Unlock()
	if hears == nil {
		return
	}
	for _, e := range events {
		if e.Kind != ledger.TokensUsed || e.Ticket < 1 {
			continue
		}
		k := s.of(e.Project)
		s.mu.Lock()
		if k.weighs == nil {
			k.weighs = map[int]bool{}
			go s.weighing(e.Project, k, hears)
		}
		k.weighs[e.Ticket] = true
		s.mu.Unlock()
	}
}

func (s *Scribe) weighing(project string, k *kept, hears func(string, ledger.Costly)) {
	for {
		s.mu.Lock()
		of := slices.Sorted(maps.Keys(k.weighs))
		if clear(k.weighs); len(of) == 0 {
			k.weighs = nil
		}
		s.mu.Unlock()
		if len(of) == 0 {
			return
		}
		if err := s.weighed(project, k, hears, of); err != nil {
			fmt.Fprintf(os.Stderr, "ledger: what the tickets of %s cost could not be looked at: %v\n", project, err)
		}
	}
}

// weighed writes a step down before anybody hears of it, so that it is said once, also after a start.
func (s *Scribe) weighed(project string, k *kept, hears func(string, ledger.Costly), of []int) error {
	ctx, end := context.WithTimeout(context.Background(), longest)
	defer end()
	if _, err := s.events(ctx, project, k); err != nil {
		return err
	}
	stands := s.standing(project)
	who := []ledger.Dear{{To: ledger.ToLead, Times: s.Limits.Of(project, limits.CostlyLead)}, {To: ledger.ToPerson, Times: s.Limits.Of(project, limits.CostlyPerson)}}
	for _, is := range ledger.CostlyOnes(stands.events, stands.tickets, who, of...) {
		var steps []ledger.Event
		for _, step := range is.Steps {
			steps = append(steps, ledger.Event{ID: ledger.ServerID(project, "costly", is.Number, step.To), At: time.Now(), Project: project, From: ledger.Own, Kind: ledger.TicketCostly,
				Data: ledger.Data{Nr: int64(is.Number), Times: step.Times, To: step.To}})
		}
		if err := s.log.Append(ctx, steps...); err != nil {
			return err
		}
		hears(project, is)
	}
	return nil
}
