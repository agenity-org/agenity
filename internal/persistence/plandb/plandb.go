// Package plandb implements persistence.PlanRepository for SQLite and for PostgreSQL. It is one implementation, as
// automationdb is: no statement here is different between the two.
package plandb

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// DB are the plans in one database.
type DB struct{ db *sql.DB }

var _ persistence.PlanRepository = (*DB)(nil)

func New(db *sql.DB) *DB { return &DB{db} }

const columns = `project, number, state, way, drawn, scope, points_left, tickets, ends, spread, dated, asked, said, was`

func (d *DB) Plans(ctx context.Context, project string) (all []persistence.PlanRow, err error) {
	rows, err := d.db.QueryContext(ctx, `SELECT `+columns+` FROM plans WHERE project = $1 ORDER BY number`, project)
	if err != nil {
		return nil, fmt.Errorf("plans: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var p persistence.PlanRow
		var drawn, ends, spread, dated, asked, said, was int64
		if err := rows.Scan(&p.Project, &p.Number, &p.State, &p.Way, &drawn, &p.Scope, &p.Left, &p.Tickets, &ends, &spread, &dated, &asked, &said, &was); err != nil {
			return nil, fmt.Errorf("plans: %w", err)
		}
		p.Drawn, p.Ends, p.Dated, p.Asked, p.Said, p.Was = timeOf(drawn), timeOf(ends), timeOf(dated), timeOf(asked), timeOf(said), timeOf(was)
		p.Spread = time.Duration(spread) * time.Millisecond
		all = append(all, p)
	}
	return all, rows.Err()
}

func (d *DB) Draw(ctx context.Context, p persistence.PlanRow) error {
	_, err := d.db.ExecContext(ctx, `INSERT INTO plans (`+columns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (project, number) DO UPDATE SET state = excluded.state, way = excluded.way, drawn = excluded.drawn, scope = excluded.scope,
			points_left = excluded.points_left, tickets = excluded.tickets, ends = excluded.ends, spread = excluded.spread,
			dated = excluded.dated, asked = excluded.asked, said = excluded.said, was = excluded.was`,
		p.Project, p.Number, p.State, p.Way, of(p.Drawn), p.Scope, p.Left, p.Tickets, of(p.Ends), p.Spread.Milliseconds(), of(p.Dated), of(p.Asked), of(p.Said), of(p.Was))
	if err != nil {
		return fmt.Errorf("plan %d of %s: %w", p.Number, p.Project, err)
	}
	return nil
}

func of(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func timeOf(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}
