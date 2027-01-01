// Package inboxdb implements persistence.InboxRepository for SQLite and for PostgreSQL. It is one implementation, as
// automationdb is: no statement here is different between the two.
package inboxdb

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/agenity-org/agenity/internal/persistence"
)

// DB is the Inbox in one database.
type DB struct{ db *sql.DB }

var _ persistence.InboxRepository = (*DB)(nil)

func New(db *sql.DB) *DB { return &DB{db} }

func (d *DB) Items(ctx context.Context) (all []persistence.InboxItemRow, err error) {
	rows, err := d.db.QueryContext(ctx, `SELECT id, person, project, kind, at, ended, body FROM inbox_items ORDER BY at, id`)
	if err != nil {
		return nil, fmt.Errorf("the Inbox: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var i persistence.InboxItemRow
		if err := rows.Scan(&i.ID, &i.Person, &i.Project, &i.Kind, &i.At, &i.Ended, &i.Body); err != nil {
			return nil, fmt.Errorf("the Inbox: %w", err)
		}
		all = append(all, i)
	}
	return all, rows.Err()
}

func (d *DB) Notes(ctx context.Context) (all []persistence.InboxNoteRow, err error) {
	rows, err := d.db.QueryContext(ctx, `SELECT what, id, at, body FROM inbox_notes ORDER BY at, id`)
	if err != nil {
		return nil, fmt.Errorf("the notes of the Inbox: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var n persistence.InboxNoteRow
		if err := rows.Scan(&n.What, &n.ID, &n.At, &n.Body); err != nil {
			return nil, fmt.Errorf("the notes of the Inbox: %w", err)
		}
		all = append(all, n)
	}
	return all, rows.Err()
}

func (d *DB) Change(ctx context.Context, c persistence.InboxChange) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("a change of the Inbox: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	do := func(text string, args ...any) {
		if err == nil {
			_, err = tx.ExecContext(ctx, text, args...)
		}
	}
	for _, id := range c.RemoveItems {
		do(`DELETE FROM inbox_items WHERE id = $1`, id)
	}
	for _, n := range c.RemoveNotes {
		do(`DELETE FROM inbox_notes WHERE what = $1 AND id = $2`, n.What, n.ID)
	}
	for _, i := range c.Items {
		do(`INSERT INTO inbox_items (id, person, project, kind, at, ended, body) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (id) DO UPDATE SET person = excluded.person, project = excluded.project, kind = excluded.kind,
				at = excluded.at, ended = excluded.ended, body = excluded.body`, i.ID, i.Person, i.Project, i.Kind, i.At, i.Ended, string(i.Body))
	}
	for _, n := range c.Notes {
		do(`INSERT INTO inbox_notes (what, id, at, body) VALUES ($1, $2, $3, $4)
			ON CONFLICT (what, id) DO UPDATE SET at = excluded.at, body = excluded.body`, n.What, n.ID, n.At, string(n.Body))
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return fmt.Errorf("a change of the Inbox: %w", err)
	}
	return nil
}
