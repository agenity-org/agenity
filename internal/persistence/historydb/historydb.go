// Package historydb implements persistence.HistoryRepository for SQLite and for PostgreSQL. It is one implementation, as
// automationdb is. The two differ in one thing: how they put two texts in order.
package historydb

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

// DB is the history in one database.
type DB struct {
	db   *sql.DB
	byID string // the column id, in the order of its bytes
}

var _ persistence.HistoryRepository = (*DB)(nil)

func SQLite(db *sql.DB) *DB   { return &DB{db, "id"} }
func Postgres(db *sql.DB) *DB { return &DB{db, `id COLLATE "C"`} }

func micros(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMicro()
}

func moment(n int64) time.Time {
	if n == 0 {
		return time.Time{}
	}
	return time.UnixMicro(n).UTC()
}

// picks collects the conditions of a query and what they compare with.
type picks struct {
	text strings.Builder
	args []any
}

func (p *picks) of(v any) string {
	p.args = append(p.args, v)
	return "$" + strconv.Itoa(len(p.args))
}

func (p *picks) and(text string) { p.text.WriteString(" AND " + text) }

func in[T any](p *picks, column string, values []T) string {
	marks := make([]string, len(values))
	for i, v := range values {
		marks[i] = p.of(v)
	}
	return column + " IN (" + strings.Join(marks, ", ") + ")"
}

// contains is true where a column has the word, whatever signs stand in it.
func (p *picks) contains(column, word string) string {
	return column + " LIKE " + p.of("%"+strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(word)+"%") + ` ESCAPE '\'`
}

// times picks by a column with microseconds, and what comes behind a moment of the list.
func (p *picks) times(column, id string, since, until time.Time, before persistence.Moment) {
	if !since.IsZero() {
		p.and(column + " >= " + p.of(micros(since)))
	}
	if !until.IsZero() {
		p.and(column + " < " + p.of(micros(until)))
	}
	if !before.At.IsZero() {
		at := p.of(micros(before.At))
		p.and("(" + column + " < " + at + " OR " + column + " = " + at + " AND " + id + " < " + p.of(before.ID) + ")")
	}
}

func limited(limit int) string {
	if limit <= 0 {
		return ""
	}
	return " LIMIT " + strconv.Itoa(limit)
}

