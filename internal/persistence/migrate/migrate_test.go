package migrate

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// TestRun_SQLite_AppliesAndIdempotent applies the SQLite schema against
// an in-memory database and verifies (a) all 13 entity tables exist,
// (b) Run is idempotent (calling twice doesn't error or double-apply).
//
// Refs #208.
func TestRun_SQLite_AppliesAndIdempotent(t *testing.T) {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer db.Close()

	ctx := context.Background()

	// First Run — applies migrations.
	if err := Run(ctx, db, "sqlite"); err != nil {
		t.Fatalf("Run (first): %v", err)
	}

	// Verify all 13 entity tables exist.
	wantTables := []string{
		"sessions", "skills", "agents", "canon", "keychain",
		"templates", "auth_secrets", "events", "rbac_grants",
		"tasks", "push_notification_configs", "agent_cards",
		"accounts",
		// + the bookkeeping table
		"chepherd_schema_migrations",
	}
	for _, table := range wantTables {
		var name string
		err := db.QueryRowContext(ctx,
			`SELECT name FROM sqlite_master WHERE type='table' AND name=$1`,
			table,
		).Scan(&name)
		if err != nil {
			t.Errorf("table %q missing: %v", table, err)
		}
	}

	// Second Run — idempotent.
	if err := Run(ctx, db, "sqlite"); err != nil {
		t.Fatalf("Run (second): %v", err)
	}

	// Bookkeeping should have exactly one row per migration file.
	var applied int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM chepherd_schema_migrations`,
	).Scan(&applied); err != nil {
		t.Fatalf("count bookkeeping: %v", err)
	}
	// Every *.sqlite.sql file should be applied once.
	wantApplied := len(wantTables) // bookkeeping table is always there; both 001 + 002 contribute to entity tables
	// Count migration files directly to validate idempotent re-apply.
	files, _ := listMigrationFiles("sqlite")
	if applied != len(files) {
		t.Errorf("applied count = %d, want %d (one per .sqlite.sql migration file)", applied, len(files))
	}
	_ = wantApplied
}

func TestRun_UnsupportedDialect(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, _ := sql.Open("sqlite", "file:"+dbPath)
	defer db.Close()

	if err := Run(context.Background(), db, "mysql"); err == nil {
		t.Fatal("Run(mysql): want error, got nil")
	}
}

// A state folder of the version before opens and gets the new tables. The version
// before then opens it again: it skips what it knows, and does not mind a
// migration that it does not know.
func TestTheVersionBeforeAndThisOneShareADatabase(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tables := func() (n int) {
		if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name IN ('desired_agents', 'teams')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	exec := func(q string) {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := Run(ctx, db, "sqlite"); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO sessions (session_id, state_json, updated_at) VALUES ('a-1', '{"name":"a"}', '2026-12-01')`)
	// As earlier versions left it: one knew the agents and no teams, 0.9.9 neither.
	for _, before := range [][2]string{{"teams", "008"}, {"desired_agents", "007"}} {
		exec(`DROP TABLE ` + before[0])
		exec(`DELETE FROM chepherd_schema_migrations WHERE filename LIKE '` + before[1] + `%'`)
		if err := Run(ctx, db, "sqlite"); err != nil || tables() != 2 {
			t.Fatalf("the database before %s: %v, %d tables", before[1], err, tables())
		}
	}
	// The other way round: this database has a migration that nobody here knows.
	exec(`INSERT INTO chepherd_schema_migrations (filename) VALUES ('999_later.sqlite.sql')`)
	if err := Run(ctx, db, "sqlite"); err != nil {
		t.Errorf("a database of a later version: %v", err)
	}
	var kept int
	if err := db.QueryRow(`SELECT count(*) FROM sessions`).Scan(&kept); err != nil || kept != 1 {
		t.Errorf("%d sessions are left, %v", kept, err)
	}
}

