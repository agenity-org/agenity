// Package projectdb keeps who may do what in a project. Its SQL is the same in SQLite and PostgreSQL.
package projectdb

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// DB implements persistence.ProjectPeopleRepository.
type DB struct{ db *sql.DB }

func New(db *sql.DB) *DB { return &DB{db} }

var _ persistence.ProjectPeopleRepository = (*DB)(nil)

func (d *DB) All(ctx context.Context) ([]persistence.ProjectPerson, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT project, kind, who, may, let_in, since FROM project_people ORDER BY project, since, kind, who`)
	if err != nil {
		return nil, fmt.Errorf("the people of the projects: %w", err)
	}
	defer rows.Close()
	var all []persistence.ProjectPerson
	for rows.Next() {
		var one persistence.ProjectPerson
		if err := rows.Scan(&one.Project, &one.Kind, &one.Who, &one.May, &one.By, &one.Since); err != nil {
			return nil, fmt.Errorf("the people of the projects: %w", err)
		}
		one.Since = one.Since.UTC()
		all = append(all, one)
	}
	return all, rows.Err()
}

func (d *DB) Put(ctx context.Context, projects map[string][]persistence.ProjectPerson, changes []persistence.ProjectChange, given ...persistence.AccessChange) error {
	return d.do(ctx, func(tx *sql.Tx) error {
		for project, all := range projects {
			if _, err := tx.ExecContext(ctx, `DELETE FROM project_people WHERE project = $1`, project); err != nil {
				return err
			}
			for _, one := range all {
				if _, err := tx.ExecContext(ctx, `INSERT INTO project_people (project, kind, who, may, let_in, since) VALUES ($1, $2, $3, $4, $5, $6)`,
					project, one.Kind, one.Who, one.May, one.By, one.Since.UTC()); err != nil {
					return err
				}
			}
		}
		for _, one := range changes {
			if _, err := tx.ExecContext(ctx, `INSERT INTO project_people_changes (id, project, kind, who, was, now_may, changed_by, why, at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				ON CONFLICT (id) DO NOTHING`,
				one.ID, one.Project, one.Kind, one.Who, one.Was, one.Now, one.By, one.Why, one.At.UTC()); err != nil {
				return err
			}
		}
		for _, one := range given {
			if err := putAccess(ctx, tx, one); err != nil {
				return err
			}
		}
		return nil
	})
}

func (d *DB) Changes(ctx context.Context, project string, most int) ([]persistence.ProjectChange, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT id, project, kind, who, was, now_may, changed_by, why, at FROM project_people_changes
		WHERE project = $1 ORDER BY at DESC, id LIMIT $2`, project, most)
	if err != nil {
		return nil, fmt.Errorf("the changes in a project: %w", err)
	}
	defer rows.Close()
	var all []persistence.ProjectChange
	for rows.Next() {
		var one persistence.ProjectChange
		if err := rows.Scan(&one.ID, &one.Project, &one.Kind, &one.Who, &one.Was, &one.Now, &one.By, &one.Why, &one.At); err != nil {
			return nil, fmt.Errorf("the changes in a project: %w", err)
		}
		one.At = one.At.UTC()
		all = append(all, one)
	}
	return all, rows.Err()
}

func (d *DB) Rename(ctx context.Context, was, now string) error {
	return d.do(ctx, func(tx *sql.Tx) error {
		for _, change := range []struct {
			sql  string
			with []any
		}{
			{`DELETE FROM project_people WHERE project = $1`, []any{now}},
			{`INSERT INTO project_people (project, kind, who, may, let_in, since)
				SELECT CAST($1 AS TEXT), kind, who, may, let_in, since FROM project_people WHERE project = $2`, []any{now, was}},
			{`DELETE FROM project_people WHERE project = $1 AND (may <> 'owns' OR kind <> 'person')`, []any{was}},
			{`UPDATE project_looks SET project = $1 WHERE project = $2`, []any{now, was}},
			{`UPDATE project_people_changes SET project = $1 WHERE project = $2`, []any{now, was}},
			{`DELETE FROM access_grants WHERE scope = 'project' AND what = $1`, []any{now}},
			{`UPDATE access_grants SET what = $1 WHERE scope = 'project' AND what = $2`, []any{now, was}},
		} {
			if _, err := tx.ExecContext(ctx, change.sql, change.with...); err != nil {
				return err
			}
		}
		return nil
	})
}

func (d *DB) Look(ctx context.Context, is persistence.ProjectLook) error {
	return d.do(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO project_looks (id, project, person, why, at, until) VALUES ($1, $2, $3, $4, $5, $6)`,
			is.ID, is.Project, is.Person, is.Why, is.At.UTC(), is.Until.UTC())
		return err
	})
}

func (d *DB) LooksEnd(ctx context.Context, ids []string, at time.Time) error {
	return d.do(ctx, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, `UPDATE project_looks SET until = $1 WHERE id = $2 AND until > $1`, at.UTC(), id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (d *DB) Looks(ctx context.Context, project string, after time.Time) ([]persistence.ProjectLook, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT id, project, person, why, at, until FROM project_looks
		WHERE until > $1 AND (project = $2 OR $2 = '') ORDER BY at DESC, id`, after.UTC(), project)
	if err != nil {
		return nil, fmt.Errorf("the looks into projects: %w", err)
	}
	defer rows.Close()
	var all []persistence.ProjectLook
	for rows.Next() {
		var one persistence.ProjectLook
		if err := rows.Scan(&one.ID, &one.Project, &one.Person, &one.Why, &one.At, &one.Until); err != nil {
			return nil, fmt.Errorf("the looks into projects: %w", err)
		}
		one.At, one.Until = one.At.UTC(), one.Until.UTC()
		all = append(all, one)
	}
	return all, rows.Err()
}

func (d *DB) do(ctx context.Context, all func(*sql.Tx) error) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("the people of a project are not written down: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := all(tx); err != nil {
		return fmt.Errorf("the people of a project are not written down: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("the people of a project are not written down: %w", err)
	}
	return nil
}
