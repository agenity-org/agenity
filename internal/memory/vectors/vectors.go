// Package vectors keeps in a PostgreSQL with pgvector what the passages of the memory mean, and finds the nearest there
// (docs/adr/0061). It is a copy: it is filled from Agenity's own database, and nothing is lost with it. It has the addresses of
// the texts and numbers that were made of them, and no sentence.
//
// Every passage that a reader may have is compared, and none is left out to be faster. So the answer is exact, and a passage that
// he may not have changes nothing in it. An index of pgvector (HNSW) does neither.
package vectors

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgconn/ctxwatch"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/agenity-org/agenity/internal/memory"
)

// Options say where the PostgreSQL is.
type Options struct {
	Address  string // postgres://user@host:5432/database?sslmode=verify-full
	Password string // the file that has it, read again for each connection
}

// Store is a PostgreSQL with pgvector. Several Agenities can share it, also with what others keep in it.
type Store struct {
	db   *sql.DB
	fits atomic.Bool // its version was looked at
}

var _ memory.MeaningHome = (*Store)(nil)

const (
	atMost   = 5 * time.Second // for an answer
	taking   = time.Minute     // for a portion
	rows     = 500             // passages that are sent at once
	forgets  = 10000           // passages that are forgotten at once
	unseen   = 30              // days, after which an index belongs to nobody any more
	oldest   = 7               // halfvec is there since 0.7
	noTable  = "42P01"         // of the errors of PostgreSQL
	mayNot   = "42501"
	notThere = "0A000" // the files of the extension
	noFile   = "58P01"
)

