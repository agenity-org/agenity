// Package sourcesdb implements persistence.SourceRepository. Both databases understand every statement in it, so it is one
// implementation, as memorydb is.
package sourcesdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// DB has the connections in one database.
type DB struct {
	db   *sql.DB
	wipe string // what empties the log of the database, "" when it does so itself
}

var _ persistence.SourceRepository = (*DB)(nil)

func New(db *sql.DB, wipe string) *DB { return &DB{db, wipe} }

// atOnce is how many rows one statement takes.
const atOnce = 100

func fail(what string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("sources %s: %w", what, err)
}

// step does all of something or nothing.
func (d *DB) step(ctx context.Context, what string, do func(*sql.Tx) error) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fail(what, err)
	}
	defer tx.Rollback() //nolint:errcheck // after Commit it says that there is none
	if err := do(tx); err != nil {
		return fail(what, err)
	}
	return fail(what, tx.Commit())
}

func (d *DB) Registration(ctx context.Context, kind string) (body string, err error) {
	err = d.db.QueryRowContext(ctx, `SELECT body FROM source_registrations WHERE kind = $1`, kind).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return body, fail("Registration", err)
}

func (d *DB) SetRegistration(ctx context.Context, kind, body string) error {
	_, err := d.db.ExecContext(ctx, `INSERT INTO source_registrations (kind, body) VALUES ($1, $2) ON CONFLICT (kind) DO UPDATE SET body = excluded.body`, kind, body)
	return fail("SetRegistration", err)
}

