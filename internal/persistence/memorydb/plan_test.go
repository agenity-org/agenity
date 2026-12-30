package memorydb

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/migrate"
)

// A plan that goes through a table and looks at each row.
var whole = regexp.MustCompile(`Seq Scan on memory_(passages|relations)|_pkey on [^\n]*\n\s+Filter|BitmapAnd`)

// PostgreSQL makes one plan for all uses of a prepared statement, and knows neither the words nor how
// many rows are wanted. It must take the index of the words and of the relations also then, whatever it
// has counted before. With a plan that goes through the table a question took five seconds.
func TestPostgreSQLTakesTheIndexWithoutKnowingTheWords(t *testing.T) {
	dsn := os.Getenv("AGENITY_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("AGENITY_TEST_POSTGRES names no PostgreSQL")
	}
	db := ownDatabase(t, dsn)
	do := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(t.Context(), q, args...); err != nil {
			t.Fatalf("%.80s: %v", q, err)
		}
	}
	for _, table := range []string{"memory_sources", "memory_passages", "memory_relations"} {
		do(`ALTER TABLE ` + table + ` SET (autovacuum_enabled = false)`) // so that it counts only when the test says so
	}
	do(`INSERT INTO memory_readers (project, who) VALUES ('p', '*'), ('p', 'ada'), ('p', 'bob')`)
	fill := func(from, to int) {
		do(`INSERT INTO memory_sources (project, address, readers, kind, title, changed, learned)
			SELECT 'p', 'file:' || i, 1 + i % 3, 'text', 't', now(), now() FROM generate_series($1::int, $2::int) i`, from, to)
		do(`INSERT INTO memory_passages (source, readers, nr, place, head, body, terms, size)
			SELECT i, 1 + i % 3, nr, '', '', repeat('some words ', 40), setword || CASE nr % 2 WHEN 0 THEN ' often ' ELSE ' ' END || (SELECT string_agg('w' || (i * 7919 + nr * 104729 + k * k * 31) % 9973, ' ') FROM generate_series(1, 60) k), 60
			FROM generate_series($1::int, $2::int) i, generate_series(1, 10) nr, LATERAL (SELECT 'x' || (1 + i % 3) AS setword) s`, from, to)
		do(`INSERT INTO memory_relations (source, readers, kind, place, quote, target, made_by, state)
			SELECT i, 1 + i % 3, 'names', '', 'See it.', 'file:' || (i * 31 + n) % 1500, 'rule', 'found' FROM generate_series($1::int, $2::int) i, generate_series(1, 100) n`, from, to)
	}
	count := func() { do(`ANALYZE memory_sources, memory_passages, memory_relations`) }

	d := &DB{db: db, postgres: true}
	var some []int64 // as many as a question asks about at once
	for i := range int64(30) {
		some = append(some, 3+i*49)
	}
	plans := func(when string) {
		t.Helper()
		find, a := d.find("('w17' | 'w4711')", []int64{1, 2}, 300)
		takes(t, db, when+", words", find, a, "idx_memory_index")
		often, a := d.find("('often')", []int64{1, 2}, 300)
		takes(t, db, when+", a word in each second text", often, a, "idx_memory_index")
		of, a := d.relations([]int64{1, 2}, persistence.MemoryRelationQuery{Of: some, Limit: 3000})
		takes(t, db, when+", what they name", of, a, "idx_memory_relations_source")
		to, a := d.relations([]int64{1, 2}, persistence.MemoryRelationQuery{To: []string{"file:7"}, Limit: 3000})
		takes(t, db, when+", what names it", to, a, "idx_memory_relations_target")
	}
	fill(1, 50)
	plans("nothing counted")
	count()
	fill(51, 1500)
	plans("counted at the beginning")
	count()
	plans("all counted")
}

// takes says whether the plan for all words uses this index, and reads no table as a whole.
func takes(t *testing.T, db *sql.DB, what, q string, a args, index string) {
	t.Helper()
	c, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	values := make([]string, len(a))
	for i, v := range a {
		values[i] = "'" + strings.ReplaceAll(fmt.Sprint(v), "'", "''") + "'"
	}
	do := func(q string) {
		if _, err := c.ExecContext(t.Context(), q); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	do(`PREPARE asked AS ` + q)
	for _, mode := range []string{"force_generic_plan", "force_custom_plan"} {
		do(`SET plan_cache_mode = ` + mode)
		plan, err := lines(t.Context(), c, `EXPLAIN EXECUTE asked(`+strings.Join(values, ", ")+`)`)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if !strings.Contains(plan, index) || whole.MatchString(plan) {
			t.Errorf("%s, %s:\n%s", what, mode, plan)
		}
	}
	do(`DEALLOCATE asked`)
}

func lines(ctx context.Context, c *sql.Conn, q string) (string, error) {
	rows, err := c.QueryContext(ctx, q)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var all []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return "", err
		}
		all = append(all, line)
	}
	return strings.Join(all, "\n"), rows.Err()
}

func ownDatabase(t *testing.T, dsn string) *sql.DB {
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("plans_%d", time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE DATABASE ` + name); err != nil {
		t.Fatal(err)
	}
	begin, query, _ := strings.Cut(dsn, "?")
	db, err := sql.Open("pgx", begin[:strings.LastIndex(begin, "/")+1]+name+"?"+query)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		_, _ = admin.Exec(`DROP DATABASE ` + name + ` WITH (FORCE)`)
		_ = admin.Close()
	})
	if err := migrate.Run(t.Context(), db, "postgres"); err != nil {
		t.Fatal(err)
	}
	return db
}