// Open does not ask it yet: it can come later than Agenity.
func Open(o Options) (*Store, error) {
	at, err := url.Parse(o.Address)
	if err != nil || at.Host == "" || at.Scheme != "postgres" && at.Scheme != "postgresql" {
		return nil, errors.New("the address of the PostgreSQL is not one: it is postgres://user@host:5432/database")
	}
	if _, has := at.User.Password(); has || at.Query().Has("password") { // it would stand in what others can read
		return nil, errors.New("the address of the PostgreSQL has a password in it: give the file that has the password")
	}
	c, err := pgx.ParseConfig(o.Address)
	if err != nil {
		return nil, fmt.Errorf("the address of the PostgreSQL: %w", err)
	}
	c.Password, c.ConnectTimeout = "", 3*time.Second
	// Who does not wait any more says so to the server, and it does not compare to the end.
	c.BuildContextWatcherHandler = func(at *pgconn.PgConn) ctxwatch.Handler {
		return &pgconn.CancelRequestContextWatcherHandler{Conn: at, DeadlineDelay: time.Second}
	}
	db := stdlib.OpenDB(*c, stdlib.OptionBeforeConnect(func(_ context.Context, c *pgx.ConnConfig) error {
		if o.Password == "" {
			return nil
		}
		b, err := os.ReadFile(o.Password) // so a password that is changed needs no restart
		if err != nil {
			return fmt.Errorf("the password of the PostgreSQL cannot be read: %w", err)
		}
		c.Password = strings.TrimSpace(string(b))
		return nil
	}))
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(3)
	db.SetConnMaxLifetime(30 * time.Minute)
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Name() string { return "PostgreSQL with pgvector" }

// Made is a number for how the passages lie in it. Another one, and all is filled again.
func (s *Store) Made() string { return "1" }

var tables = []string{
	`CREATE TABLE IF NOT EXISTS agenity_meaning_index (
		id   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		name TEXT NOT NULL UNIQUE,
		upto BIGINT NOT NULL DEFAULT 0,
		has  BIGINT NOT NULL DEFAULT 0,
		seen TIMESTAMPTZ NOT NULL DEFAULT now())`,
	`CREATE TABLE IF NOT EXISTS agenity_meaning (
		ix      BIGINT NOT NULL,
		passage BIGINT NOT NULL,
		source  BIGINT NOT NULL,
		readers BIGINT NOT NULL,
		kind    TEXT NOT NULL,
		project TEXT NOT NULL,
		address TEXT NOT NULL,
		means   HALFVEC NOT NULL,
		PRIMARY KEY (ix, passage))`,
	`CREATE INDEX IF NOT EXISTS agenity_meaning_of ON agenity_meaning (ix, project, address)`,
}

// Begin makes the index when it is not there, and says up to which change it has everything. That is 0 when somebody else has taken
// some of it away.
func (s *Store) Begin(ctx context.Context, index string) (upTo int64, err error) {
	ctx, end := context.WithTimeout(ctx, taking)
	defer end()
	if err := s.new(ctx); err != nil {
		return 0, err
	}
	seen := func() error {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		var ix, noted, has int64 // the mark first: who takes something for this index at the same time has ended then
		if err := tx.QueryRowContext(ctx, `UPDATE agenity_meaning_index SET seen = now() WHERE name = $1 RETURNING id, upto, has`, index).Scan(&ix, &upTo, &noted); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM agenity_meaning WHERE ix = $1`, ix).Scan(&has); err != nil {
			return err
		}
		if has != noted {
			upTo = 0
		}
		return tx.Commit()
	}
	err = seen()
	if is(err, noTable) {
		if err := s.makes(ctx, tables...); err != nil {
			return 0, err
		}
		err = seen()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return upTo, err
	}
	old, err := s.db.QueryContext(ctx, `SELECT name FROM agenity_meaning_index WHERE seen < now() - make_interval(days => $1)`, unseen)
	if err != nil {
		return 0, err
	}
	var names []string
	for old.Next() {
		var name string
		if err := old.Scan(&name); err != nil {
			break
		}
		names = append(names, name)
	}
	if err := cmp.Or(old.Err(), old.Close()); err != nil {
		return 0, err
	}
	for _, name := range names {
		if err := s.Drop(ctx, name); err != nil {
			return 0, err
		}
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO agenity_meaning_index (name) VALUES ($1) ON CONFLICT (name) DO NOTHING`, index)
	return 0, err
}

func is(err error, code string) bool {
	var of *pgconn.PgError
	return errors.As(err, &of) && of.Code == code
}

// makes runs what makes something that is not there yet. One at a time: IF NOT EXISTS fails when two do it at once.
func (s *Store) makes(ctx context.Context, all ...string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, one := range append([]string{`SELECT pg_advisory_xact_lock(hashtext('agenity_meaning'))`}, all...) {
		if _, err := tx.ExecContext(ctx, one); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// new makes the extension when it is not there, and says so when it cannot or when it is an older one than this needs.
func (s *Store) new(ctx context.Context) error {
	if s.fits.Load() {
		return nil
	}
	var version string
	ask := func() error {
		return s.db.QueryRowContext(ctx, `SELECT extversion FROM pg_extension WHERE extname = 'vector'`).Scan(&version)
	}
	err := ask()
	if errors.Is(err, sql.ErrNoRows) {
		switch err = s.makes(ctx, `CREATE EXTENSION IF NOT EXISTS vector`); {
		case is(err, mayNot):
			return errors.New("the extension vector is not in this database, and this user may not make it: an administrator says CREATE EXTENSION vector")
		case is(err, notThere), is(err, noFile):
			return errors.New("this PostgreSQL has no pgvector")
		case err == nil:
			err = ask()
		}
	}
	if err != nil {
		return err
	}
	of, after, _ := strings.Cut(version, ".")
	after, _, _ = strings.Cut(after, ".")
	if n, _ := strconv.Atoi(after); of == "0" && n < oldest {
		return fmt.Errorf("it has pgvector %s, and 0.%d or newer is needed", version, oldest)
	}
	s.fits.Store(true)
	return nil
}

func (s *Store) Take(ctx context.Context, index string, upTo int64, put, gone []memory.Held) error {
	ctx, end := context.WithTimeout(ctx, taking)
	defer end()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// The mark first: who takes something for the same index at the same time waits here.
	var ix int64
	err = tx.QueryRowContext(ctx, `UPDATE agenity_meaning_index SET upto = greatest(upto, $2) WHERE name = $1 RETURNING id`, index, upTo).Scan(&ix)
	if err != nil {
		return lost(err)
	}
	var projects, addresses []string
	for _, h := range slices.Concat(put, gone) {
		projects, addresses = append(projects, h.Project), append(addresses, h.Address)
	}
	type row struct {
		of *memory.Held
		*memory.Means
	}
	var all []row
	var numbers []int64
	for i := range put {
		for j := range put[i].Means {
			all, numbers = append(all, row{&put[i], &put[i].Means[j]}), append(numbers, put[i].Means[j].Passage)
		}
	}
	// A passage can have the number of one that is gone, and the change that says so can come in a later portion.
	more := int64(len(all))
	for _, away := range []struct {
		which string
		of    []any
	}{
		{`DELETE FROM agenity_meaning m USING unnest($2::text[], $3::text[]) AS o(project, address)
			WHERE m.ix = $1 AND m.project = o.project AND m.address = o.address`, []any{ix, projects, addresses}},
		{`DELETE FROM agenity_meaning WHERE ix = $1 AND passage = ANY($2::bigint[])`, []any{ix, numbers}},
	} {
		done, err := tx.ExecContext(ctx, away.which, away.of...)
		if err != nil {
			return err
		}
		n, err := done.RowsAffected()
		if err != nil {
			return err
		}
		more -= n
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agenity_meaning_index SET has = has + $2 WHERE id = $1`, ix, more); err != nil {
		return err
	}
	for some := range slices.Chunk(all, rows) {
		var passages, sources, readers []int64
		var kinds, projects, addresses, means []string
		for _, r := range some {
			passages, sources, readers = append(passages, r.Passage), append(sources, r.of.Source), append(readers, r.of.Set)
			kinds, projects, addresses, means = append(kinds, r.of.Kind), append(projects, r.of.Project), append(addresses, r.of.Address), append(means, text(r.Like))
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO agenity_meaning (ix, passage, source, readers, kind, project, address, means)
			SELECT $1, o.passage, o.source, o.readers, o.kind, o.project, o.address, o.means::halfvec
			FROM unnest($2::bigint[], $3::bigint[], $4::bigint[], $5::text[], $6::text[], $7::text[], $8::text[]) AS o(passage, source, readers, kind, project, address, means)`,
			ix, passages, sources, readers, kinds, projects, addresses, means); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// lost says it in words when the index is not there.
func lost(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("the index is not there any more")
	}
	return err
}

func (s *Store) Drop(ctx context.Context, index string) error {
	for { // in portions, each a transaction of its own
		done, err := s.db.ExecContext(ctx, `DELETE FROM agenity_meaning WHERE ctid = ANY(ARRAY(
			SELECT m.ctid FROM agenity_meaning m JOIN agenity_meaning_index i ON i.id = m.ix WHERE i.name = $1 LIMIT $2))`, index, forgets)
		if err != nil {
			return err
		}
		if n, err := done.RowsAffected(); err != nil || n == 0 {
			break
		}
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM agenity_meaning_index WHERE name = $1`, index)
	return err
}

// Near compares all passages that the question allows.
func (s *Store) Near(ctx context.Context, q memory.Near) ([]memory.Nearest, error) {
	ctx, end := context.WithTimeout(ctx, atMost)
	defer end()
	var ix int64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM agenity_meaning_index WHERE name = $1`, q.Index).Scan(&ix); err != nil {
		return nil, lost(err)
	}
	found, err := s.db.QueryContext(ctx, `SELECT source, passage, -(means <#> $1::halfvec) FROM agenity_meaning
		WHERE ix = $2 AND project = $3 AND kind = ANY($4::text[]) AND (readers = ANY($5::bigint[]) OR source = ANY($6::bigint[])) AND source <> ALL($7::bigint[])
		ORDER BY means <#> $1::halfvec, passage LIMIT $8`,
		text(q.Like), ix, q.Project, append([]string{}, q.Kinds...), numbers(q.Seen.Sets), numbers(q.Seen.May), numbers(q.Seen.Not), q.Limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = found.Close() }()
	var all []memory.Nearest
	for found.Next() {
		var n memory.Nearest
		if err := found.Scan(&n.Source, &n.Passage, &n.How); err != nil {
			return nil, err
		}
		all = append(all, n)
	}
	return all, found.Err()
}

// numbers is a list that is never null: with null each part of a question is unknown.
func numbers(all []int64) []int64 { return append([]int64{}, all...) }

// text is how pgvector reads numbers.
func text(like []float32) string {
	b := make([]byte, 0, 12*len(like)+2)
	b = append(b, '[')
	for i, n := range like {
		if i > 0 {
			b = append(b, ',')
		}
		b = strconv.AppendFloat(b, float64(n), 'g', -1, 32)
	}
	return string(append(b, ']'))
}