func (d *DB) KeepPast(ctx context.Context, r persistence.PastRow) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("the history of an agent: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO agent_past (id, project, team, person, kind, began, ended, words, body, mark)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) ON CONFLICT (id) DO UPDATE SET project = excluded.project, team = excluded.team,
		person = excluded.person, kind = excluded.kind, began = excluded.began, ended = excluded.ended, words = excluded.words,
		body = excluded.body, mark = excluded.mark`,
		r.ID, r.Project, r.Team, r.Person, r.Kind, micros(r.Began), micros(r.Ended), r.Words, string(r.Body), string(r.Mark))
	if err == nil && r.Steps != nil {
		_, err = tx.ExecContext(ctx, `INSERT INTO agent_steps (agent, steps) VALUES ($1, $2) ON CONFLICT (agent) DO UPDATE SET steps = excluded.steps`, r.ID, r.Steps)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return fmt.Errorf("the history of an agent: %w", err)
	}
	return nil
}

const pastColumns = `id, project, team, person, kind, began, ended, body, mark`

func scanPast(scan func(...any) error, more ...any) (r persistence.PastRow, err error) {
	var began, ended int64
	err = scan(append([]any{&r.ID, &r.Project, &r.Team, &r.Person, &r.Kind, &began, &ended, &r.Body, &r.Mark}, more...)...)
	r.Began, r.Ended = moment(began), moment(ended)
	return r, err
}

func (d *DB) Past(ctx context.Context, id string) (*persistence.PastRow, error) {
	var steps []byte
	r, err := scanPast(d.db.QueryRowContext(ctx, `SELECT `+pastColumns+`, steps FROM agent_past LEFT JOIN agent_steps ON agent = id WHERE id = $1`, id).Scan, &steps)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the history of an agent: %w", err)
	}
	r.Steps = steps
	return &r, nil
}

func (d *DB) FindPast(ctx context.Context, q persistence.PastQuery) ([]persistence.PastRow, error) {
	if q.Teams != nil && len(q.Teams) == 0 {
		return nil, nil
	}
	var p picks
	at := "ended"
	if q.Working {
		at = "began"
		p.and("ended = 0")
	} else {
		p.and("ended > 0")
	}
	if len(q.Teams) > 0 {
		p.and(in(&p, "team", q.Teams))
	}
	if q.Person != nil {
		p.and("person = " + p.of(*q.Person))
	}
	if len(q.Kinds) > 0 {
		p.and(in(&p, "kind", q.Kinds))
	}
	p.times(at, d.byID, q.Since, q.Until, q.Before)
	for _, word := range q.Words {
		p.and(p.contains("words", word))
	}
	return list(ctx, d.db, `SELECT `+pastColumns+` FROM agent_past WHERE 1 = 1`+p.text.String()+` ORDER BY `+at+` DESC, `+d.byID+` DESC`+limited(q.Limit), p.args,
		func(scan func(...any) error) (persistence.PastRow, error) { return scanPast(scan) })
}

func (d *DB) PeopleOfPast(ctx context.Context, teams []string) ([]string, error) {
	if teams != nil && len(teams) == 0 {
		return nil, nil
	}
	var p picks
	if len(teams) > 0 {
		p.and(in(&p, "team", teams))
	}
	all, err := list(ctx, d.db, `SELECT DISTINCT person FROM agent_past WHERE ended > 0`+p.text.String(), p.args,
		func(scan func(...any) error) (id string, err error) { err = scan(&id); return id, err })
	slices.Sort(all)
	return all, err
}

func (d *DB) PlacesOfPast(ctx context.Context) ([]persistence.PlaceOfPast, error) {
	return list(ctx, d.db, `SELECT team, project FROM agent_past UNION SELECT team, '' FROM records ORDER BY 1, 2`, nil,
		func(scan func(...any) error) (at persistence.PlaceOfPast, err error) {
			err = scan(&at.Team, &at.Project)
			return at, err
		})
}

func (d *DB) HistorySize(ctx context.Context) (agents, steps, acts int64, err error) {
	err = d.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM agent_past), (SELECT coalesce(sum(length(steps)), 0) FROM agent_steps), (SELECT count(*) FROM records)`).Scan(&agents, &steps, &acts)
	if err != nil {
		err = fmt.Errorf("the size of the history: %w", err)
	}
	return agents, steps, acts, err
}

func (d *DB) AddActs(ctx context.Context, rows ...persistence.ActRow) error {
	for _, r := range rows {
		if _, err := d.db.ExecContext(ctx, `INSERT INTO records (id, at, project, team, kind, who, words, body)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (id) DO NOTHING`, r.ID, micros(r.At), r.Project, r.Team, r.Kind, r.Who, r.Words, string(r.Body)); err != nil {
			return fmt.Errorf("the records: %w", err)
		}
	}
	return nil
}

func (d *DB) Acts(ctx context.Context, q persistence.ActQuery) ([]persistence.ActRow, error) {
	if q.Teams != nil && len(q.Teams) == 0 && q.Own == "" {
		return nil, nil
	}
	var p picks
	own := func() string { return "team = '' AND who = " + p.of(q.Own) }
	switch {
	case len(q.Teams) > 0 && q.Own != "":
		p.and("(" + in(&p, "team", q.Teams) + " OR " + own() + ")")
	case len(q.Teams) > 0:
		p.and(in(&p, "team", q.Teams))
	case q.Own != "" && q.Teams != nil:
		p.and(own())
	}
	switch {
	case q.Itself:
		p.and("who = ''")
	case q.WhoBegins != "":
		p.and("who LIKE " + p.of(q.WhoBegins+"%"))
	case q.Who != "":
		p.and("who = " + p.of(q.Who))
	}
	if len(q.Kinds) > 0 {
		p.and(in(&p, "kind", q.Kinds))
	}
	p.times("at", d.byID, q.Since, q.Until, q.Before)
	for _, word := range q.Words {
		p.and(p.contains("words", word))
	}
	return list(ctx, d.db, `SELECT id, at, project, team, kind, who, body FROM records WHERE 1 = 1`+p.text.String()+` ORDER BY at DESC, `+d.byID+` DESC`+limited(q.Limit), p.args,
		func(scan func(...any) error) (r persistence.ActRow, err error) {
			var at int64
			err = scan(&r.ID, &at, &r.Project, &r.Team, &r.Kind, &r.Who, &r.Body)
			r.At = moment(at)
			return r, err
		})
}

