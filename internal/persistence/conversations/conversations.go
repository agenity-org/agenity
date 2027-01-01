// Package conversations keeps what agents and Agenity said to each other (docs/adr/0041). The same
// statements hold for SQLite and PostgreSQL, so there is one repository for both.
package conversations

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Repository implements persistence.ConversationRepository.
type Repository struct{ db *sql.DB }

func New(db *sql.DB) *Repository { return &Repository{db: db} }

var _ persistence.ConversationRepository = (*Repository)(nil)

const columns = `id, agent, program, began, changed, last, heard, state`

func (r *Repository) Begin(ctx context.Context, c persistence.Conversation) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO conversations (id, agent, program, began, changed, state)
		VALUES ($1, $2, $3, $4, $4, $5) ON CONFLICT (id) DO NOTHING`,
		c.ID, c.Agent, c.Program, c.Began.UTC(), orEmpty(c.State))
	return wrap("Begin", err)
}

func (r *Repository) Get(ctx context.Context, id string) (*persistence.Conversation, error) {
	all, err := r.list(ctx, `SELECT `+columns+` FROM conversations WHERE id = $1`, id)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	return &all[0], nil
}

func (r *Repository) Goes(ctx context.Context, id, agent string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE conversations SET agent = $1 WHERE id = $2`, agent, id)
	return wrap("Goes", err)
}

func (r *Repository) Of(ctx context.Context, agent string) ([]persistence.Conversation, error) {
	return r.list(ctx, `SELECT `+columns+` FROM conversations WHERE agent = $1 ORDER BY began, id`, agent)
}

func (r *Repository) list(ctx context.Context, query string, args ...any) (all []persistence.Conversation, err error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap("read", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c persistence.Conversation
		if err := rows.Scan(&c.ID, &c.Agent, &c.Program, &c.Began, &c.Changed, &c.Last, &c.Heard, &c.State); err != nil {
			return nil, wrap("read", err)
		}
		c.Began, c.Changed = c.Began.UTC(), c.Changed.UTC()
		all = append(all, c)
	}
	return all, wrap("read", rows.Err())
}

func (r *Repository) Append(ctx context.Context, id string, state []byte, events []persistence.ConversationEvent) ([]persistence.ConversationEvent, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, wrap("Append", err)
	}
	defer func() { _ = tx.Rollback() }()
	// This holds the row until the end, so two writers cannot give the same number.
	var last int64
	err = tx.QueryRowContext(ctx, `UPDATE conversations SET changed = $1, state = $2 WHERE id = $3 RETURNING last`,
		time.Now().UTC(), orEmpty(state), id).Scan(&last)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("conversations Append: there is no conversation %q", id)
	} else if err != nil {
		return nil, wrap("Append", err)
	}
	var added []persistence.ConversationEvent
	if len(events) > 0 {
		add, err := tx.PrepareContext(ctx, `INSERT INTO conversation_events (conversation, n, id, at, kind, turn, about, who, text, size, data)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) ON CONFLICT (conversation, id) DO NOTHING`)
		if err != nil {
			return nil, wrap("Append", err)
		}
		defer add.Close()
		for _, e := range events {
			done, err := add.ExecContext(ctx, id, last+1, e.ID, e.At.UTC(), e.Kind, e.Turn, e.About, orEmpty(e.Who), e.Text, len(e.Text), orEmpty(e.Data))
			if err != nil {
				return nil, wrap("Append "+e.ID, err)
			}
			if n, err := done.RowsAffected(); err != nil {
				return nil, wrap("Append", err)
			} else if n == 0 {
				continue
			}
			last++
			e.Conversation, e.N = id, last
			added = append(added, e)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE conversations SET last = $1 WHERE id = $2`, last, id); err != nil {
			return nil, wrap("Append", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, wrap("Append", err)
	}
	return added, nil
}

func (r *Repository) Read(ctx context.Context, id string, after int64, limit int) ([]persistence.ConversationEvent, error) {
	return r.read(ctx, id, `n > $2 ORDER BY n LIMIT $3`, after, cmp.Or(limit, 1000))
}

func (r *Repository) Find(ctx context.Context, id, event string) (*persistence.ConversationEvent, error) {
	all, err := r.read(ctx, id, `id = $2`, event)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	return &all[0], nil
}

func (r *Repository) read(ctx context.Context, id, where string, args ...any) (all []persistence.ConversationEvent, err error) {
	rows, err := r.db.QueryContext(ctx, `SELECT n, id, at, kind, turn, about, who, text, data FROM conversation_events
		WHERE conversation = $1 AND `+where, append([]any{id}, args...)...)
	if err != nil {
		return nil, wrap("Read", err)
	}
	defer rows.Close()
	for rows.Next() {
		e := persistence.ConversationEvent{Conversation: id}
		if err := rows.Scan(&e.N, &e.ID, &e.At, &e.Kind, &e.Turn, &e.About, &e.Who, &e.Text, &e.Data); err != nil {
			return nil, wrap("Read", err)
		}
		e.At = e.At.UTC()
		all = append(all, e)
	}
	return all, wrap("Read", rows.Err())
}

func (r *Repository) Sizes(ctx context.Context, id string, kinds ...string) (map[string]int64, error) {
	all := map[string]int64{}
	for _, kind := range kinds {
		if err := r.sizes(ctx, id, kind, all); err != nil {
			return nil, err
		}
	}
	return all, nil
}

func (r *Repository) sizes(ctx context.Context, id, kind string, all map[string]int64) error {
	rows, err := r.db.QueryContext(ctx, `SELECT about, SUM(size) FROM conversation_events
		WHERE conversation = $1 AND kind = $2 GROUP BY about`, id, kind)
	if err != nil {
		return wrap("Sizes", err)
	}
	defer rows.Close()
	for rows.Next() {
		var about string
		var size int64
		if err := rows.Scan(&about, &size); err != nil {
			return wrap("Sizes", err)
		}
		all[about] += size
	}
	return wrap("Sizes", rows.Err())
}

func (r *Repository) Heard(ctx context.Context, id string, n int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE conversations SET heard = $1 WHERE id = $2 AND heard < $1`, n, id)
	return wrap("Heard", err)
}

func orEmpty(json []byte) string {
	if len(json) == 0 {
		return "{}"
	}
	return string(json)
}

func wrap(what string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("conversations %s: %w", what, err)
}
