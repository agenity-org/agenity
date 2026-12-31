// Package memorydb implements persistence.MemoryRepository for SQLite and for PostgreSQL.
//
// It is one implementation and not two as for the other repositories, because the answers have to be
// the same in both, down to their order. Only the index of the words is each one's own, see match.
package memorydb

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/persistence"
)

// DB is the index in one database.
type DB struct {
	db       *sql.DB
	postgres bool
}

var _ persistence.MemoryRepository = (*DB)(nil)

func SQLite(db *sql.DB) *DB   { return &DB{db: db} }
func Postgres(db *sql.DB) *DB { return &DB{db: db, postgres: true} }

// most is how many words go to the database in one statement.
const most = 500

// setMark begins the word by which the index knows the set of a passage. No text has it: the sign is
// of an area of Unicode that has no letters, and the words of a text come without it.
const setMark = '\ue000'

func setWord(id int64) string { return string(setMark) + strconv.FormatInt(id, 10) }

func (d *DB) fail(what string, err error) error {
	return fmt.Errorf("memory %s: %w", what, err)
}

// args collects the values of a statement.
type args []any

func (a *args) add(v any) string {
	*a = append(*a, v)
	return "$" + strconv.Itoa(len(*a))
}

// in is a list of names for IN. An empty one finds nothing. The driver of SQLite compares each "$n" of
// a statement with all its values, so a long list goes there as one value.
func (d *DB) in(a *args, list []string) string {
	switch {
	case len(list) == 0:
		return "(NULL)"
	case !d.postgres && len(list) > 8:
		all, _ := json.Marshal(list)
		return "(SELECT value FROM json_each(" + a.add(string(all)) + "))"
	}
	marks := make([]string, len(list))
	for i, v := range list {
		marks[i] = a.add(v)
	}
	return "(" + strings.Join(marks, ", ") + ")"
}

// these is a list of IDs for IN. An empty one is no SQL: it fails and does not find all.
func these(ids []int64) string {
	all := make([]string, len(ids))
	for i, id := range ids {
		all[i] = strconv.FormatInt(id, 10)
	}
	return "(" + strings.Join(all, ", ") + ")"
}