func (d *DB) Logged(ctx context.Context, q persistence.LoggedQuery) ([]persistence.LedgerRow, error) {
	if len(q.Projects) == 0 || len(q.Kinds) == 0 {
		return nil, nil
	}
	var p picks
	p.and(in(&p, "project", q.Projects))
	p.and(in(&p, "kind", q.Kinds))
	if q.Agent != "" { // the text of the JSON is the same in both, but for the spaces
		p.and("(" + p.contains("CAST(who AS TEXT)", `"agent":`+strconv.Quote(q.Agent)) + " OR " + p.contains("CAST(who AS TEXT)", `"agent": `+strconv.Quote(q.Agent)) + ")")
	}
	if q.AnyAgent {
		p.and(p.contains("CAST(who AS TEXT)", `"agent":`))
	}
	if q.Person {
		p.and("(" + p.contains("CAST(who AS TEXT)", `"person":true`) + " OR " + p.contains("CAST(who AS TEXT)", `"person": true`) + ")")
	}
	if !q.Since.IsZero() { // the times of the ledger are those of the database
		p.and("at >= " + p.of(q.Since.UTC()))
	}
	if !q.Until.IsZero() {
		p.and("at < " + p.of(q.Until.UTC()))
	}
	if !q.Before.At.IsZero() {
		at := p.of(q.Before.At.UTC())
		p.and("(at < " + at + " OR at = " + at + " AND " + d.byID + " < " + p.of(q.Before.ID) + ")")
	}
	for _, w := range q.Words {
		either := []string{p.contains("lower(CAST(who AS TEXT))", w.Word)}
		if len(w.Kinds) > 0 {
			either = append(either, in(&p, "kind", w.Kinds))
		}
		if len(w.Tickets) > 0 {
			either = append(either, in(&p, "ticket", w.Tickets))
		}
		p.and("(" + strings.Join(either, " OR ") + ")")
	}
	return list(ctx, d.db, `SELECT id, at, learned, project, ticket, kind, who, data, origin FROM ledger WHERE 1 = 1`+p.text.String()+` ORDER BY at DESC, `+d.byID+` DESC`+limited(q.Limit), p.args,
		func(scan func(...any) error) (e persistence.LedgerRow, err error) {
			err = scan(&e.ID, &e.At, &e.Learned, &e.Project, &e.Ticket, &e.Kind, &e.Who, &e.Data, &e.Origin)
			e.At, e.Learned = e.At.UTC(), e.Learned.UTC()
			return e, err
		})
}

func (d *DB) TeamIsCalled(ctx context.Context, was, now string) error {
	for _, table := range []string{"agent_past", "records"} {
		if _, err := d.db.ExecContext(ctx, `UPDATE `+table+` SET team = $1 WHERE team = $2`, now, was); err != nil {
			return fmt.Errorf("the history of a project with a new name: %w", err)
		}
	}
	return nil
}

// list reads all rows of an answer.
func list[T any](ctx context.Context, db *sql.DB, text string, args []any, of func(func(...any) error) (T, error)) (all []T, err error) {
	rows, err := db.QueryContext(ctx, text, args...)
	if err != nil {
		return nil, fmt.Errorf("the history: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		one, err := of(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("the history: %w", err)
		}
		all = append(all, one)
	}
	return all, rows.Err()
}
