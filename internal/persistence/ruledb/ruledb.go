// Package ruledb implements persistence.RuleRepository for SQLite and for PostgreSQL. It is one implementation, as plandb is.
package ruledb

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// DB are the rules in one database.
type DB struct{ db *sql.DB }

var _ persistence.RuleRepository = (*DB)(nil)

func New(db *sql.DB) *DB { return &DB{db} }

const columns = `area, project, rule, value, was, shipped, set_by, set_at`

func (d *DB) Rules(ctx context.Context) (all []persistence.RuleRow, err error) {
	rows, err := d.db.QueryContext(ctx, `SELECT `+columns+` FROM rules ORDER BY area, project, rule`)
	if err != nil {
		return nil, fmt.Errorf("the rules: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var one persistence.RuleRow
		var at int64
		if err := rows.Scan(&one.Area, &one.Project, &one.Key, &one.Value, &one.Was, &one.Shipped, &one.By, &at); err != nil {
			return nil, fmt.Errorf("the rules: %w", err)
		}
		one.At = time.UnixMilli(at).UTC()
		all = append(all, one)
	}
	return all, rows.Err()
}

func (d *DB) ChangeRules(ctx context.Context, set, gone []persistence.RuleRow) error {
	return d.do(ctx, func(tx *sql.Tx) error {
		for _, one := range gone {
			if _, err := tx.ExecContext(ctx, `DELETE FROM rules WHERE area = $1 AND project = $2 AND rule = $3`, one.Area, one.Project, one.Key); err != nil {
				return err
			}
		}
		for _, one := range set {
			if _, err := tx.ExecContext(ctx, `INSERT INTO rules (`+columns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
				ON CONFLICT (area, project, rule) DO UPDATE SET value = excluded.value, was = excluded.was, shipped = excluded.shipped,
					set_by = excluded.set_by, set_at = excluded.set_at`,
				one.Area, one.Project, one.Key, one.Value, one.Was, one.Shipped, one.By, one.At.UnixMilli()); err != nil {
				return err
			}
		}
		return nil
	})
}

func (d *DB) RenameRules(ctx context.Context, was, now string) error {
	return d.do(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM rules WHERE project = $1`, now); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE rules SET project = $1 WHERE project = $2`, now, was)
		return err
	})
}

func (d *DB) EndRules(ctx context.Context, project string) error {
	return d.do(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM rules WHERE project = $1 AND project <> ''`, project)
		return err
	})
}

func (d *DB) do(ctx context.Context, all func(tx *sql.Tx) error) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("the rules: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := all(tx); err != nil {
		return fmt.Errorf("the rules: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("the rules: %w", err)
	}
	return nil
}