// read runs a question for each row of its answer.
func read(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, q string, a args, row func(scan func(...any) error) error) error {
	rows, err := db.QueryContext(ctx, q, a...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := row(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (d *DB) Sets(ctx context.Context, project string) (sets []persistence.MemorySet, err error) {
	err = read(ctx, d.db, `SELECT id, who, passages, size FROM memory_readers WHERE project = $1 ORDER BY id`, args{project}, func(scan func(...any) error) error {
		var s persistence.MemorySet
		err := scan(&s.ID, &s.Who, &s.Passages, &s.Size)
		sets = append(sets, s)
		return err
	})
	if err != nil {
		return nil, d.fail("Sets", err)
	}
	return sets, nil
}

// change is what a step does to the statistics of the sets.
type change struct {
	words map[int64]map[string]int
	sets  map[int64][2]int // passages, words
}

func (c change) passage(set int64, terms string, size, by int) {
	n := c.sets[set]
	c.sets[set] = [2]int{n[0] + by, n[1] + by*size}
	if c.words[set] == nil {
		c.words[set] = map[string]int{}
	}
	once := map[string]bool{}
	for word := range strings.FieldsSeq(terms) {
		if !once[word] && !strings.HasPrefix(word, string(setMark)) {
			once[word] = true
			c.words[set][word] += by
		}
	}
}

func (d *DB) Put(ctx context.Context, project string, sources []persistence.MemorySource) error {
	return d.step(ctx, "Put", func(tx *sql.Tx, c change) error {
		var passages, relations [][]any
		sets, twice := map[string]int64{}, map[string]bool{}
		for _, s := range sources {
			if twice[s.Address] {
				return fmt.Errorf("%s stands twice in one step", s.Address)
			}
			twice[s.Address] = true
			set, known := sets[s.Readers]
			if !known {
				if s.Readers == "" {
					return fmt.Errorf("%s has no readers", s.Address)
				}
				err := tx.QueryRowContext(ctx, `INSERT INTO memory_readers (project, who) VALUES ($1, $2)
					ON CONFLICT (project, who) DO UPDATE SET who = excluded.who RETURNING id`, project, s.Readers).Scan(&set)
				if err != nil {
					return err
				}
				sets[s.Readers] = set
			}
			if _, err := d.empty(ctx, tx, c, project, s.Address); err != nil {
				return err
			}
			var id int64
			err := tx.QueryRowContext(ctx, `INSERT INTO memory_sources (project, address, readers, kind, title, link, version, sum, language, changed, learned)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
				ON CONFLICT (project, address) DO UPDATE SET readers = excluded.readers, kind = excluded.kind, title = excluded.title, link = excluded.link,
					version = excluded.version, sum = excluded.sum, language = excluded.language, changed = excluded.changed, learned = excluded.learned
				RETURNING id`, project, s.Address, set, s.Kind, s.Title, s.Link, s.Version, s.Sum, s.Language, kept(s.Changed), kept(s.Learned)).Scan(&id)
			if err != nil {
				return err
			}
			if len(s.Reading) > 0 {
				if _, err := tx.ExecContext(ctx, `INSERT INTO memory_readings (source, reading) VALUES ($1, $2)`, id, s.Reading); err != nil {
					return err
				}
			}
			for nr, p := range s.Passages {
				c.passage(set, p.Terms, p.Size, 1)
				passages = append(passages, []any{id, set, nr, p.Place, p.Head, p.Body, strings.TrimSpace(setWord(set) + " " + p.Terms), p.Size})
			}
			for _, r := range s.Relations {
				relations = append(relations, []any{id, set, r.Kind, r.Place, r.Quote, r.Target, r.TargetPlace, r.HoldsFrom, r.HoldsUntil, r.MadeBy, r.State, r.Page})
			}
		}
		if err := d.insert(ctx, tx, `INSERT INTO memory_passages (source, readers, nr, place, head, body, terms, size)`, passages, ""); err != nil {
			return err
		}
		if err := d.insert(ctx, tx, `INSERT INTO memory_relations (source, readers, kind, place, quote, target, target_place, holds_from, holds_until, made_by, state, page)`, relations, ""); err != nil {
			return err
		}
		addresses := make([]string, len(sources))
		for i, s := range sources {
			addresses[i] = s.Address
		}
		return d.waits(ctx, tx, project, addresses)
	})
}

func (d *DB) Remove(ctx context.Context, project string, addresses []string) error {
	return d.step(ctx, "Remove", func(tx *sql.Tx, c change) error {
		for _, address := range addresses {
			id, err := d.empty(ctx, tx, c, project, address)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM memory_sources WHERE id = $1`, id); err != nil {
				return err
			}
		}
		return d.waits(ctx, tx, project, addresses)
	})
}

// empty takes away what hangs on a source, and returns its ID, 0 when it is not there.
func (d *DB) empty(ctx context.Context, tx *sql.Tx, c change, project, address string) (id int64, err error) {
	err = tx.QueryRowContext(ctx, `SELECT id FROM memory_sources WHERE project = $1 AND address = $2`, project, address).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	err = read(ctx, tx, `SELECT readers, terms, size FROM memory_passages WHERE source = $1`, args{id}, func(scan func(...any) error) error {
		var set int64
		var terms string
		var size int
		if err := scan(&set, &terms, &size); err != nil {
			return err
		}
		c.passage(set, terms, size, -1)
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, q := range []string{`DELETE FROM memory_passages WHERE source = $1`, `DELETE FROM memory_relations WHERE source = $1`, `DELETE FROM memory_readings WHERE source = $1`} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// step runs a change and brings the statistics along, in one transaction.
func (d *DB) step(ctx context.Context, what string, do func(*sql.Tx, change) error) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return d.fail(what, err)
	}
	defer func() { _ = tx.Rollback() }()
	c := change{map[int64]map[string]int{}, map[int64][2]int{}}
	if err := do(tx, c); err != nil {
		return d.fail(what, err)
	}
	if err := d.write(ctx, tx, c); err != nil {
		return d.fail(what, err)
	}
	if err := tx.Commit(); err != nil {
		return d.fail(what, err)
	}
	return nil
}

func (d *DB) write(ctx context.Context, tx *sql.Tx, c change) error {
	for _, set := range slices.Sorted(maps.Keys(c.sets)) {
		if _, err := tx.ExecContext(ctx, `UPDATE memory_readers SET passages = passages + $1, size = size + $2 WHERE id = $3`, c.sets[set][0], c.sets[set][1], set); err != nil {
			return err
		}
		var rows [][]any
		var fewer []string
		for _, word := range slices.Sorted(maps.Keys(c.words[set])) {
			if n := c.words[set][word]; n != 0 {
				rows = append(rows, []any{set, word, n})
				if n < 0 {
					fewer = append(fewer, word)
				}
			}
		}
		if err := d.insert(ctx, tx, `INSERT INTO memory_words (readers, word, n)`, rows, ` ON CONFLICT (readers, word) DO UPDATE SET n = memory_words.n + excluded.n`); err != nil {
			return err
		}
		for some := range slices.Chunk(fewer, most) {
			a := args{set}
			if _, err := tx.ExecContext(ctx, `DELETE FROM memory_words WHERE readers = $1 AND n <= 0 AND word IN `+d.in(&a, some), a...); err != nil {
				return err
			}
		}
	}
	return nil
}

// insert writes many rows with few statements: many of them where each statement is a way over the
// network, and fewer where the time grows with the square of the values (see in).
func (d *DB) insert(ctx context.Context, tx *sql.Tx, into string, rows [][]any, then string) error {
	atOnce := 50
	if d.postgres {
		atOnce = 500
	}
	for some := range slices.Chunk(rows, atOnce) {
		a := args{}
		values := make([]string, len(some))
		for i, row := range some {
			marks := make([]string, len(row))
			for j, v := range row {
				if marks[j] = a.add(v); !d.postgres {
					marks[j] = "?"
				}
			}
			values[i] = "(" + strings.Join(marks, ", ") + ")"
		}
		if _, err := tx.ExecContext(ctx, into+" VALUES "+strings.Join(values, ", ")+then, a...); err != nil {
			return err
		}
	}
	return nil
}

func (d *DB) Reading(ctx context.Context, sets []int64, source int64) (reading []byte, err error) {
	if len(sets) == 0 {
		return nil, nil
	}
	err = read(ctx, d.db, `SELECT r.reading FROM memory_readings r JOIN memory_sources s ON s.id = r.source WHERE r.source = $1 AND s.readers IN `+these(sets), args{source}, func(scan func(...any) error) error {
		return scan(&reading)
	})
	if err != nil {
		return nil, d.fail("Reading", err)
	}
	return reading, nil
}

func (d *DB) PutScans(ctx context.Context, project string, pages []persistence.MemoryScan) error {
	return d.step(ctx, "PutScans", func(tx *sql.Tx, _ change) error {
		var waiting, read [][]any
		for _, p := range pages {
			if p.Reading == nil {
				waiting = append(waiting, []any{project, p.Sum, p.Page, nil})
			} else {
				read = append(read, []any{project, p.Sum, p.Page, p.Reading})
			}
		}
		const into = `INSERT INTO memory_scans (project, sum, page, reading)`
		if err := d.insert(ctx, tx, into, waiting, ` ON CONFLICT (project, sum, page) DO NOTHING`); err != nil {
			return err
		}
		return d.insert(ctx, tx, into, read, ` ON CONFLICT (project, sum, page) DO UPDATE SET reading = excluded.reading`)
	})
}

func (d *DB) Scans(ctx context.Context, project, sum string) (pages []persistence.MemoryScan, err error) {
	err = read(ctx, d.db, `SELECT page, reading FROM memory_scans WHERE project = $1 AND sum = $2 ORDER BY page`, args{project, sum}, func(scan func(...any) error) error {
		p := persistence.MemoryScan{Sum: sum}
		err := scan(&p.Page, &p.Reading)
		pages = append(pages, p)
		return err
	})
	if err != nil {
		return nil, d.fail("Scans", err)
	}
	return pages, nil
}

func (d *DB) ScansOf(ctx context.Context, project string) (all []persistence.MemoryScans, err error) {
	err = read(ctx, d.db, `SELECT sum, COUNT(*), COUNT(*) - COUNT(reading) FROM memory_scans WHERE project = $1 GROUP BY sum ORDER BY sum`, args{project}, func(scan func(...any) error) error {
		var s persistence.MemoryScans
		err := scan(&s.Sum, &s.Pages, &s.Waiting)
		all = append(all, s)
		return err
	})
	if err != nil {
		return nil, d.fail("ScansOf", err)
	}
	return all, nil
}

func (d *DB) DropScans(ctx context.Context, project string) error {
	_, err := d.db.ExecContext(ctx, `DELETE FROM memory_scans WHERE project = $1 AND sum NOT IN (SELECT sum FROM memory_sources WHERE project = $1)`, project)
	if err != nil {
		return d.fail("DropScans", err)
	}
	return nil
}

func (d *DB) Sources(ctx context.Context, sets []int64, q persistence.MemorySourceQuery) (found []persistence.MemorySource, err error) {
	if len(sets) == 0 {
		return nil, nil
	}
	a := args{}
	where := `s.readers IN ` + these(sets)
	if q.IDs != nil {
		where += ` AND s.id IN ` + these(q.IDs)
	}
	if q.Addresses != nil {
		where += ` AND s.address IN ` + d.in(&a, q.Addresses)
	}
	if q.Kinds != nil {
		where += ` AND s.kind IN ` + d.in(&a, q.Kinds)
	}
	err = read(ctx, d.db, `SELECT s.id, s.project, s.address, r.who, s.kind, s.title, s.link, s.version, s.sum, s.language, s.changed, s.learned
		FROM memory_sources s JOIN memory_readers r ON r.id = s.readers WHERE `+where+` ORDER BY s.changed DESC, s.id DESC`+limit(&a, q.Limit), a, func(scan func(...any) error) error {
		var s persistence.MemorySource
		err := scan(&s.ID, &s.Project, &s.Address, &s.Readers, &s.Kind, &s.Title, &s.Link, &s.Version, &s.Sum, &s.Language, &s.Changed, &s.Learned)
		s.Changed, s.Learned = s.Changed.UTC(), s.Learned.UTC()
		found = append(found, s)
		return err
	})
	if err != nil {
		return nil, d.fail("Sources", err)
	}
	return found, nil
}

func (d *DB) Counts(ctx context.Context, sets []int64) (map[string]int, error) {
	n := map[string]int{}
	if len(sets) == 0 {
		return n, nil
	}
	a := args{}
	err := read(ctx, d.db, `SELECT kind, count(*) FROM memory_sources WHERE readers IN `+these(sets)+` GROUP BY kind`, a, func(scan func(...any) error) error {
		var kind string
		var some int
		err := scan(&kind, &some)
		n[kind] = some
		return err
	})
	if err != nil {
		return nil, d.fail("Counts", err)
	}
	return n, nil
}

func limit(a *args, n int) string {
	if n <= 0 {
		return ""
	}
	return ` LIMIT ` + a.add(n)
}

func (d *DB) Words(ctx context.Context, sets []int64, words []string) (map[string]int, error) {
	n := map[string]int{}
	if len(sets) == 0 || len(words) == 0 {
		return n, nil
	}
	a := args{}
	err := read(ctx, d.db, `SELECT word, n FROM memory_words WHERE readers IN `+these(sets)+` AND word IN `+d.in(&a, words), a, func(scan func(...any) error) error {
		var word string
		var in int
		err := scan(&word, &in)
		n[word] += in
		return err
	})
	if err != nil {
		return nil, d.fail("Words", err)
	}
	return n, nil
}

// mostSetWords is up to how many sets the index looks for the set itself. With more it only filters.
const mostSetWords = 64

// match is the question to the index of the words, "" when it can find nothing. A word has only letters
// and digits, but it comes from what somebody typed, so everything else is dropped here once more.
func (d *DB) match(sets []int64, groups [][]string) string {
	quote, or, and := `"`, ` OR `, ` AND `
	if d.postgres {
		quote, or, and = `'`, ` | `, ` & `
	}
	any := func(words []string) string {
		var some []string
		for _, w := range words {
			w = strings.Map(func(r rune) rune {
				if r != setMark && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
					return -1
				}
				return r
			}, w)
			if w != "" {
				some = append(some, quote+w+quote)
			}
		}
		if some == nil {
			return ""
		}
		return "(" + strings.Join(some, or) + ")"
	}
	var all []string
	if len(sets) <= mostSetWords {
		words := make([]string, len(sets))
		for i, id := range sets {
			words[i] = setWord(id)
		}
		all = append(all, any(words))
	}
	for _, g := range groups {
		one := any(g)
		if one == "" {
			return ""
		}
		all = append(all, one)
	}
	return strings.Join(all, and)
}

// newest ends a statement that begins with "found", the IDs of all that fits: it takes the newest of
// them, and only then the rows themselves. Said in one, PostgreSQL has to guess what is quicker: the
// index, or to go through the whole table from its end until there are enough. It makes one plan for
// all uses of a prepared statement, so it guesses without the words and without the number, and a
// wrong guess stays: then each question took five seconds.
func (d *DB) newest(a *args, atMost int) string {
	all := `SELECT id FROM found ORDER BY id DESC` + limit(a, atMost)
	if d.postgres {
		return ` = ANY (ARRAY(` + all + `))`
	}
	return ` IN (` + all + `)`
}

func (d *DB) find(match string, sets []int64, atMost int) (string, args) {
	a := args{match}
	const columns = `SELECT p.id, p.source, p.place, p.head, p.terms, p.size FROM `
	if d.postgres {
		return `WITH found AS MATERIALIZED (SELECT id FROM memory_passages WHERE memory_terms(terms) @@ $1::tsquery AND readers IN ` + these(sets) + `) ` +
			columns + `memory_passages p WHERE p.id` + d.newest(&a, atMost) + ` ORDER BY p.id DESC`, a
	}
	return columns + `memory_index JOIN memory_passages p ON p.id = memory_index.rowid WHERE memory_index MATCH $1 AND p.readers IN ` + these(sets) +
		` ORDER BY memory_index.rowid DESC` + limit(&a, atMost), a
}

func (d *DB) Find(ctx context.Context, sets []int64, groups [][]string, atMost int) (found []persistence.MemoryPassage, err error) {
	match := d.match(sets, groups)
	if len(sets) == 0 || len(groups) == 0 || match == "" {
		return nil, nil
	}
	q, a := d.find(match, sets, atMost)
	err = read(ctx, d.db, q, a, func(scan func(...any) error) error {
		var p persistence.MemoryPassage
		err := scan(&p.ID, &p.Source, &p.Place, &p.Head, &p.Terms, &p.Size)
		p.Terms = without(p.Terms)
		found = append(found, p)
		return err
	})
	if err != nil {
		return nil, d.fail("Find", err)
	}
	return found, nil
}

// without takes the word of the set away, which stands first.
func without(terms string) string {
	_, rest, _ := strings.Cut(terms, " ")
	return rest
}

func (d *DB) Passages(ctx context.Context, sets, ids []int64, source int64) (found []persistence.MemoryPassage, err error) {
	if len(sets) == 0 || len(ids) == 0 && source == 0 {
		return nil, nil
	}
	a := args{}
	where := `readers IN ` + these(sets)
	if source != 0 {
		where += ` AND source = ` + a.add(source)
	} else {
		where += ` AND id IN ` + these(ids)
	}
	err = read(ctx, d.db, `SELECT id, source, place, head, body, terms, size FROM memory_passages WHERE `+where+` ORDER BY source, nr`, a, func(scan func(...any) error) error {
		var p persistence.MemoryPassage
		err := scan(&p.ID, &p.Source, &p.Place, &p.Head, &p.Body, &p.Terms, &p.Size)
		p.Terms = without(p.Terms)
		found = append(found, p)
		return err
	})
	if err != nil {
		return nil, d.fail("Passages", err)
	}
	return found, nil
}

func (d *DB) relations(sets []int64, q persistence.MemoryRelationQuery) (string, args) {
	a := args{}
	where := `readers IN ` + these(sets)
	switch {
	case len(q.IDs) > 0:
		where += ` AND id IN ` + these(q.IDs)
	case len(q.Of) > 0:
		where += ` AND source IN ` + these(q.Of)
	default:
		where += ` AND target IN ` + d.in(&a, q.To)
	}
	if len(q.Kinds) > 0 {
		where += ` AND kind IN ` + d.in(&a, q.Kinds)
	}
	return `WITH found AS MATERIALIZED (SELECT id FROM memory_relations WHERE ` + where + `)
		SELECT r.id, r.source, s.address, r.kind, r.place, r.quote, r.target, r.target_place, r.holds_from, r.holds_until, r.made_by, r.state, r.page
		FROM memory_relations r JOIN memory_sources s ON s.id = r.source WHERE r.id` + d.newest(&a, q.Limit) + ` ORDER BY r.id DESC`, a
}

func (d *DB) Relations(ctx context.Context, sets []int64, q persistence.MemoryRelationQuery) (found []persistence.MemoryRelation, err error) {
	if len(sets) == 0 || len(q.IDs) == 0 && len(q.Of) == 0 && len(q.To) == 0 {
		return nil, nil
	}
	text, a := d.relations(sets, q)
	err = read(ctx, d.db, text, a, func(scan func(...any) error) error {
		var r persistence.MemoryRelation
		err := scan(&r.ID, &r.Source, &r.From, &r.Kind, &r.Place, &r.Quote, &r.Target, &r.TargetPlace, &r.HoldsFrom, &r.HoldsUntil, &r.MadeBy, &r.State, &r.Page)
		found = append(found, r)
		return err
	})
	if err != nil {
		return nil, d.fail("Relations", err)
	}
	return found, nil
}

func (d *DB) Steps(ctx context.Context, project string, sets, sources []int64, addresses, kinds []string) (all []persistence.MemoryStep, err error) {
	var may []string
	if len(sets) > 0 {
		may = append(may, `r.readers IN `+these(sets))
	}
	if len(sources) > 0 {
		may = append(may, `r.source IN `+these(sources))
	}
	if len(may) == 0 || len(kinds) == 0 {
		return nil, nil
	}
	for some := range slices.Chunk(addresses, most) {
		// Two questions and not one with OR: each has its own index.
		for _, which := range []string{`s.address`, `r.target`} {
			a := args{project}
			err := read(ctx, d.db, `SELECT r.id, r.source, s.address, r.kind, r.target, r.made_by, s.kind, s.title FROM memory_relations r JOIN memory_sources s ON s.id = r.source
				WHERE s.project = $1 AND (`+strings.Join(may, ` OR `)+`) AND `+which+` IN `+d.in(&a, some)+` AND r.kind IN `+d.in(&a, kinds), a, func(scan func(...any) error) error {
				var s persistence.MemoryStep
				err := scan(&s.ID, &s.Source, &s.From, &s.Kind, &s.Target, &s.MadeBy, &s.Is, &s.Title)
				all = append(all, s)
				return err
			})
			if err != nil {
				return nil, d.fail("Steps", err)
			}
		}
	}
	return all, nil
}

func (d *DB) Origins(ctx context.Context, project string) (all []persistence.MemoryOrigin, err error) {
	err = read(ctx, d.db, `SELECT origin, version, learned, said FROM memory_origins WHERE project = $1 ORDER BY origin`, args{project}, func(scan func(...any) error) error {
		var o persistence.MemoryOrigin
		err := scan(&o.Origin, &o.Version, &o.Learned, &o.Said)
		o.Learned = o.Learned.UTC()
		all = append(all, o)
		return err
	})
	if err != nil {
		return nil, d.fail("Origins", err)
	}
	return all, nil
}

func (d *DB) SetOrigin(ctx context.Context, project string, o persistence.MemoryOrigin) error {
	_, err := d.db.ExecContext(ctx, `INSERT INTO memory_origins (project, origin, version, learned, said) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (project, origin) DO UPDATE SET version = excluded.version, learned = excluded.learned, said = excluded.said`,
		project, o.Origin, o.Version, kept(o.Learned), o.Said)
	if err != nil {
		return d.fail("SetOrigin", err)
	}
	return nil
}

// kept is a time as each store gives it back.
func kept(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }
