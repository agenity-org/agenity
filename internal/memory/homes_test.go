package memory_test

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/neo4j/neo4j-go-driver/v6/neo4j"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/memory/graph"
	"github.com/agenity-org/agenity/internal/persistence"
)

// aNeo4j is a real one. It is there when the test runs with one (with-neo4j), and may have what other tests have left.
func aNeo4j(t testing.TB) *graph.Store {
	t.Helper()
	at := os.Getenv("NEO4J_URI")
	if at == "" {
		t.Skip("NEO4J_URI is the address of a Neo4j")
	}
	password := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(password, []byte("neo4j/"+os.Getenv("NEO4J_PASSWORD")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := graph.Open(graph.Options{Address: at, User: os.Getenv("NEO4J_USERNAME"), Password: password})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	return s
}

// lies is what a person finds there with the tools of Neo4j: each relation of an index in a line.
func lies(t *testing.T, index string) (lines []string) {
	t.Helper()
	for _, r := range asksNeo4j(t, `MATCH (s:AgenityThing {ix: $index})-[r:SAYS|CALLED]->(t:AgenityThing {ix: $index})
		RETURN s.address, s.kind, s.set, type(r), r.id, r.kind, r.sort, t.address`, index) {
		lines = append(lines, fmt.Sprint(r.Values...))
	}
	slices.Sort(lines)
	return lines
}

func asksNeo4j(t *testing.T, cypher, index string) []*neo4j.Record {
	t.Helper()
	d, err := neo4j.NewDriver(os.Getenv("NEO4J_URI"), neo4j.BasicAuth(cmp.Or(os.Getenv("NEO4J_USERNAME"), "neo4j"), os.Getenv("NEO4J_PASSWORD"), ""))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close(context.Background()) }()
	is, err := neo4j.ExecuteQuery(t.Context(), d, cypher, map[string]any{"index": index}, neo4j.EagerResultTransformer)
	if err != nil {
		t.Fatal(err)
	}
	return is.Records
}

// said is what the texts say now, as lies has it.
func said(t *testing.T, k *memory.Keeper) (lines []string) {
	t.Helper()
	for _, h := range k.AllHeld(t) {
		for _, r := range h.Says {
			label := "SAYS"
			if r.Kind == memory.Called {
				label = "CALLED"
			}
			lines = append(lines, fmt.Sprint(h.Address, h.Kind, h.Set, label, r.ID, r.Kind, r.Sort, r.Target))
		}
	}
	slices.Sort(lines)
	return lines
}

// Somebody has deleted what Agenity had there, with the tools of Neo4j, and its mark says nothing of it.
func TestANeo4jThatHasLostSomething(t *testing.T) {
	neo := aNeo4j(t)
	r := memory.NewRepo(t)
	r.Commit("docs: all of it", memory.TheSuppliers(t))
	k := memory.KeeperWith(memory.AStore(t), r).WithWays(neo)
	k.MustRead(t, memory.Shop)
	k.FillNow(t)
	defer func() { _ = neo.Drop(context.Background(), k.Index()) }()
	index, all := k.Index(), lies(t, k.Index())
	k.FillNow(t)
	if k.Index() != index || len(all) == 0 {
		t.Fatal("it has everything, and is filled anew")
	}
	asksNeo4j(t, `MATCH (:AgenityThing {ix: $index})-[r]->() WITH r LIMIT 1 DELETE r`, index)
	k.FillNow(t)
	if k.Index() == index {
		t.Error("nobody has noticed it")
	}
	memory.SameWays(t, "after a relation was deleted", lies(t, k.Index()), all)
}

// What the texts say is what somebody finds in the Neo4j, also after a document was taken away and after the store was emptied.
func TestANeo4jHasWhatTheTextsSay(t *testing.T) {
	neo := aNeo4j(t)
	memory.InBoth(t, func(t *testing.T, store persistence.Store) {
		r := memory.NewRepo(t)
		r.Commit("docs: all of it", memory.TheSuppliers(t))
		k := memory.KeeperWith(store, r).WithWays(neo)
		k.MustRead(t, memory.Shop)
		k.FillNow(t)
		defer func() { _ = neo.Drop(context.Background(), k.Index()) }()
		is := lies(t, k.Index())
		memory.SameWays(t, "filled", is, said(t, k))
		for _, part := range []string{"file:docs/contracts/supply.docx", "name:miller%20grains", "company"} {
			if !strings.Contains(strings.Join(is, "\n"), part) {
				t.Errorf("nothing there says %s", part)
			}
		}
		r.Commit("docs: no protocol", map[string]string{"docs/audits/protocol.pdf": ""})
		k.MustRead(t, memory.Shop)
		k.FillNow(t)
		is = lies(t, k.Index())
		memory.SameWays(t, "without the protocol", is, said(t, k))
		if slices.ContainsFunc(is, func(line string) bool { return strings.HasPrefix(line, "file:docs/audits/protocol.pdf") }) {
			t.Error("the protocol says something still")
		}
		if err := neo.Drop(t.Context(), k.Index()); err != nil {
			t.Fatal(err)
		}
		k.FillNow(t)
		memory.SameWays(t, "filled once more", lies(t, k.Index()), is)
	})
}

// Whatever changes, comes and goes, the Neo4j has it afterwards. And the own search finds what a plain search in breadth finds.
func TestWhateverChanges(t *testing.T) {
	var neo *graph.Store
	if os.Getenv("NEO4J_URI") != "" {
		neo = aNeo4j(t)
	}
	luck := rand.New(rand.NewPCG(3, 9))
	one := func(all []string) string { return all[luck.IntN(len(all))] }
	var files, names []string
	for i := range 45 {
		files = append(files, fmt.Sprintf([]string{"file:docs/a%d.md", "file:docs/b%d.md", "ticket:%d", "change:%d"}[i%4], i))
	}
	for i := range 9 {
		names = append(names, fmt.Sprintf("name:mill%%20%d", i), fmt.Sprintf("name:eu%%202016/%d", i), fmt.Sprintf("name:title%%20%d%%20agreement", i))
	}
	readers := []string{"*", "*", "*", "ada", "ada bob", "bob"}
	source := func(address string) persistence.MemorySource {
		s := persistence.MemorySource{Address: address, Kind: memory.Text, Title: one([]string{"Notes", "Hygiene Policy", "Letter on a policy", "List"}), Readers: one(readers)}
		if luck.IntN(4) == 0 {
			s.Kind = memory.Decision
		}
		for range 1 + luck.IntN(4) {
			r := persistence.MemoryRelation{Kind: one([]string{memory.Refers, memory.Refers, memory.BasedOn, memory.Changes}), Target: one(files), MadeBy: "rule:link", State: "checked", Quote: "As it is."}
			switch luck.IntN(5) {
			case 0, 1:
				r.Target = one(names)
				if strings.Contains(r.Target, "mill") {
					r.Kind, r.MadeBy = memory.Names, "rule:company"
				}
			case 2:
				r.Kind, r.Target, r.MadeBy = memory.Called, one(names[2:]), "rule:title"
			}
			s.Relations = append(s.Relations, r)
			if luck.IntN(6) == 0 { // it says so twice
				s.Relations = append(s.Relations, r)
			}
		}
		return s
	}
	found := 0
	for round := range 12 {
		store := memory.AStore(t)
		put := func(files []string) {
			var all []persistence.MemorySource
			for _, f := range files {
				all = append(all, source(f))
			}
			if err := store.Memory().Put(t.Context(), memory.Shop, all); err != nil {
				t.Fatal(err)
			}
		}
		k := memory.KeeperWith(store, nil)
		if neo != nil {
			k = k.WithWays(neo)
		}
		put(files[:40])
		if neo != nil {
			k.FillNow(t)
		}
		if round%2 == 1 { // some change, some go, some come
			put(files[30:])
			if err := store.Memory().Remove(t.Context(), memory.Shop, files[5:12]); err != nil {
				t.Fatal(err)
			}
		}
		if neo != nil {
			k.FillNow(t)
			memory.SameWays(t, fmt.Sprintf("round %d", round), lies(t, k.Index()), said(t, k))
			if err := neo.Drop(t.Context(), k.Index()); err != nil {
				t.Error(err)
			}
		}
		sets, err := store.Memory().Sets(t.Context(), memory.Shop)
		if err != nil {
			t.Fatal(err)
		}
		home := memory.OwnWays(store)
		for range 80 {
			w := memory.Walk{Project: memory.Shop, From: strings.Replace(one(files), "change:", "ticket:", 1), Steps: 1 + luck.IntN(memory.MostSteps), Limit: 200,
				Kinds: [][]string{memory.Kinds, {memory.Refers, memory.Names}, {memory.Refers, memory.Names, memory.BasedOn}}[luck.IntN(3)]}
			for _, s := range sets {
				if s.Who == "*" || luck.IntN(3) > 0 {
					w.Seen.Sets = append(w.Seen.Sets, s.ID)
				}
			}
			for range luck.IntN(6) {
				w.Seen.May = append(w.Seen.May, int64(1+luck.IntN(50)))
			}
			for range luck.IntN(4) {
				w.Seen.Not = append(w.Seen.Not, int64(1+luck.IntN(50)))
			}
			w.To = memory.End{At: []string{strings.Replace(one(files), "change:", "ticket:", 1)}}
			is, err := home.Ways(t.Context(), w)
			if err != nil {
				t.Fatal(err)
			}
			want, reaches := reached(t, store, w)
			switch {
			case len(is) > 1 || (len(is) == 1) != reaches:
				t.Fatalf("round %d: %+v: %v, and it is reached %v in %d", round, w, is, reaches, want)
			case reaches:
				if n := steps(t, store, is[0]); n != want {
					t.Fatalf("round %d: %+v takes %d steps, and there is a way of %d", round, w, n, want)
				}
				found++
			}
		}
	}
	if found < 100 {
		t.Errorf("%d ways are too few to say something", found)
	}
}

// steps are the relations of a way without the names.
func steps(t *testing.T, store persistence.Store, a memory.Trail) (n int) {
	t.Helper()
	sets, err := store.Memory().Sets(t.Context(), memory.Shop)
	if err != nil {
		t.Fatal(err)
	}
	var all []int64
	for _, s := range sets {
		all = append(all, s.ID)
	}
	says, err := store.Memory().Relations(t.Context(), all, persistence.MemoryRelationQuery{IDs: a.Way})
	if err != nil || len(says) != len(a.Way) {
		t.Fatalf("%d of %d relations, %v", len(says), len(a.Way), err)
	}
	for _, r := range says {
		if r.Kind != memory.Called {
			n++
		}
	}
	return n
}

// reached is how many steps it takes at least from Walk.From to Walk.To.At, by a plain search in breadth.
func reached(t *testing.T, store persistence.Store, w memory.Walk) (steps int, is bool) {
	t.Helper()
	var all []int64
	sets, err := store.Memory().Sets(t.Context(), memory.Shop)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sets {
		all = append(all, s.ID)
	}
	set := map[string]int64{}
	for _, s := range sets {
		set[s.Who] = s.ID
	}
	sources, err := store.Memory().Sources(t.Context(), all, persistence.MemorySourceQuery{})
	if err != nil {
		t.Fatal(err)
	}
	of := map[int64]int64{}
	var each []int64
	for _, s := range sources {
		of[s.ID], each = set[s.Readers], append(each, s.ID)
	}
	says, err := store.Memory().Relations(t.Context(), all, persistence.MemoryRelationQuery{Of: each})
	if err != nil || len(says) == 0 {
		t.Fatalf("%d relations, %v", len(says), err)
	}
	type edge struct{ from, to, kind string }
	had, callers := map[edge]bool{}, map[string]int{}
	var edges []edge
	on := func(a string) string { return strings.Replace(a, "change:", "ticket:", 1) }
	for _, r := range says {
		e := edge{on(r.From), on(r.Target), r.Kind}
		if e.from == e.to || had[e] || slices.Contains(w.Seen.Not, r.Source) || !slices.Contains(w.Seen.Sets, of[r.Source]) && !slices.Contains(w.Seen.May, r.Source) || r.Kind != memory.Called && !slices.Contains(w.Kinds, r.Kind) {
			continue
		}
		had[e] = true
		edges = append(edges, e)
		if e.kind == memory.Called {
			callers[e.to]++
		}
	}
	one := func(thing string) string { // a name and what is called so are one
		for _, e := range edges {
			if e.kind == memory.Called && e.to == thing && callers[thing] == 1 {
				return e.from
			}
		}
		return thing
	}
	from, to := one(w.From), one(w.To.At[0])
	if from == to {
		return 0, false
	}
	far := map[string]int{from: 0}
	for d := 1; d <= w.Steps; d++ {
		var next []string
		for _, e := range edges {
			if e.kind == memory.Called {
				continue
			}
			for _, h := range [][2]string{{one(e.from), one(e.to)}, {one(e.to), one(e.from)}} {
				if at, was := far[h[0]]; was && at == d-1 {
					next = append(next, h[1])
				}
			}
		}
		for _, thing := range next {
			if _, was := far[thing]; !was {
				far[thing] = d
			}
		}
		if _, there := far[to]; there {
			return d, true
		}
	}
	return 0, false
}
