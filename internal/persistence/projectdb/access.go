package projectdb

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Access reads all that is given besides the rows of the projects.
func (d *DB) Access(ctx context.Context) (all persistence.Access, err error) {
	for _, table := range []struct {
		sql string
		one func(*sql.Rows) error
	}{
		{`SELECT id, name, can, made_by, since FROM access_roles ORDER BY since, id`, func(rows *sql.Rows) error {
			var one persistence.AccessRole
			err := rows.Scan(&one.ID, &one.Name, &one.Can, &one.By, &one.Since)
			one.Since = one.Since.UTC()
			all.Roles = append(all.Roles, one)
			return err
		}},
		{`SELECT id, name, source, issuer, sent_as, made_by, since FROM access_groups ORDER BY since, id`, func(rows *sql.Rows) error {
			var one persistence.AccessGroup
			err := rows.Scan(&one.ID, &one.Name, &one.Source, &one.Issuer, &one.Sent, &one.By, &one.Since)
			one.Since = one.Since.UTC()
			all.Groups = append(all.Groups, one)
			return err
		}},
		{`SELECT group_id, person, added_by, since FROM access_members ORDER BY since, group_id, person`, func(rows *sql.Rows) error {
			var one persistence.AccessMember
			err := rows.Scan(&one.Group, &one.Person, &one.By, &one.Since)
			one.Since = one.Since.UTC()
			all.Members = append(all.Members, one)
			return err
		}},
		{`SELECT id, kind, who, role, scope, what, until, given_by, since FROM access_grants ORDER BY since, id`, func(rows *sql.Rows) error {
			var one persistence.AccessGrant
			var until sql.NullTime
			err := rows.Scan(&one.ID, &one.Kind, &one.Who, &one.Role, &one.Scope, &one.What, &until, &one.By, &one.Since)
			if one.Since = one.Since.UTC(); until.Valid {
				one.Until = until.Time.UTC()
			}
			all.Grants = append(all.Grants, one)
			return err
		}},
		{`SELECT person, made FROM access_sign_ins ORDER BY person`, func(rows *sql.Rows) error {
			var one persistence.AccessSignIn
			err := rows.Scan(&one.Person, &one.Made)
			one.Made = one.Made.UTC()
			all.SignIns = append(all.SignIns, one)
			return err
		}},
	} {
		if err := d.each(ctx, table.sql, table.one); err != nil {
			return persistence.Access{}, fmt.Errorf("what is given: %w", err)
		}
	}
	return all, nil
}

func (d *DB) each(ctx context.Context, query string, one func(*sql.Rows) error) error {
	rows, err := d.db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := one(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func putAccess(ctx context.Context, tx *sql.Tx, is persistence.AccessChange) error {
	now, gone := is.Now, is.Gone
	do := func(sql string, with ...any) error {
		_, err := tx.ExecContext(ctx, sql, with...)
		return err
	}
	// What goes, goes first: another one may get its name.
	if is.Whole {
		for _, all := range []string{`DELETE FROM access_members`, `DELETE FROM access_grants`, `DELETE FROM access_groups`, `DELETE FROM access_roles`, `DELETE FROM access_sign_ins`} {
			if err := do(all); err != nil {
				return err
			}
		}
	}
	for _, one := range gone.Members {
		if err := do(`DELETE FROM access_members WHERE group_id = $1 AND person = $2`, one.Group, one.Person); err != nil {
			return err
		}
	}
	for _, one := range gone.Grants {
		if err := do(`DELETE FROM access_grants WHERE id = $1`, one.ID); err != nil {
			return err
		}
	}
	for _, one := range gone.Groups {
		if err := do(`DELETE FROM access_groups WHERE id = $1`, one.ID); err != nil {
			return err
		}
	}
	for _, one := range gone.Roles {
		if err := do(`DELETE FROM access_roles WHERE id = $1`, one.ID); err != nil {
			return err
		}
	}
	for _, one := range gone.SignIns {
		if err := do(`DELETE FROM access_sign_ins WHERE person = $1`, one.Person); err != nil {
			return err
		}
	}
	for _, one := range now.Roles {
		if err := do(`INSERT INTO access_roles (id, name, can, made_by, since) VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (id) DO UPDATE SET name = excluded.name, can = excluded.can`, one.ID, one.Name, one.Can, one.By, one.Since.UTC()); err != nil {
			return err
		}
	}
	for _, one := range now.Groups {
		if err := do(`INSERT INTO access_groups (id, name, source, issuer, sent_as, made_by, since) VALUES ($1, $2, $3, $4, $5, $6, $7)
				ON CONFLICT (id) DO UPDATE SET name = excluded.name, sent_as = excluded.sent_as`, one.ID, one.Name, one.Source, one.Issuer, one.Sent, one.By, one.Since.UTC()); err != nil {
			return err
		}
	}
	for _, one := range now.Members {
		if err := do(`INSERT INTO access_members (group_id, person, added_by, since) VALUES ($1, $2, $3, $4)
				ON CONFLICT (group_id, person) DO NOTHING`, one.Group, one.Person, one.By, one.Since.UTC()); err != nil {
			return err
		}
	}
	for _, one := range now.Grants {
		if err := do(`INSERT INTO access_grants (id, kind, who, role, scope, what, until, given_by, since) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, who = excluded.who, role = excluded.role, scope = excluded.scope, what = excluded.what,
				until = excluded.until, given_by = excluded.given_by, since = excluded.since`,
			one.ID, one.Kind, one.Who, one.Role, one.Scope, one.What, orNull(one.Until), one.By, one.Since.UTC()); err != nil {
			return err
		}
	}
	for _, one := range now.SignIns {
		if err := do(`INSERT INTO access_sign_ins (person, made) VALUES ($1, $2) ON CONFLICT (person) DO UPDATE SET made = excluded.made`, one.Person, one.Made.UTC()); err != nil {
			return err
		}
	}
	return nil
}

func orNull(at time.Time) any {
	if at.IsZero() {
		return nil
	}
	return at.UTC()
}
