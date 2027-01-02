package memorydb

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// held is how long one Agenity has the right to fill a store, from each time on that it looks what waits.
const held = time.Minute

func (d *DB) Fill(ctx context.Context, home, made string, anew bool) (f persistence.MemoryFilling, err error) {
	filling := func(from interface {
		QueryRowContext(context.Context, string, ...any) *sql.Row
	}) (was string, err error) {
		err = from.QueryRowContext(ctx, `SELECT h.made, h.name, h.taken, COALESCE((SELECT MAX(o.nr) FROM memory_outbox o WHERE o.home = h.home), 0)
			FROM memory_homes h WHERE h.home = $1`, home).Scan(&was, &f.Index, &f.Taken, &f.Given)
		if err == sql.ErrNoRows {
			err = nil
		}
		return was, err
	}
	// The usual case, and it holds nobody up.
	if was, err := filling(d.db); err != nil {
		return f, d.fail("Fill", err)
	} else if was == made && f.Index != "" && !anew {
		return f, nil
	}
	err = d.step(ctx, "Fill", func(tx *sql.Tx, _ change) error {
		if d.postgres { // whoever writes a source has ended before, or sees the new store after
			if _, err := tx.ExecContext(ctx, `LOCK TABLE memory_sources IN SHARE MODE`); err != nil {
				return err
			}
		}
		was, err := filling(tx)
		if err != nil || was == made && f.Index != "" && !anew {
			return err
		}
		var name [8]byte
		if _, err := rand.Read(name[:]); err != nil {
			return err
		}
		f = persistence.MemoryFilling{Index: hex.EncodeToString(name[:]), Old: f.Index}
		if _, err := tx.ExecContext(ctx, `INSERT INTO memory_homes (home, made, name) VALUES ($1, $2, $3)
			ON CONFLICT (home) DO UPDATE SET made = excluded.made, name = excluded.name, taken = 0`, home, made, f.Index); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM memory_outbox WHERE home = $1`, home); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO memory_outbox (home, project, address) SELECT $1, project, address FROM memory_sources ORDER BY id`, home)
		return err
	})
	return f, err
}

func (d *DB) Leave(ctx context.Context, home string, projects []string, stays func(project string) bool) (now []string, err error) {
	err = d.step(ctx, "Leave", func(tx *sql.Tx, _ change) error {
		q := `SELECT home FROM memory_homes WHERE home = $1`
		if d.postgres { // one at a time, and whoever writes a source has ended before, or comes after
			q += ` FOR UPDATE`
		}
		now = slices.Clone(projects)
		var is string
		if err := tx.QueryRowContext(ctx, q, home).Scan(&is); err == sql.ErrNoRows {
			return nil
		} else if err != nil {
			return err
		}
		var were []string
		err := read(ctx, tx, `SELECT project FROM memory_left WHERE home = $1`, args{home}, func(scan func(...any) error) error {
			var project string
			err := scan(&project)
			were = append(were, project)
			return err
		})
		if err != nil {
			return err
		}
		for _, project := range were {
			if slices.Contains(projects, project) {
				continue
			}
			if stays != nil && stays(project) {
				now = append(now, project)
				continue
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM memory_left WHERE home = $1 AND project = $2`, home, project); err != nil {
				return err
			}
			if err := d.allWait(ctx, tx, home, project); err != nil {
				return err
			}
		}
		for _, project := range projects {
			if slices.Contains(were, project) {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO memory_left (home, project) VALUES ($1, $2)`, home, project); err != nil {
				return err
			}
			if err := d.allWait(ctx, tx, home, project); err != nil {
				return err
			}
			were = append(were, project)
		}
		return nil
	})
	return now, err
}

// allWait notes all sources of a project for a store, each with a new number.
func (d *DB) allWait(ctx context.Context, tx *sql.Tx, home, project string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM memory_outbox WHERE home = $1 AND project = $2 AND address IN (SELECT address FROM memory_sources WHERE project = $2)`, home, project); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO memory_outbox (home, project, address) SELECT $1, project, address FROM memory_sources WHERE project = $2 ORDER BY id`, home, project)
	return err
}

func (d *DB) Forget(ctx context.Context, home string) error {
	return d.step(ctx, "Forget", func(tx *sql.Tx, _ change) error {
		for _, from := range []string{"memory_homes", "memory_outbox"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+from+` WHERE home = $1`, home); err != nil {
				return err
			}
		}
		return nil
	})
}