// What a person wrote before this version stays, and is not taken for the answer of an agent.
func TestTheMessagesOfTheVersionBeforeStay(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	run := func(q string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := Run(ctx, db, "sqlite"); err != nil {
		t.Fatal(err)
	}
	run(`ALTER TABLE channel_messages DROP COLUMN author_id`)
	run(`ALTER TABLE channel_messages DROP COLUMN person`)
	run(`DELETE FROM chepherd_schema_migrations WHERE filename LIKE '009%' OR filename LIKE '011%'`)
	run(`INSERT INTO channels (id, name, created_at) VALUES ('c', '#one', '2026-12-01')`)
	before := `INSERT INTO channel_messages (id, channel_id, author, body, mentions, task_id, created_at) VALUES `
	run(before + `('m', 'c', 'operator', 'hello', '[]', '', '2026-12-01')`)
	if err := Run(ctx, db, "sqlite"); err != nil {
		t.Fatal(err)
	}
	run(before + `('n', 'c', 'operator', 'the version before runs again', '[]', '', '2026-12-02')`)
	var kept int
	if err := db.QueryRow(`SELECT count(*) FROM channel_messages WHERE author_id = '' AND person = ''`).Scan(&kept); err != nil || kept != 2 {
		t.Errorf("%d messages are there, %v", kept, err)
	}
}

// Who was in a project before there were roles of one's own (docs/adr/0076) is in it afterwards, with the same rights and nothing more.
// The groups of the version before are all there after the step that says which service has named them, and two services have one name.
func TestTheGroupsOfTheVersionBeforeStay(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	run := func(q string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := Run(ctx, db, "sqlite"); err != nil {
		t.Fatal(err)
	}
	for _, one := range []string{"access_roles", "access_groups", "access_members", "access_grants", "access_sign_ins"} {
		run(`DROP TABLE ` + one)
	}
	before, err := schemaFS.ReadFile("054_access.sqlite.sql")
	if err != nil {
		t.Fatal(err)
	}
	run(string(before))
	run(`DELETE FROM chepherd_schema_migrations WHERE filename LIKE '058%'`)
	old := `INSERT INTO access_groups (id, name, source, made_by, since) VALUES `
	run(old + `('g-1', 'Design', 'here', 'p-1', '2026-12-01'), ('g-2', 'Design', 'sign-in', '-', '2026-12-02')`)
	run(`INSERT INTO access_members (group_id, person, added_by, since) VALUES ('g-2', 'p-2', '-', '2026-12-02')`)
	if err := Run(ctx, db, "sqlite"); err != nil {
		t.Fatal(err)
	}
	var is string
	if err := db.QueryRow(`SELECT (SELECT group_concat(id||'|'||name||'|'||source||'|'||made_by||'|'||issuer||'|'||sent_as, ' ') FROM (SELECT * FROM access_groups ORDER BY id)) ||
		' ' || (SELECT group_concat(group_id||'|'||person) FROM access_members)`).Scan(&is); err != nil || is != "g-1|Design|here|p-1|| g-2|Design|sign-in|-|| g-2|p-2" {
		t.Errorf("after the step there is %q, %v", is, err)
	}
	run(`INSERT INTO access_groups (id, name, source, issuer, made_by, since) VALUES ('g-3', 'Design', 'sign-in', 'https://service.example', '-', '2026-12-03')`)
	run(old + `('g-4', 'Sales', 'here', 'p-1', '2026-12-04')`) // the version before runs again
	if _, err := db.ExecContext(ctx, old+`('g-5', 'Design', 'here', 'p-1', '2026-12-05')`); err == nil {
		t.Error("two groups that are kept here have one name")
	}
}

func TestThePeopleOfTheVersionBeforeStay(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	run := func(q string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	reads := func(q string) (is string) {
		t.Helper()
		if err := db.QueryRow(q).Scan(&is); err != nil {
			t.Fatal(err)
		}
		return is
	}
	if err := Run(ctx, db, "sqlite"); err != nil {
		t.Fatal(err)
	}
	tables := []string{"access_roles", "access_groups", "access_members", "access_grants", "access_sign_ins"}
	for _, one := range tables {
		run(`DROP TABLE ` + one)
	}
	run(`DELETE FROM chepherd_schema_migrations WHERE filename LIKE '054%'`)
	before := `INSERT INTO project_people (project, kind, who, may, let_in, since) VALUES `
	run(before + `('shop', 'person', '', 'owns', '-', '2026-12-01'), ('shop', 'person', 'p-1', 'orders', '', '2026-12-02'), ('boat', 'mail', 'eve@example.org', 'looks', 'p-1', '2026-12-03')`)
	run(`INSERT INTO project_people_changes (id, project, kind, who, was, now_may, changed_by, why, at) VALUES ('1', 'shop', 'person', 'p-1', '', 'orders', '', '', '2026-12-02')`)
	all := `SELECT (SELECT group_concat(project||'|'||kind||'|'||who||'|'||may||'|'||let_in||'|'||since, ' ') FROM (SELECT * FROM project_people ORDER BY project, kind, who)) ||
		(SELECT group_concat(id||'|'||project||'|'||who||'|'||was||'|'||now_may||'|'||at, ' ') FROM project_people_changes)`
	was := reads(all)
	if err := Run(ctx, db, "sqlite"); err != nil {
		t.Fatal(err)
	}
	if is := reads(all); is != was {
		t.Errorf("after the step there is %q, and before it was %q", is, was)
	}
	for _, one := range tables {
		if n := reads(`SELECT count(*) FROM ` + one); n != "0" {
			t.Errorf("the step gives something that nobody has given: %s has %s rows", one, n)
		}
	}
	run(before + `('boat', 'person', 'p-2', 'orders', '', '2026-12-04')`) // the version before runs again
}
