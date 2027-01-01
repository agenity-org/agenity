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

func (r *DesiredAgentRepository) Teams(ctx context.Context) ([]*persistence.Team, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT name, topology, canon_path, created_at, paused_by, paused_at FROM teams ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("postgres desired agents Teams: %w", err)
	}
	defer rows.Close()
	var out []*persistence.Team
	for rows.Next() {
		var t persistence.Team
		if err := rows.Scan(&t.Name, &t.Topology, &t.CanonPath, &t.CreatedAt, &t.PausedBy, &t.PausedAt); err != nil {
			return nil, fmt.Errorf("postgres desired agents Teams: %w", err)
		}
		out = append(out, &t)
	}
	return out, rows.Err()
}

func (r *DesiredAgentRepository) Change(ctx context.Context, change persistence.DesiredChange) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("postgres desired agents Change: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range change.RemoveAgents {
		if _, err := tx.ExecContext(ctx, `DELETE FROM desired_agents WHERE agent_id = $1`, id); err != nil {
			return fmt.Errorf("postgres desired agents Change: remove %q: %w", id, err)
		}
	}
	for _, name := range change.RemoveTeams {
		if _, err := tx.ExecContext(ctx, `DELETE FROM teams WHERE name = $1`, name); err != nil {
			return fmt.Errorf("postgres desired agents Change: remove the team %q: %w", name, err)
		}
	}
	for _, t := range change.SaveTeams {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO teams (name, topology, canon_path, created_at, updated_at, paused_by, paused_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)
			 ON CONFLICT(name) DO UPDATE SET
			     topology = excluded.topology,
			     canon_path = excluded.canon_path,
			     updated_at = excluded.updated_at,
			     paused_by = excluded.paused_by,
			     paused_at = excluded.paused_at`,
			t.Name, t.Topology, t.CanonPath, t.CreatedAt, time.Now().UTC(), t.PausedBy, t.PausedAt,
		); err != nil {
			return fmt.Errorf("postgres desired agents Change: save the team %q: %w", t.Name, err)
		}
	}
	if len(change.SaveAgents) > 1 { // one may get the name that another one had
		for _, a := range change.SaveAgents {
			if _, err := tx.ExecContext(ctx, `UPDATE desired_agents SET name = agent_id WHERE agent_id = $1`, a.AgentID); err != nil {
				return fmt.Errorf("postgres desired agents Change: free the name of %q: %w", a.Name, err)
			}
		}
	}
	for _, a := range change.SaveAgents {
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
			a.AgentID, a.Name, string(a.Spec), a.ConversationID, a.Attempts, a.LastError, a.CreatedAt, time.Now().UTC(),
		); err != nil {
			return fmt.Errorf("postgres desired agents Change: save %q: %w", a.Name, err)
		}
	}
	return tx.Commit()
}

var _ persistence.DesiredAgentRepository = (*DesiredAgentRepository)(nil)
