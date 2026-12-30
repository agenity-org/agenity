package board

import (
	"context"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

const (
	fresh    = 20 * time.Second // so long what was read counts as now
	patience = 5 * time.Second  // a page waits so long for it
)

// State is a project as the log has it. The server is asked before, when that was not done just now;
// a server that is slow does not hold up the answer for long.
func (s *Scribe) State(ctx context.Context, repo string, now time.Time) (ledger.State, error) {
	if s == nil {
		return ledger.State{}, nil
	}
	project := runtime.RepoAddress(repo)
	k := s.of(project)
	s.mu.Lock()
	due := time.Since(k.asked) > fresh
	if due {
		k.asked = time.Now()
	}
	s.mu.Unlock()
	if due {
		done := make(chan struct{})
		go func() { // it goes on when nobody waits any more
			defer close(done)
			_ = s.readNow(project)
		}()
		select {
		case <-done:
			now = later(now, time.Now().In(now.Location())) // what was learned meanwhile counts
		case <-ctx.Done():
		case <-time.After(patience):
		}
	}
	events, err := s.events(ctx, project, k)
	return ledger.Fold(events, now), err
}
