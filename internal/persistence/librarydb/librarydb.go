// Package librarydb implements persistence.LibraryRepository for SQLite and for PostgreSQL. It is one implementation, as
// automationdb is: no statement here is different between the two.
package librarydb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/persistence"
)

// DB is the library in one database.
type DB struct{ db *sql.DB }

var _ persistence.LibraryRepository = (*DB)(nil)

func New(db *sql.DB) *DB { return &DB{db} }

// picks writes a question as the condition of a statement.
func picks(q persistence.LibraryQuery) (where string, args []any) {
	var b strings.Builder
	b.WriteString(" WHERE ")
	if q.Any {
		b.WriteString("1 = 1")
	} else if q.Left {
		b.WriteString("left_at > 0")
	} else {
		b.WriteString("left_at = 0")
	}
	if q.Here {
		b.WriteString(" AND away = 0")
	}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	is := func(column, value string) {
		if value != "" {
			b.WriteString(" AND " + column + " = " + arg(value))
		}
	}
	in := func(teams []string) string {
		marks := make([]string, len(teams))
		for i, t := range teams {
			marks[i] = arg(t)
		}
		return "team IN (" + strings.Join(marks, ", ") + ")"
	}
	if q.None && len(q.Teams) == 0 {
		b.WriteString(" AND 1 = 0")
	}
	if len(q.Teams) > 0 {
		b.WriteString(" AND " + in(q.Teams))
	}
	if q.Own != nil {
		b.WriteString(" AND (NOT " + in(persistence.NoProject) + " OR person = " + arg(*q.Own) + ")")
	}
	if q.Whose != nil {
		b.WriteString(" AND (wants <> '' OR person = " + arg(*q.Whose) + ")")
	}
	is("id", q.ID)
	is("level", q.Level)
	is("wants", q.Wants)
	if q.NotMine {
		b.WriteString(" AND level <> 'me'")
	}
	is("agent", q.Agent)
	is("program", q.Program)
	is("kind", q.Kind)
	is("title", q.Exactly)
	is("path", q.Path)
	if q.Ticket > 0 {
		b.WriteString(" AND ticket = " + arg(q.Ticket))
	}
	if q.Waits {
		b.WriteString(" AND waits = 1")
	}
	if q.For != nil {
		b.WriteString(" AND (waits = 0 OR person = " + arg(*q.For) + ")")
	}
	if t := strings.ToLower(strings.TrimSpace(q.Title)); t != "" {
		b.WriteString(` AND found LIKE ` + arg("%"+strings.NewReplacer(`!`, `!!`, `%`, `!%`, `_`, `!_`).Replace(t)+"%") + ` ESCAPE '!'`)
	}
	if q.Before > 0 {
		b.WriteString(" AND changed < " + arg(q.Before))
	}
	return b.String(), args
}

