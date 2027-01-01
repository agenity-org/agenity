package board

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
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
	events int       // it was counted from so many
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
	// The list of the tickets comes first, and what happened to them can take its time: until that has been read once,
	// an empty log says nothing about the project.
	waits := answers != nil && (tickets && k.asOf.IsZero() || !tickets && len(events) == 0 && !k.logged)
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
	is := Known{State: k.fold(now), events: len(k.events), Issues: slices.Collect(maps.Values(k.tickets)), AsOf: k.asOf, Said: k.said}
	slices.SortFunc(is.Issues, func(a, b Issue) int { return b.Number - a.Number })
	return is, nil
}

// End foretells when a project is done. That takes some 30 ms in a long one, so it is done once in each
// hour and after each news, and holds up nobody who writes into the log.
func (s *Scribe) End(repo string, is Known, now time.Time) ledger.When {
	if s == nil {
		return ledger.When{}
	}
	k := s.of(runtime.RepoAddress(repo))
	k.foretells.Lock()
	defer k.foretells.Unlock()
	if of := [2]int64{now.Unix() / 3600, int64(is.events)}; k.end == nil || k.endOf != of {
		end := is.Course.When(now)
		k.end, k.endOf = &end, of
	}
	return *k.end
}

// Scores are those of a project (docs/adr/0047). As with End they are made once in each hour and after each news, and a day
// that is over is made a single time.
func (s *Scribe) Scores(repo string, is Known, now time.Time) ledger.Scores {
	if s == nil {
		return ledger.Scores{}
	}
	k := s.of(runtime.RepoAddress(repo))
	k.judges.Lock()
	defer k.judges.Unlock()
	where := zoneOf(now)
	j := k.scored[where]
	if j == nil {
		if k.scored == nil || len(k.scored) >= mostZones {
			k.scored = map[string]*scored{}
		}
		j = &scored{}
		k.scored[where] = j
	}
	is.State.Few = s.Limits.Of(repo, limits.AgainFew)
	if of := (scoredOf{now.Unix() / 3600, is.events, is.Of, is.State.Few}); j.is == nil || j.of != of {
		scores := j.Judge.Scores(is.State, now)
		j.is, j.of = &scores, of
	}
	return *j.is
}

const mostZones = 8 // from which people look at one project

func zoneOf(now time.Time) string { return now.Format("-07:00 ") + now.Location().String() }

// fold counts the log, and what is new in it since the last time. Whoever calls it holds book.
func (k *kept) fold(now time.Time) ledger.State {
	now = later(now, k.newest).In(now.Location()) // somebody can have written after the asker looked at the clock
	where := zoneOf(now)
	c := k.counted[where]
	if c == nil {
		if k.counted == nil || len(k.counted) >= mostZones {
			k.counted = map[string]*ledger.Counting{}
		}
		c = &ledger.Counting{}
		k.counted[where] = c
	}
	return c.Show(k.events, now)
}
