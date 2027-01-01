// Package tellingdb implements persistence.TellingRepository for SQLite and for PostgreSQL. It is one implementation, as ruledb is.
package tellingdb

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// How it stands with one.
const (
	waits   = "waits"
	arrived = "arrived"
	aside   = "aside"
)

// DB are the tellings in one database.
type DB struct{ db *sql.DB }

var _ persistence.TellingRepository = (*DB)(nil)

func New(db *sql.DB) *DB { return &DB{db} }

// Add writes who has yet to hear of an event, as a part of the step that writes the event itself.
func Add(ctx context.Context, tx *sql.Tx, event, repo string, hearers []string, now time.Time) error {
	for _, hearer := range hearers {
		if _, err := tx.ExecContext(ctx, `INSERT INTO tellings (hearer, event, repo, since, state) VALUES ($1, $2, $3, $4, $5)`,
			hearer, event, repo, now.UnixMilli(), waits); err != nil {
			return fmt.Errorf("who has yet to hear of an event: %w", err)
		}
	}
	return nil
}

func (d *DB) FirstTellings(ctx context.Context) (all []persistence.Telling, err error) {
	rows, err := d.db.QueryContext(ctx, `SELECT t.nr, t.hearer, t.since, t.tries, t.next, e.id, e.at, e.learned, e.project, e.ticket, e.kind, e.who, e.data, e.origin
		FROM tellings t JOIN ledger e ON e.id = t.event
		WHERE t.nr IN (SELECT MIN(nr) FROM tellings WHERE state = $1 GROUP BY hearer, repo) ORDER BY t.nr`, waits)
	if err != nil {
		return nil, fmt.Errorf("what is yet to be told: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var t persistence.Telling
		var since, next int64
		e := &t.Event
		if err := rows.Scan(&t.Nr, &t.Hearer, &since, &t.Tries, &next, &e.ID, &e.At, &e.Learned, &e.Project, &e.Ticket, &e.Kind, &e.Who, &e.Data, &e.Origin); err != nil {
			return nil, fmt.Errorf("what is yet to be told: %w", err)
		}
		t.Since, t.Next, e.At, e.Learned = timeOf(since), timeOf(next), e.At.UTC(), e.Learned.UTC()
		all = append(all, t)
	}
	return all, rows.Err()
}

func (d *DB) TellingArrived(ctx context.Context, nr int64, at time.Time) error {
	return d.do(ctx,
		step{`UPDATE tellings SET state = $1, ended = $2, fault = '' WHERE nr = $3`, []any{arrived, at.UnixMilli(), nr}},
		step{`DELETE FROM tellings WHERE state = $1 AND nr <> $2 AND hearer = (SELECT hearer FROM tellings WHERE nr = $2)`, []any{arrived, nr}})
}

func (d *DB) TellingWaits(ctx context.Context, nr int64, next time.Time, fault string, at time.Time) error {
	return d.do(ctx, step{`UPDATE tellings SET tries = tries + 1, next = $1, fault = $2, ended = $3 WHERE nr = $4 AND state = $5`,
		[]any{next.UnixMilli(), fault, at.UnixMilli(), nr, waits}})
}

func (d *DB) TellingAside(ctx context.Context, nr int64, fault string, at, before time.Time) error {
	return d.do(ctx,
		step{`UPDATE tellings SET state = $1, tries = tries + 1, fault = $2, ended = $3 WHERE nr = $4 AND state = $5`, []any{aside, fault, at.UnixMilli(), nr, waits}},
		step{`DELETE FROM tellings WHERE state = $1 AND ended < $2 AND hearer = (SELECT hearer FROM tellings WHERE nr = $3)`, []any{aside, before.UnixMilli(), nr}})
}

func (d *DB) TellingOver(ctx context.Context, nr int64, before time.Time) error {
	return d.do(ctx,
		step{`DELETE FROM tellings WHERE state = $1 AND since < $2 AND nr <> $3 AND hearer = (SELECT hearer FROM tellings WHERE nr = $3) AND repo = (SELECT repo FROM tellings WHERE nr = $3)`,
			[]any{waits, before.UnixMilli(), nr}},
		step{`DELETE FROM tellings WHERE state = $1 AND nr = $2`, []any{waits, nr}})
}

func (d *DB) TellAgain(ctx context.Context, hearer string, now time.Time) error {
	return d.do(ctx,
		step{`UPDATE tellings SET next = 0 WHERE hearer = $1 AND state = $2`, []any{hearer, waits}},
		step{`UPDATE tellings SET state = $1, tries = 0, next = 0, since = $2 WHERE hearer = $3 AND state = $4`, []any{waits, now.UnixMilli(), hearer, aside}})
}

func (d *DB) EndTellings(ctx context.Context, hearer, repo string, gone bool) error {
	return d.do(ctx, step{`DELETE FROM tellings WHERE hearer = $1 AND (repo = $2 OR $2 = '') AND (state <> $3 OR $4 = 1)`, []any{hearer, repo, arrived, number(gone)}})
}

func (d *DB) Told(ctx context.Context, hearer string) (t persistence.Told, err error) {
	rows, err := d.db.QueryContext(ctx, `SELECT state, COUNT(*), MAX(ended) FROM tellings WHERE hearer = $1 GROUP BY state`, hearer)
	if err != nil {
		return t, fmt.Errorf("how it stands with a hearer: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var state string
		var n int
		var ended int64
		if err := rows.Scan(&state, &n, &ended); err != nil {
			return t, fmt.Errorf("how it stands with a hearer: %w", err)
		}
		switch state {
		case arrived:
			t.Last = timeOf(ended)
		case waits:
			t.Waits = n
		case aside:
			t.Aside = n
		}
	}
	if err := rows.Err(); err != nil || t.Waits+t.Aside == 0 {
		return t, err
	}
	var at int64
	var next sql.NullInt64 // none when the last one that waited went in this moment
	err = d.db.QueryRowContext(ctx, `SELECT fault, ended FROM tellings WHERE hearer = $1 AND state <> $2 AND fault <> '' ORDER BY ended DESC, nr DESC LIMIT 1`, hearer, arrived).Scan(&t.Fault, &at)
	if err == nil && t.Waits > 0 { // the others of the same repository go after it, and have no time of their own
		err = d.db.QueryRowContext(ctx, `SELECT MIN(next) FROM tellings WHERE nr IN (SELECT MIN(nr) FROM tellings WHERE hearer = $1 AND state = $2 GROUP BY repo)`, hearer, waits).Scan(&next)
	}
	if err != nil && err != sql.ErrNoRows {
		return t, fmt.Errorf("how it stands with a hearer: %w", err)
	}
	t.FaultAt, t.Next = timeOf(at), timeOf(next.Int64)
	return t, nil
}

type step struct {
	does string
	with []any
}

func (d *DB) do(ctx context.Context, steps ...step) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("what is told: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, s := range steps {
		if _, err := tx.ExecContext(ctx, s.does, s.with...); err != nil {
			return fmt.Errorf("what is told: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("what is told: %w", err)
	}
	return nil
}

func number(is bool) int {
	if is {
		return 1
	}
	return 0
}

func timeOf(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}
