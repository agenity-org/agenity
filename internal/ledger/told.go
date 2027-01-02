package ledger

import (
	"context"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Told are the kinds that a connected service can hear (docs/adr/0086): what somebody did, or what became of it. What is only counted,
// measured or worked out afterwards, such as tokens and the cause of a repair, is none.
func Told() (all []string) {
	for k := range kinds {
		switch k {
		case TicketOwn, TokensUsed, TicketCostly, FilesRead, BoxUsed, Measured, ScoresRuled, WorkTraced:
		default:
			all = append(all, string(k))
		}
	}
	slices.Sort(all)
	return all
}

// Hearers says who has yet to hear of an event of a kind, by the names under which the store keeps them.
type Hearers func(kind Kind) []string

// Telling is the log in a store, which notes in the same step who has yet to hear of a new event: either both are written or none
// (transactional outbox). news is called after that, and it must not wait. What happened longer ago than keeps is told to nobody: a
// project that comes here brings its whole past along.
func Telling(rows persistence.LedgerRepository, hear Hearers, keeps func() time.Duration, news func()) Log {
	return telling{book{rows}, hear, keeps, news}
}

type telling struct {
	book
	hear  Hearers
	keeps func() time.Duration
	news  func()
}

func (t telling) Append(ctx context.Context, events ...Event) error {
	rows, err := rowsOf(events)
	if err != nil || len(rows) == 0 {
		return err
	}
	some, oldest := false, time.Now().Add(-t.keeps())
	for i, e := range events {
		if e.At.After(oldest) {
			rows[i].Tells = t.hear(e.Kind)
			some = some || len(rows[i].Tells) > 0
		}
	}
	if err := t.rows.Append(ctx, rows); err != nil {
		return err
	}
	if some {
		t.news()
	}
	return nil
}
