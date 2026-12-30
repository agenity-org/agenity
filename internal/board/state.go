package board

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

const (
	fresh    = 20 * time.Second // so long what was read counts as now
	patience = 5 * time.Second  // a page waits so long for a project of which nothing is known yet
)

// Known is a project as this Agenity knows it at this moment.
type Known struct {
	ledger.State
	Issues []Issue   // its tickets, the newest first, without their text
	AsOf   time.Time // when its Git server showed them last, zero when it has not since Agenity began
	Said   string    // why it could not be read the last time
}

// Known says what is known of a project, at once: nobody waits for its Git server, unless nothing is
// known yet. tickets says that the asker cannot do without Issues, which are not in the log. When the
// last answer of the server is old it is asked again meanwhile, and what is new comes with OnNews.
func (s *Scribe) Known(ctx context.Context, repo string, tickets bool, now time.Time) (Known, error) {
	if s == nil {
		return Known{}, nil
	}
	project := runtime.RepoAddress(repo)
	k := s.of(project)
	s.mu.Lock()
	if time.Since(k.asked) > fresh {
		done := make(chan struct{})
		k.asked, k.answers = time.Now(), done
		go func() { // it goes on when nobody waits any more
			defer close(done)
			_ = s.readNow(project)
		}()
	}
	answers := k.answers
	s.mu.Unlock()
	events, err := s.events(ctx, project, k)
	if err != nil {
		return Known{}, err
	}
	k.book.Lock()
	waits := answers != nil && k.asOf.IsZero() && (tickets || len(events) == 0)
	k.book.Unlock()
	if waits {
		select {
		case <-answers:
			now = later(now, time.Now().In(now.Location())) // what was learned meanwhile counts
		case <-ctx.Done():
		case <-time.After(patience):
		}
		if events, err = s.events(ctx, project, k); err != nil {
			return Known{}, err
		}
	}
	k.book.Lock()
	defer k.book.Unlock()
	is := Known{State: k.fold(events, now), Issues: slices.Collect(maps.Values(k.tickets)), AsOf: k.asOf, Said: k.said}
	slices.SortFunc(is.Issues, func(a, b Issue) int { return b.Number - a.Number })
	return is, nil
}

// fold counts the events, unless that was done for this day already. Whoever calls it holds book.
func (k *kept) fold(events []ledger.Event, now time.Time) ledger.State {
	if k.folded == nil || k.of != len(events) || len(k.folded) > 8 {
		k.of, k.folded = len(events), map[string]ledger.State{}
	}
	day := fmt.Sprint(now.Format(time.DateOnly), now.Location())
	is, there := k.folded[day]
	if !there {
		is = ledger.Fold(events, now)
		k.folded[day] = is
	}
	return is
}