// waits notes that these sources changed: in the state of the project, and for each store. It comes after the sources were
// written, so that a new store is either seen here or finds them itself.
func (d *DB) waits(ctx context.Context, tx *sql.Tx, project string, addresses []string) error {
	if len(addresses) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO memory_states (project, nr) VALUES ($1, 1) ON CONFLICT (project) DO UPDATE SET nr = memory_states.nr + 1`, project); err != nil {
		return err
	}
	var homes []string
	q := `SELECT home FROM memory_homes ORDER BY home`
	if d.postgres { // Took waits until this step has ended, and this one for Took
		q += ` FOR SHARE`
	}
	err := read(ctx, tx, q, nil, func(scan func(...any) error) error {
		var home string
		err := scan(&home)
		homes = append(homes, home)
		return err
	})
	if err != nil || len(homes) == 0 {
		return err
	}
	for some := range slices.Chunk(addresses, most) {
		a := args{project} // each gets a new number, so that whoever fills a store sees that it changed once more
		if _, err := tx.ExecContext(ctx, `DELETE FROM memory_outbox WHERE project = $1 AND address IN `+d.in(&a, some), a...); err != nil {
			return err
		}
	}
	var rows [][]any
	for _, home := range homes {
		for _, address := range addresses {
			rows = append(rows, []any{home, project, address})
		}
	}
	return d.insert(ctx, tx, `INSERT INTO memory_outbox (home, project, address)`, rows, ` ON CONFLICT (home, project, address) DO NOTHING`)
}

func (d *DB) Waiting(ctx context.Context, home, by string, limit int) (some []persistence.MemoryChange, all int, err error) {
	if err := d.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM memory_outbox WHERE home = $1`, home).Scan(&all); err != nil {
		return nil, 0, d.fail("Waiting", err)
	}
	if all == 0 { // the usual case, and it writes nothing
		return nil, 0, nil
	}
	now := time.Now()
	mine, err := d.db.ExecContext(ctx, `UPDATE memory_homes SET held_by = $1, held_until = $2 WHERE home = $3 AND (held_by = $1 OR held_until < $4)`,
		by, now.Add(held).UnixMilli(), home, now.UnixMilli())
	if err != nil {
		return nil, 0, d.fail("Waiting", err)
	}
	if n, err := mine.RowsAffected(); err != nil || n == 0 { // another one fills it
		return nil, all, err
	}
	err = read(ctx, d.db, `SELECT nr, project, address FROM memory_outbox WHERE home = $1 ORDER BY nr LIMIT $2`, args{home, limit}, func(scan func(...any) error) error {
		var c persistence.MemoryChange
		err := scan(&c.Nr, &c.Project, &c.Address)
		some = append(some, c)
		return err
	})
	if err != nil {
		return nil, 0, d.fail("Waiting", err)
	}
	return some, all, nil
}

func (d *DB) Lacks(ctx context.Context, home, project string) (n int, err error) {
	err = d.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM memory_outbox WHERE home = $1 AND project = $2`, home, project).Scan(&n)
	if err != nil {
		return 0, d.fail("Lacks", err)
	}
	return n, nil
}

func (d *DB) Took(ctx context.Context, home, index string, changes []persistence.MemoryChange) error {
	if len(changes) == 0 {
		return nil
	}
	return d.step(ctx, "Took", func(tx *sql.Tx, _ change) error {
		var numbers []int64
		for _, c := range changes {
			numbers = append(numbers, c.Nr)
		}
		// It is filled anew since, or not at all any more: then this was for another one.
		is, err := tx.ExecContext(ctx, `UPDATE memory_homes SET taken = $1 WHERE home = $2 AND name = $3 AND taken < $1`, slices.Max(numbers), home, index)
		if err != nil {
			return err
		}
		if n, err := is.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			var here int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM memory_homes WHERE home = $1 AND name = $2`, home, index).Scan(&here); err != nil || here == 0 {
				return err
			}
		}
		had := map[int64]bool{}
		err = read(ctx, tx, `DELETE FROM memory_outbox WHERE home = $1 AND nr IN `+these(numbers)+` RETURNING nr`, args{home}, func(scan func(...any) error) error {
			var nr int64
			err := scan(&nr)
			had[nr] = true
			return err
		})
		if err != nil {
			return err
		}
		// One that changed meanwhile waits still under its new number. When another Agenity has brought that already, it can have been
		// before the old one came: so it is brought once more, as it is then.
		var again [][]any
		for _, c := range changes {
			if !had[c.Nr] {
				again = append(again, []any{home, c.Project, c.Address})
			}
		}
		return d.insert(ctx, tx, `INSERT INTO memory_outbox (home, project, address)`, again, ` ON CONFLICT (home, project, address) DO NOTHING`)
	})
}
