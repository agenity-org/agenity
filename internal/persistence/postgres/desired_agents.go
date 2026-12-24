package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// DesiredAgentRepository implements persistence.DesiredAgentRepository against
// PostgreSQL.
type DesiredAgentRepository struct {
	db *sql.DB
}

func NewDesiredAgentRepository(db *sql.DB) *DesiredAgentRepository {
	return &DesiredAgentRepository{db: db}
}

func (r *DesiredAgentRepository) List(ctx context.Context) ([]*persistence.DesiredAgent, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT agent_id, name, spec_json, conversation_id, attempts, last_error, created_at
		 FROM desired_agents ORDER BY created_at, agent_id`)
	if err != nil {
		return nil, fmt.Errorf("postgres desired agents List: %w", err)
	}
	defer rows.Close()
	var out []*persistence.DesiredAgent
	for rows.Next() {
		var a persistence.DesiredAgent
		if err := rows.Scan(&a.AgentID, &a.Name, &a.Spec, &a.ConversationID, &a.Attempts, &a.LastError, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("postgres desired agents List: %w", err)
		}
		out = append(out, &a)
	}
	return out, rows.Err()
}

func (r *DesiredAgentRepository) Change(ctx context.Context, save *persistence.DesiredAgent, remove ...string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("postgres desired agents Change: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range remove {
		if _, err := tx.ExecContext(ctx, `DELETE FROM desired_agents WHERE agent_id = $1`, id); err != nil {
			return fmt.Errorf("postgres desired agents Change: remove %q: %w", id, err)
		}
	}
	if save != nil {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO desired_agents (agent_id, name, spec_json, conversation_id, attempts, last_error, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			 ON CONFLICT(agent_id) DO UPDATE SET
			     name = excluded.name,
			     spec_json = excluded.spec_json,
			     conversation_id = excluded.conversation_id,
			     attempts = excluded.attempts,
			     last_error = excluded.last_error,
			     updated_at = excluded.updated_at`,
			save.AgentID, save.Name, string(save.Spec), save.ConversationID, save.Attempts, save.LastError, save.CreatedAt, time.Now().UTC(),
		); err != nil {
			return fmt.Errorf("postgres desired agents Change: save %q: %w", save.Name, err)
		}
	}
	return tx.Commit()
}

var _ persistence.DesiredAgentRepository = (*DesiredAgentRepository)(nil)