func (d *DB) Connections(ctx context.Context) (all []persistence.SourceConnection, err error) {
	rows, err := d.db.QueryContext(ctx, `SELECT id, since, body FROM source_connections ORDER BY since, id`)
	if err != nil {
		return nil, fail("Connections", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c persistence.SourceConnection
		var since int64
		if err := rows.Scan(&c.ID, &since, &c.Body); err != nil {
			return nil, fail("Connections", err)
		}
		c.Since = time.UnixMilli(since).UTC()
		all = append(all, c)
	}
	return all, fail("Connections", rows.Err())
}

func (d *DB) RemoveConnection(ctx context.Context, id string, places []string) error {
	return d.step(ctx, "RemoveConnection", func(tx *sql.Tx) error {
		for _, p := range places {
			if _, err := tx.ExecContext(ctx, `DELETE FROM source_items WHERE place = $1`, p); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM source_connections WHERE id = $1`, id)
		return err
	})
}

func (d *DB) Wipe(ctx context.Context) error {
	if d.wipe == "" {
		return nil
	}
	var busy, pages, done int
	err := d.db.QueryRowContext(ctx, d.wipe).Scan(&busy, &pages, &done)
	if err == nil && busy != 0 {
		err = errors.New("somebody else reads in the database now, so its log stays until later")
	}
	return fail("Wipe", err)
}

func (d *DB) Take(ctx context.Context, c persistence.SourceConnection, changes ...persistence.SourceChange) error {
	return d.step(ctx, "Take", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO source_connections (id, since, body) VALUES ($1, $2, $3) ON CONFLICT (id) DO UPDATE SET body = excluded.body`,
			c.ID, c.Since.UnixMilli(), c.Body); err != nil {
			return err
		}
		for _, change := range changes {
			if change.All {
				if _, err := tx.ExecContext(ctx, `DELETE FROM source_items WHERE place = $1`, change.Place); err != nil {
					return err
				}
			}
			for some := range slices.Chunk(change.Gone, atOnce) {
				values := []any{change.Place}
				for _, id := range some {
					values = append(values, id)
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM source_items WHERE place = $1 AND item IN (`+marks(2, len(some))+`)`, values...); err != nil {
					return err
				}
			}
			for some := range slices.Chunk(change.Put, atOnce) {
				if err := put(ctx, tx, change.Place, some); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

const columns = "place, item, drive, parent, name, url, sum, learned, size, changed, folder"

func put(ctx context.Context, tx *sql.Tx, place string, items []persistence.SourceItem) error {
	var rows []string
	var values []any
	for _, i := range items {
		folder := 0
		if i.Folder {
			folder = 1
		}
		rows = append(rows, "("+marks(len(values)+1, 11)+")")
		values = append(values, place, i.ID, i.Drive, i.Parent, i.Name, i.URL, i.Sum, i.Learned, i.Size, i.Changed.UnixMilli(), folder)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO source_items (`+columns+`) VALUES `+strings.Join(rows, ", ")+
		` ON CONFLICT (place, item) DO UPDATE SET drive = excluded.drive, parent = excluded.parent, name = excluded.name, url = excluded.url,
		 sum = excluded.sum, learned = excluded.learned, size = excluded.size, changed = excluded.changed, folder = excluded.folder`, values...)
	return err
}

// marks are n of them from the first on.
func marks(first, n int) string {
	all := make([]string, n)
	for i := range all {
		all[i] = "$" + strconv.Itoa(first+i)
	}
	return strings.Join(all, ", ")
}

func (d *DB) Items(ctx context.Context, place string) ([]persistence.SourceItem, error) {
	return d.items(ctx, "Items", `WHERE place = $1 ORDER BY item`, place)
}

func (d *DB) Unread(ctx context.Context, place, after string, limit int) ([]persistence.SourceItem, error) {
	return d.items(ctx, "Unread", `WHERE place = $1 AND item > $2 AND folder = 0 AND learned <> sum ORDER BY item LIMIT $3`, place, after, limit)
}

func (d *DB) items(ctx context.Context, what, where string, values ...any) (all []persistence.SourceItem, err error) {
	rows, err := d.db.QueryContext(ctx, `SELECT `+columns+` FROM source_items `+where, values...)
	if err != nil {
		return nil, fail(what, err)
	}
	defer rows.Close()
	for rows.Next() {
		var i persistence.SourceItem
		var place string
		var changed, folder int64
		if err := rows.Scan(&place, &i.ID, &i.Drive, &i.Parent, &i.Name, &i.URL, &i.Sum, &i.Learned, &i.Size, &changed, &folder); err != nil {
			return nil, fail(what, err)
		}
		i.Changed, i.Folder = time.UnixMilli(changed).UTC(), folder == 1
		all = append(all, i)
	}
	return all, fail(what, rows.Err())
}

func (d *DB) Learned(ctx context.Context, place, item, sum string) error {
	_, err := d.db.ExecContext(ctx, `UPDATE source_items SET learned = $1 WHERE place = $2 AND item = $3`, sum, place, item)
	return fail("Learned", err)
}

func (d *DB) Holders(ctx context.Context, drive, item string) (all []string, err error) {
	rows, err := d.db.QueryContext(ctx, `SELECT place FROM source_items WHERE item = $1 AND drive = $2 AND folder = 0 ORDER BY place`, item, drive)
	if err != nil {
		return nil, fail("Holders", err)
	}
	defer rows.Close()
	for rows.Next() {
		var place string
		if err := rows.Scan(&place); err != nil {
			return nil, fail("Holders", err)
		}
		all = append(all, place)
	}
	return all, fail("Holders", rows.Err())
}

func (d *DB) Found(ctx context.Context, drive string, items ...string) (all []persistence.SourceItem, err error) {
	for some := range slices.Chunk(items, atOnce) {
		values := []any{drive}
		for _, id := range some {
			values = append(values, id)
		}
		more, err := d.items(ctx, "Found", `WHERE drive = $1 AND folder = 0 AND item IN (`+marks(2, len(some))+`) ORDER BY item, place`, values...)
		if err != nil {
			return nil, err
		}
		all = append(all, more...)
	}
	return all, nil
}

func (d *DB) Count(ctx context.Context, place string) (files, unread int, err error) {
	err = d.db.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(CASE WHEN learned <> sum THEN 1 ELSE 0 END), 0) FROM source_items WHERE place = $1 AND folder = 0`, place).Scan(&files, &unread)
	return files, unread, fail("Count", err)
}
