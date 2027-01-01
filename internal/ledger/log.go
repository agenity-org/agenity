package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Log is where the events stand.
type Log interface {
	// Append adds events, all of them or none. One that is there already changes nothing.
	Append(ctx context.Context, events ...Event) error
	// Read returns what was learned of a project since a time.
	Read(ctx context.Context, project string, since time.Time) ([]Event, error)
}

// Open is the log in a store.
func Open(rows persistence.LedgerRepository) Log { return book{rows} }

type book struct{ rows persistence.LedgerRepository }

func (b book) Append(ctx context.Context, events ...Event) error {
	rows, err := rowsOf(events)
	if err != nil || len(rows) == 0 {
		return err
	}
	return b.rows.Append(ctx, rows)
}

// rowsOf are the events as the store keeps them, in their order.
func rowsOf(events []Event) ([]persistence.LedgerRow, error) {
	now := time.Now()
	rows := make([]persistence.LedgerRow, 0, len(events))
	for _, e := range events {
		if e.Learned.IsZero() {
			e.Learned = now
		}
		if err := Check(e); err != nil {
			return nil, err
		}
		who, err := json.Marshal(e.By)
		if err != nil {
			return nil, err
		}
		data, err := json.Marshal(e.Data)
		if err != nil {
			return nil, err
		}
		rows = append(rows, persistence.LedgerRow{ID: e.ID, At: kept(e.At), Learned: kept(e.Learned), Project: e.Project, Ticket: e.Ticket, Kind: string(e.Kind), Who: who, Data: data, Origin: e.From})
	}
	return rows, nil
}

// kept is a time as each store gives it back.
func kept(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }

func (b book) Read(ctx context.Context, project string, since time.Time) ([]Event, error) {
	rows, err := b.rows.Read(ctx, project, since)
	if err != nil {
		return nil, err
	}
	events := make([]Event, 0, len(rows))
	for _, r := range rows {
		e := Event{ID: r.ID, At: r.At, Learned: r.Learned, Project: r.Project, Ticket: r.Ticket, Kind: Kind(r.Kind), From: r.Origin}
		if err := json.Unmarshal(r.Who, &e.By); err != nil {
			return nil, fmt.Errorf("the event %s of the log cannot be read: %w", r.ID, err)
		}
		if err := json.Unmarshal(r.Data, &e.Data); err != nil {
			return nil, fmt.Errorf("the event %s of the log cannot be read: %w", r.ID, err)
		}
		events = append(events, e)
	}
	return events, nil
}
