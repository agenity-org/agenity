package memory_test

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/memory/vectors"
	"github.com/agenity-org/agenity/internal/persistence"
)

// aPgvector is a real one. It is there when the test runs with a PostgreSQL (with-postgres).
func aPgvector(t testing.TB) *vectors.Store { t.Helper(); return pgvectorIn(t, "") }

// pgvectorIn is another database there.
func pgvectorIn(t testing.TB, database string) *vectors.Store {
	t.Helper()
	dsn := os.Getenv("AGENITY_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("AGENITY_TEST_POSTGRES is the address of a PostgreSQL with pgvector")
	}
	at, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	o := vectors.Options{}
	if password, has := at.User.Password(); has {
		o.Password = filepath.Join(t.TempDir(), "password")
		if err := os.WriteFile(o.Password, []byte(password+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		at.User = url.User(at.User.Username())
	}
	if database != "" {
		at.Path = "/" + database
	}
	o.Address = at.String()
	s, err := vectors.Open(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// Several Agenities can share one PostgreSQL, and come to a new one at the same moment.
func TestSeveralMakeRoomInAPgvectorAtOnce(t *testing.T) {
	aPgvector(t) // or this is skipped
	db, err := pgx.Connect(t.Context(), os.Getenv("AGENITY_TEST_POSTGRES"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close(context.Background()) }()
	for n := range 5 {
		name := fmt.Sprintf("agenity_at_once_%d", n)
		if _, err := db.Exec(t.Context(), "CREATE DATABASE "+name); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if db, err := pgx.Connect(context.Background(), os.Getenv("AGENITY_TEST_POSTGRES")); err == nil {
				_, _ = db.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
				_ = db.Close(context.Background())
			}
		})
		var all sync.WaitGroup
		for i := range 6 {
			s := pgvectorIn(t, name)
			all.Go(func() {
				if _, err := s.Begin(t.Context(), fmt.Sprintf("index-%d", i%2)); err != nil {
					t.Errorf("number %d: %v", i, err)
				}
			})
		}
		all.Wait()
	}
}

func TestPgvectorAnswersInAnotherLanguage(t *testing.T) {
	pg := aPgvector(t)
	memory.InBoth(t, func(t *testing.T, store persistence.Store) {
		r := memory.NewRepo(t)
		r.Commit("docs: all of it", map[string]string{
			"docs/lease.md":  "# Lease\n\n## Repairs\n\nThe landlord repairs the roof at his own cost, and nobody else touches it before he has seen it.\n",
			"docs/supply.md": "# Supply\n\nThe flour costs 41 dirhams for each sack that the mill brings to the bakery in the morning.\n",
		})
		first := memory.KeeperWith(store, r)
		first.MustRead(t, memory.Shop)
		k := first.WithMeaning(pg, memory.FewWords)
		k.MustRead(t, memory.Shop)
		k.FillNow(t)
		who := memory.Reader{Project: memory.Shop}
		meant := func(words string) (ids []string) {
			t.Helper()
			a, err := k.Search(t.Context(), who, memory.Question{Words: words})
			if err != nil || slices.ContainsFunc(a.Silent, func(s memory.Silent) bool { return s.Source == memory.Meaning }) {
				t.Fatalf("%v, %v", err, a.Silent)
			}
			for _, h := range a.Meant {
				ids = append(ids, h.ID)
			}
			return ids
		}
		const roof, flour = "Wer repariert das Dach?", "Was kostet das Mehl?"
		if is := meant(roof); len(is) != 1 || !strings.Contains(is[0], "docs/lease.md") {
			t.Errorf("the roof: %v", is)
		}
		r.Commit("docs: no lease", map[string]string{"docs/lease.md": ""})
		k.MustRead(t, memory.Shop)
		k.FillNow(t)
		if is := meant(roof); len(is) != 0 {
			t.Errorf("a document that is taken away is there still: %v", is)
		}
		// Somebody empties the store: it is filled once more.
		if err := pg.Drop(t.Context(), k.MeaningIndex()); err != nil {
			t.Fatal(err)
		}
		if _, err := pg.Near(t.Context(), memory.Near{Index: k.MeaningIndex(), Project: memory.Shop, Like: []float32{1}, Limit: 1}); err == nil {
			t.Error("an index that is not there answers that there is nothing")
		}
		k.FillNow(t)
		if is := meant(flour); len(is) != 1 {
			t.Errorf("filled once more: %v", is)
		}
	})
}

// pgvector gives the same passages as comparing all of them one by one, for whatever is asked and whoever asks.
func TestPgvectorIsExact(t *testing.T) {
	pg, all := aPgvector(t), memory.NewInMemory()
	luck := rand.New(rand.NewPCG(4, 5))
	row := func() []float32 {
		like, long := make([]float32, 256), 0.0
		for i := range like {
			like[i] = float32(luck.NormFloat64())
			long += float64(like[i]) * float64(like[i])
		}
		for i := range like {
			like[i] = float32(float64(like[i]) / math.Sqrt(long))
		}
		return like
	}
	const index = "the test of the exact one"
	_ = pg.Drop(t.Context(), index)
	t.Cleanup(func() { _ = pg.Drop(t.Context(), index) })
	homes := []memory.MeaningHome{pg, all}
	take := func(upTo int64, put, gone []memory.Held) {
		t.Helper()
		for _, h := range homes {
			if err := h.Take(t.Context(), index, upTo, put, gone); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, h := range homes {
		if upTo, err := h.Begin(t.Context(), index); err != nil || upTo != 0 {
			t.Fatal(upTo, err)
		}
	}
	kinds, projects := []string{memory.Text, memory.Decision, memory.Ticket}, []string{"a/b", "a/c"}
	var held []memory.Held
	for i := range int64(400) {
		h := memory.Held{Project: projects[i%2], Address: "file:docs/" + string(rune('a'+i%26)) + strings.Repeat("x", int(i/26)) + ".md", Source: i, Set: i % 5, Kind: kinds[luck.IntN(3)]}
		for j := range int64(luck.IntN(6)) {
			h.Means = append(h.Means, memory.Means{Passage: i*10 + j, Like: row()})
		}
		held = append(held, h)
	}
	take(400, held, nil)
	take(300, held[:50], nil) // the same once more, and later than what came after it
	take(410, nil, held[50:80])
	for i := range held[100:140] { // they were read again
		h := &held[100+i]
		h.Source, h.Means = h.Source+1000, []memory.Means{{Passage: 100000 + int64(i), Like: row()}}
	}
	take(420, held[100:140], nil)
	some := func(most int) (ids []int64) {
		for range luck.IntN(most + 1) {
			ids = append(ids, luck.Int64N(400))
		}
		return ids
	}
	found := 0
	for range 200 {
		q := memory.Near{Index: index, Project: projects[luck.IntN(2)], Like: row(), Kinds: kinds[:1+luck.IntN(3)], Limit: 1 + luck.IntN(60)}
		for s := range int64(5) {
			if luck.IntN(2) == 0 {
				q.Seen.Sets = append(q.Seen.Sets, s)
			}
		}
		q.Seen.May, q.Seen.Not = some(40), some(40)
		is, err := pg.Near(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		want, _ := all.Near(t.Context(), q)
		found += len(want)
		if len(is) != len(want) {
			t.Fatalf("%d passages, want %d", len(is), len(want))
		}
		for i := range is { // it keeps numbers of 16 bits, so two that are equally near can change their places
			if math.Abs(is[i].How-want[i].How) > 1e-3 || slices.Contains(q.Seen.Not, is[i].Source) {
				t.Fatalf("number %d is %+v, want %+v", i, is[i], want[i])
			}
		}
	}
	if found < 2000 {
		t.Errorf("only %d passages were compared", found)
	}
	if upTo, err := pg.Begin(t.Context(), index); err != nil || upTo != 420 {
		t.Errorf("it has everything up to %d, %v; want 420", upTo, err)
	}
}

// How long pgvector takes when it compares every passage, and how much room they need: 18 passages for each document, as the
// documents of our own that were counted had. It runs only when somebody wants to know (AGENITY_MEANING_SIZE=1000,10000,50000). The
// numbers stand in docs/adr/0061.
func TestPgvectorWithManyPassages(t *testing.T) {
	sizes := os.Getenv("AGENITY_MEANING_SIZE")
	if sizes == "" {
		t.Skip("AGENITY_MEANING_SIZE=1000,10000,50000 measures it")
	}
	pg, luck := aPgvector(t), rand.New(rand.NewPCG(6, 7))
	row := func() []float32 {
		like := make([]float32, 256)
		for i := range like {
			like[i] = float32(luck.NormFloat64()) / 16
		}
		return like
	}
	for size := range strings.SplitSeq(sizes, ",") {
		documents, err := strconv.Atoi(size)
		if err != nil {
			t.Fatal(err)
		}
		index := "many " + size
		if _, err := pg.Begin(t.Context(), index); err != nil {
			t.Fatal(err)
		}
		begin := time.Now()
		for i := 0; i < documents; i += 100 {
			var held []memory.Held
			for n := range int64(100) {
				id := int64(i) + n
				h := memory.Held{Project: "a/b", Address: "file:docs/" + strconv.FormatInt(id, 10) + ".md", Source: id, Set: id % 5, Kind: memory.Text}
				for j := range int64(18) {
					h.Means = append(h.Means, memory.Means{Passage: id*20 + j, Like: row()})
				}
				held = append(held, h)
			}
			if err := pg.Take(t.Context(), index, int64(i+100), held, nil); err != nil {
				t.Fatal(err)
			}
		}
		filled := time.Since(begin)
		begin = time.Now()
		if upTo, err := pg.Begin(t.Context(), index); err != nil || upTo == 0 {
			t.Fatal(upTo, err)
		}
		t.Logf("%d documents: it looks in %v whether all of it is there", documents, time.Since(begin).Round(100*time.Microsecond))
		for _, sets := range [][]int64{{0, 1, 2, 3, 4}, {3}} {
			var took []time.Duration
			for range 100 {
				q := memory.Near{Index: index, Project: "a/b", Like: row(), Kinds: []string{memory.Text}, Seen: memory.Seen{Sets: sets}, Limit: 60}
				begin := time.Now()
				if is, err := pg.Near(t.Context(), q); err != nil || len(is) != 60 {
					t.Fatalf("%d, %v", len(is), err)
				}
				took = append(took, time.Since(begin))
			}
			slices.Sort(took)
			t.Logf("%d documents, %d passages, filled in %v, whoever asks may have %d of 5: middle %v, 95 of 100 below %v, longest %v", documents, documents*18, filled.Round(time.Millisecond), len(sets),
				took[50].Round(100*time.Microsecond), took[95].Round(100*time.Microsecond), took[99].Round(100*time.Microsecond))
		}
		if err := pg.Drop(t.Context(), index); err != nil {
			t.Fatal(err)
		}
	}
}

// SQLite gives the number of a passage that is gone to another one. While pgvector was away that can come in another order.
func TestPgvectorGetsANumberAgain(t *testing.T) {
	pg := aPgvector(t)
	r := memory.NewRepo(t)
	r.Commit("docs: a", map[string]string{"docs/a.md": "# A\n\nThe flour costs 41 dirhams.\n"})
	k := memory.KeeperWith(memory.AStore(t), r).WithMeaning(pg, memory.FewWords)
	k.MustRead(t, memory.Shop)
	doc := func(name, text string) memory.Elsewhere {
		return memory.Elsewhere{Name: name, File: "x.md", Content: []byte("# " + name + "\n\n" + text + "\n"), Readers: []string{"mira"}}
	}
	k.Brings(t, doc("m/d/X", "The flour of X costs 5."))
	k.FillNow(t) // it has X under the highest number
	if err := k.TakeAway(t.Context(), memory.Shop, "m/d/X"); err != nil {
		t.Fatal(err)
	}
	k.Brings(t, doc("m/d/Y", "The flour of Y costs 6.")) // with its number
	var many []memory.Elsewhere
	for i := range 130 {
		many = append(many, doc(fmt.Sprintf("m/d/%d", i), "The flour costs a lot."))
	}
	k.Brings(t, many...)
	k.Brings(t, doc("m/d/X", "The flour of X costs 7.")) // so it comes in a later portion
	index := k.MeaningIndex()
	k.FillNow(t)
	if waits, err := k.Fills(t, true); err != nil || waits != 0 || k.MeaningIndex() != index {
		t.Errorf("%d wait, %v, and it was filled anew: %v", waits, err, k.MeaningIndex() != index)
	}
}

// Somebody has deleted a part of what a store had, and its mark says nothing of it. It is noticed at the next look, and filled anew.
func TestAStoreThatHasLostSomething(t *testing.T) {
	pg := aPgvector(t)
	db, err := pgx.Connect(t.Context(), os.Getenv("AGENITY_TEST_POSTGRES"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close(context.Background()) }()
	r, files := memory.NewRepo(t), map[string]string{}
	for i := range 12 {
		files[fmt.Sprintf("docs/%d.md", i)] = fmt.Sprintf("# Mill %d\n\nThe flour of mill %d costs %d dirhams.\n", i, i, 40+i)
	}
	r.Commit("docs: all", files)
	k := memory.KeeperWith(memory.AStore(t), r).WithMeaning(pg, memory.FewWords)
	k.MustRead(t, memory.Shop)
	k.FillNow(t)
	has := func() (n int) {
		t.Helper()
		if err := db.QueryRow(t.Context(), `SELECT count(*) FROM agenity_meaning m JOIN agenity_meaning_index i ON i.id = m.ix WHERE i.name = $1`, k.MeaningIndex()).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	index, all := k.MeaningIndex(), has()
	k.FillNow(t)
	if k.MeaningIndex() != index || all < 10 {
		t.Fatalf("it has all %d, and is filled anew", all)
	}
	for _, away := range []string{
		`DELETE FROM agenity_meaning WHERE passage = (SELECT max(m.passage) FROM agenity_meaning m JOIN agenity_meaning_index i ON i.id = m.ix WHERE i.name = $1)`,
		`DELETE FROM agenity_meaning m USING agenity_meaning_index i WHERE i.id = m.ix AND i.name = $1`,
	} {
		if done, err := db.Exec(t.Context(), away, k.MeaningIndex()); err != nil || done.RowsAffected() == 0 {
			t.Fatal(done, err)
		}
		k.FillNow(t)
		if k.MeaningIndex() == index || has() != all {
			t.Errorf("it has %d of %d", has(), all)
		}
		index = k.MeaningIndex()
	}
}

func TestPgvectorNeedsAnAddressWithoutAPassword(t *testing.T) {
	for _, at := range []string{"", "localhost:5432", "http://localhost/x", "host=localhost password=secret", "postgres://me:secret@localhost/x", "postgres://me@localhost/x?password=secret"} {
		if _, err := vectors.Open(vectors.Options{Address: at}); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: %v", at, err)
		}
	}
	s, err := vectors.Open(vectors.Options{Address: "postgres://me@localhost:1/x", Password: filepath.Join(t.TempDir(), "none")})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if _, err := s.Begin(t.Context(), "x"); err == nil || !strings.Contains(err.Error(), "password of the PostgreSQL cannot be read") {
		t.Errorf("no file with a password: %v", err)
	}
}
