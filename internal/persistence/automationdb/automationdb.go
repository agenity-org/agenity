// Package automationdb implements persistence.AutomationRepository for SQLite and for PostgreSQL. It is
// one implementation, as memorydb is: no statement here is different between the two.
package automationdb

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/persistence"
)

// DB are the automations in one database.
type DB struct{ db *sql.DB }

var _ persistence.AutomationRepository = (*DB)(nil)

func New(db *sql.DB) *DB { return &DB{db} }

func (d *DB) Automations(ctx context.Context) (all []persistence.AutomationRow, err error) {
	rows, err := d.db.QueryContext(ctx, `SELECT id, project, body FROM automations ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("automations: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var a persistence.AutomationRow
		if err := rows.Scan(&a.ID, &a.Project, &a.Body); err != nil {
			return nil, fmt.Errorf("automations: %w", err)
		}
		all = append(all, a)
	}
	return all, rows.Err()
}

func (d *DB) Runs(ctx context.Context, q persistence.AutomationRunQuery) (all []persistence.AutomationRunRow, err error) {
	var args []any
	var where strings.Builder
	among := func(column string, values []string) {
		marks := make([]string, len(values))
		for i, v := range values {
			args = append(args, v)
			marks[i] = "$" + strconv.Itoa(len(args))
		}
		if len(marks) > 0 {
			where.WriteString(" AND " + column + " IN (" + strings.Join(marks, ", ") + ")")
		}
	}
	if q.Automation != "" {
		among("automation", []string{q.Automation})
	}
	among("cause", q.Causes)
	among("state", q.States)
	text := `SELECT id, automation, cause, state, at, body FROM automation_runs WHERE 1 = 1` + where.String() + ` ORDER BY at DESC, id DESC`
	if q.Limit > 0 {
		text += " LIMIT " + strconv.Itoa(q.Limit)
	}
	rows, err := d.db.QueryContext(ctx, text, args...)
	if err != nil {
		return nil, fmt.Errorf("runs of automations: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r persistence.AutomationRunRow
		if err := rows.Scan(&r.ID, &r.Automation, &r.Cause, &r.State, &r.At, &r.Body); err != nil {
			return nil, fmt.Errorf("runs of automations: %w", err)
		}
		r.At = r.At.UTC()
		all = append(all, r)
	}
	return all, rows.Err()
}

func (d *DB) Change(ctx context.Context, c persistence.AutomationChange) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("a change of automations: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	do := func(text string, args ...any) {
		if err == nil {
			_, err = tx.ExecContext(ctx, text, args...)
		}
	}
	for _, id := range c.Remove {
		do(`DELETE FROM automation_runs WHERE automation = $1`, id) // SQLite follows a reference only where that is switched on
		do(`DELETE FROM automations WHERE id = $1`, id)
	}
	for _, id := range c.Forget {
		do(`DELETE FROM automation_runs WHERE id = $1`, id)
	}
	for _, a := range c.Automations {
		do(`INSERT INTO automations (id, project, body) VALUES ($1, $2, $3)
			ON CONFLICT (id) DO UPDATE SET project = excluded.project, body = excluded.body`, a.ID, a.Project, string(a.Body))
	}
	for _, r := range c.Runs {
		there := 0
		if err == nil {
			err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM automations WHERE id = $1`, r.Automation).Scan(&there)
		}
		if err == nil && there == 0 {
			err = fmt.Errorf("the automation %q is gone", r.Automation)
		}
		do(`INSERT INTO automation_runs (id, automation, cause, state, at, body) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (id) DO UPDATE SET state = excluded.state, body = excluded.body`, r.ID, r.Automation, r.Cause, r.State, r.At.UTC(), string(r.Body))
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return fmt.Errorf("a change of automations: %w", err)
	}
	return nil
}
