package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/tellingdb"
)

// LedgerRepository implements persistence.LedgerRepository against SQLite.
type LedgerRepository struct {
	db *sql.DB
}

func NewLedgerRepository(db *sql.DB) *LedgerRepository { return &LedgerRepository{db: db} }

func (r *LedgerRepository) Append(ctx context.Context, rows []persistence.LedgerRow) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite ledger Append: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	add, err := tx.PrepareContext(ctx, `INSERT INTO ledger (id, at, learned, project, ticket, kind, who, data, origin)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) ON CONFLICT (id) DO NOTHING`)
	if err != nil {
		return fmt.Errorf("sqlite ledger Append: %w", err)
	}
	defer add.Close()
	for _, e := range rows {
		// They are compared as text, so all of them are in UTC.
		is, err := add.ExecContext(ctx, e.ID, e.At.UTC(), e.Learned.UTC(), e.Project, e.Ticket, e.Kind, string(e.Who), string(e.Data), e.Origin)
		if err != nil {
			return fmt.Errorf("sqlite ledger Append %q: %w", e.ID, err)
		}
		n, err := is.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite ledger Append %q: %w", e.ID, err)
		}
		if n == 0 {
			continue // it was there already, and so was who has yet to hear of it
		}
		if err := tellingdb.Add(ctx, tx, e.ID, e.Project, e.Tells, time.Now()); err != nil {
			return fmt.Errorf("sqlite ledger Append %q: %w", e.ID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite ledger Append: %w", err)
	}
	return nil
}

func (r *LedgerRepository) Read(ctx context.Context, project string, since time.Time) ([]persistence.LedgerRow, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, at, learned, project, ticket, kind, who, data, origin
		FROM ledger WHERE project = $1 AND learned >= $2 ORDER BY learned, at, id`, project, since.UTC())
	if err != nil {
		return nil, fmt.Errorf("sqlite ledger Read: %w", err)
	}
	defer rows.Close()
	var all []persistence.LedgerRow
	for rows.Next() {
		var e persistence.LedgerRow
		if err := rows.Scan(&e.ID, &e.At, &e.Learned, &e.Project, &e.Ticket, &e.Kind, &e.Who, &e.Data, &e.Origin); err != nil {
			return nil, fmt.Errorf("sqlite ledger Read: %w", err)
		}
		e.At, e.Learned = e.At.UTC(), e.Learned.UTC()
		all = append(all, e)
	}
	return all, rows.Err()
}

var _ persistence.LedgerRepository = (*LedgerRepository)(nil)