func (d *DB) Artifacts(ctx context.Context, q persistence.LibraryQuery) (all []persistence.LibraryRow, err error) {
	where, args := picks(q)
	text := `SELECT id, team, level, person, waits, wants, left_at, away, ticket, agent, program, kind, title, path, changed, bytes, body
		FROM library_artifacts` + where + ` ORDER BY changed DESC, id DESC`
	if q.Limit > 0 {
		text += " LIMIT " + strconv.Itoa(q.Limit)
	}
	rows, err := d.db.QueryContext(ctx, text, args...)
	if err != nil {
		return nil, fmt.Errorf("the library: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var a persistence.LibraryRow
		if err := rows.Scan(&a.ID, &a.Team, &a.Level, &a.Person, &a.Waits, &a.Wants, &a.Left, &a.Away, &a.Ticket, &a.Agent, &a.Program, &a.Kind, &a.Title, &a.Path, &a.Changed, &a.Bytes, &a.Body); err != nil {
			return nil, fmt.Errorf("the library: %w", err)
		}
		all = append(all, a)
	}
	return all, rows.Err()
}

func (d *DB) Teams(ctx context.Context) (all []string, err error) {
	rows, err := d.db.QueryContext(ctx, `SELECT DISTINCT team FROM library_artifacts WHERE left_at = 0 ORDER BY team`)
	if err != nil {
		return nil, fmt.Errorf("the library: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var team string
		if err := rows.Scan(&team); err != nil {
			return nil, fmt.Errorf("the library: %w", err)
		}
		all = append(all, team)
	}
	return all, rows.Err()
}

func (d *DB) Tally(ctx context.Context, q persistence.LibraryQuery) (all []persistence.LibraryCount, err error) {
	q.Before, q.Limit = 0, 0
	where, args := picks(q)
	rows, err := d.db.QueryContext(ctx, `SELECT kind, program, COUNT(*), COALESCE(SUM(bytes), 0) FROM library_artifacts`+where+` GROUP BY kind, program ORDER BY kind, program`, args...)
	if err != nil {
		return nil, fmt.Errorf("the library: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c persistence.LibraryCount
		if err := rows.Scan(&c.Kind, &c.Program, &c.Count, &c.Bytes); err != nil {
			return nil, fmt.Errorf("the library: %w", err)
		}
		all = append(all, c)
	}
	return all, rows.Err()
}

func (d *DB) Versions(ctx context.Context, artifact string) (all []persistence.LibraryVersionRow, err error) {
	rows, err := d.db.QueryContext(ctx, `SELECT artifact, n, sum, body FROM library_versions WHERE artifact = $1 ORDER BY n`, artifact)
	if err != nil {
		return nil, fmt.Errorf("the versions of an artifact: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var v persistence.LibraryVersionRow
		if err := rows.Scan(&v.Artifact, &v.N, &v.Sum, &v.Body); err != nil {
			return nil, fmt.Errorf("the versions of an artifact: %w", err)
		}
		all = append(all, v)
	}
	return all, rows.Err()
}

func (d *DB) SameFiles(ctx context.Context, team, sum string) (v persistence.LibraryVersionRow, ok bool, err error) {
	err = d.db.QueryRowContext(ctx, `SELECT v.artifact, v.n, v.sum, v.body FROM library_versions v JOIN library_artifacts a ON a.id = v.artifact
		WHERE v.sum = $1 AND a.team = $2 ORDER BY CASE WHEN a.left_at = 0 THEN 0 ELSE 1 END, a.changed DESC, v.n DESC LIMIT 1`, sum, team).Scan(&v.Artifact, &v.N, &v.Sum, &v.Body)
	if errors.Is(err, sql.ErrNoRows) {
		return v, false, nil
	}
	if err != nil {
		return v, false, fmt.Errorf("the versions of an artifact: %w", err)
	}
	return v, true, nil
}

func (d *DB) Yeses(ctx context.Context, person string) (all []persistence.LibraryYesRow, err error) {
	rows, err := d.db.QueryContext(ctx, `SELECT id, person, said_at, body FROM library_yeses WHERE person = $1 ORDER BY said_at DESC, id DESC`, person)
	if err != nil {
		return nil, fmt.Errorf("what was sorted in the library: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var y persistence.LibraryYesRow
		if err := rows.Scan(&y.ID, &y.Person, &y.At, &y.Body); err != nil {
			return nil, fmt.Errorf("what was sorted in the library: %w", err)
		}
		all = append(all, y)
	}
	return all, rows.Err()
}

func asNumber(is bool) int {
	if is {
		return 1
	}
	return 0
}

func (d *DB) Change(ctx context.Context, c persistence.LibraryChange) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("a change of the library: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	do := func(text string, args ...any) {
		if err == nil {
			_, err = tx.ExecContext(ctx, text, args...)
		}
	}
	for _, id := range c.Remove {
		do(`DELETE FROM library_versions WHERE artifact = $1`, id)
		do(`DELETE FROM library_artifacts WHERE id = $1`, id)
	}
	for _, v := range c.Forget {
		do(`DELETE FROM library_versions WHERE artifact = $1 AND (n = $2 OR $3 = 0)`, v.Artifact, v.N, v.N)
	}
	for _, a := range c.Artifacts {
		do(`INSERT INTO library_artifacts (id, team, level, person, waits, wants, left_at, away, ticket, agent, program, kind, title, found, path, changed, bytes, body)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
			ON CONFLICT (id) DO UPDATE SET team = excluded.team, level = excluded.level, person = excluded.person, waits = excluded.waits, wants = excluded.wants,
				left_at = excluded.left_at, away = excluded.away, ticket = excluded.ticket, agent = excluded.agent, program = excluded.program, kind = excluded.kind, title = excluded.title,
				found = excluded.found, path = excluded.path, changed = excluded.changed, bytes = excluded.bytes, body = excluded.body`,
			a.ID, a.Team, a.Level, a.Person, asNumber(a.Waits), a.Wants, a.Left, asNumber(a.Away), a.Ticket, a.Agent, a.Program, a.Kind, a.Title, strings.ToLower(a.Title), a.Path, a.Changed, a.Bytes, string(a.Body))
	}
	for _, v := range c.Versions {
		do(`INSERT INTO library_versions (artifact, n, sum, body) VALUES ($1, $2, $3, $4)
			ON CONFLICT (artifact, n) DO UPDATE SET sum = excluded.sum, body = excluded.body`, v.Artifact, v.N, v.Sum, string(v.Body))
	}
	for _, y := range c.Yeses {
		do(`INSERT INTO library_yeses (id, person, said_at, body) VALUES ($1, $2, $3, $4)
			ON CONFLICT (id) DO UPDATE SET person = excluded.person, said_at = excluded.said_at, body = excluded.body`, y.ID, y.Person, y.At, string(y.Body))
	}
	for _, id := range c.Undone {
		do(`DELETE FROM library_yeses WHERE id = $1`, id)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return fmt.Errorf("a change of the library: %w", err)
	}
	return nil
}
