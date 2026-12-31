package board

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Stands is what is known at this moment of the tickets of a repository, by their numbers (docs/adr/0054). No server is asked.
func (s *Scribe) Stands(ctx context.Context, repo string) map[int]ledger.Ticket {
	if s == nil || repo == "" {
		return nil
	}
	project := runtime.RepoAddress(repo)
	if _, err := s.events(ctx, project, s.of(project)); err != nil {
		return nil
	}
	return s.standing(project).tickets
}

// CanBegin are tickets of a repository on which work can begin now, the smallest numbers first, at most so many.
func (s *Scribe) CanBegin(ctx context.Context, repo string, most int) (all []int) {
	tickets := s.Stands(ctx, repo)
	for _, n := range slices.Sorted(maps.Keys(tickets)) {
		if t := tickets[n]; t.Place() == ledger.Ready && t.Waits <= 0 && !t.Own && len(all) < most {
			all = append(all, n)
		}
	}
	return all
}

// Elsewhere is another project for which a ticket waits.
type Elsewhere struct {
	Ask     string    `json:"ask"`
	Project string    `json:"project"`
	Since   time.Time `json:"since"`
}

// TitleOf is the title of a ticket as it was read last, "" when nobody has read it.
func (s *Scribe) TitleOf(repo string, number int) string {
	if s == nil || repo == "" || number == 0 {
		return ""
	}
	k := s.of(runtime.RepoAddress(repo))
	k.book.Lock()
	defer k.book.Unlock()
	return k.tickets[number].Title
}
