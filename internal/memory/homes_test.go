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
	"time"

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

// Somebody has deleted what Agenity had there, with the tools of Neo4j, and its mark says nothing of it.
func TestANeo4jThatHasLostSomething(t *testing.T) {
	neo := aNeo4j(t)
	r := memory.NewRepo(t)
	r.Commit("docs: all of it", memory.TheSuppliers(t))
	k := memory.KeeperWith(memory.AStore(t), r).WithWays(neo)
	k.MustRead(t, memory.Shop)
	k.FillNow(t)
	defer func() { _ = neo.Drop(context.Background(), k.Index()) }()
	asks := func(when string) int {
		t.Helper()
		j, err := k.Ways(t.Context(), memory.Reader{Project: memory.Shop}, memory.Far{From: "file:docs/contracts/supply.docx", To: memory.Rule, Through: memory.Company})
		if err != nil || j.By != "Neo4j" {
			t.Fatalf("%s: %+v, %v", when, j, err)
		}
		return len(j.Ways)
	}
	index, all := k.Index(), asks("full")
	k.FillNow(t)
	if k.Index() != index || all == 0 {
		t.Fatal("it has everything, and is filled anew")
	}
	d, err := neo4j.NewDriver(os.Getenv("NEO4J_URI"), neo4j.BasicAuth(cmp.Or(os.Getenv("NEO4J_USERNAME"), "neo4j"), os.Getenv("NEO4J_PASSWORD"), ""))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close(context.Background()) }()
	if _, err := neo4j.ExecuteQuery(t.Context(), d, `MATCH (:AgenityThing {ix: $index})-[r]->() WITH r LIMIT 1 DELETE r`, map[string]any{"index": index}, neo4j.EagerResultTransformer); err != nil {
		t.Fatal(err)
	}
	k.FillNow(t)
	if k.Index() == index || asks("after a relation was deleted") != all {
		t.Error("nobody has noticed it")
	}
}

// Which rules touch this contract, through which suppliers: no text says it, and it takes four steps.
func TestNeo4jAnswersOverFourSteps(t *testing.T) {
	neo := aNeo4j(t)
	memory.InBoth(t, func(t *testing.T, store persistence.Store) {
		r := memory.NewRepo(t)
		r.Commit("docs: all of it", memory.TheSuppliers(t))
		first := memory.KeeperWith(store, r)
		first.MustRead(t, memory.Shop)
		k := first.WithWays(neo)
		k.MustRead(t, memory.Shop)
		k.FillNow(t)
		who := memory.Reader{Project: memory.Shop}
		by := func(want string) {
			t.Helper()
			j, err := k.Ways(t.Context(), who, memory.Far{From: "file:docs/contracts/supply.docx", To: memory.Rule, Through: memory.Company})
			if err != nil || j.By != want || len(j.Silent) != 0 {
				t.Errorf("answered by %+v, %v; want %s", j, err, want)
			}
		}
		for _, q := range []memory.Far{
			{From: "file:docs/contracts/supply.docx", To: memory.Rule, Through: memory.Company},
			{From: "file:docs/contracts/supply.docx", To: memory.Rule, Through: memory.Company, Steps: 5},
			{From: "file:docs/contracts/supply.docx", To: memory.Law, Steps: 6}, // the own database answers it
			{From: "file:docs/contracts/supply.docx", To: memory.Rule, Through: "Miller Grains Ltd."},
			{From: "file:docs/contracts/supply.docx", To: memory.Rule, Steps: 1},
			{From: "name:no.%20c-2027-04", To: memory.Rule},
			{From: "file:docs/rules/food.docx", To: "file:docs/contracts/supply.docx"},
			{From: "Miller Grains Ltd.", To: memory.Text},
		} {
			is, want := k.Lines(t, who, q), first.Lines(t, who, q)
			memory.SameWays(t, fmt.Sprintf("%+v", q), is, want)
			if len(want) == 0 && q.Steps != 1 {
				t.Errorf("%+v: nothing was found", q)
			}
		}
		by("Neo4j")
		if is := k.Lines(t, who, memory.Far{From: "file:docs/contracts/supply.docx", To: memory.Rule, Through: memory.Company}); len(is) == 2 {
			t.Log("Neo4j answers over four steps:\n" + is[1])
		}

		// A document is taken away: it is gone there too.
		r.Commit("docs: no protocol", map[string]string{"docs/audits/protocol.pdf": ""})
		k.MustRead(t, memory.Shop)
		by(memory.OwnStore) // the change waits still
		k.FillNow(t)
		by("Neo4j")
		q := memory.Far{From: "file:docs/contracts/supply.docx", To: memory.Rule, Through: memory.Company}
		is, want := k.Lines(t, who, q), first.Lines(t, who, q)
		memory.SameWays(t, "without the protocol", is, want)
		if len(is) != 1 {
			t.Errorf("the protocol is a step still: %v", is)
		}
		// Somebody empties the store: it is filled once more.
		if err := neo.Drop(t.Context(), k.Index()); err != nil {
			t.Fatal(err)
		}
		if _, err := neo.Ways(t.Context(), memory.Walk{Index: k.Index(), Project: memory.Shop, From: "file:docs/contracts/supply.docx", To: memory.End{Kinds: []string{memory.Rule}}, Kinds: memory.Kinds, Steps: 4, Limit: 9}); err == nil {
			t.Error("an index that is not there answers that there is nothing")
		}
		k.FillNow(t)
		by("Neo4j")
		memory.SameWays(t, "filled once more", k.Lines(t, who, q), want)
	})
}

// Whoever asks the first question after a start of Neo4j does not wait for its plans.
func TestNeo4jHasItsPlansBeforeItIsAsked(t *testing.T) {
	neo := aNeo4j(t)
	store := memory.AStore(t)
	r := memory.NewRepo(t)
	r.Commit("docs: all of it", memory.TheSuppliers(t))
	k := memory.KeeperWith(store, r).WithWays(neo)
	k.MustRead(t, memory.Shop)
	first := func() (time.Duration, string) {
		t.Helper()
		began := time.Now()
		j, err := k.Ways(t.Context(), memory.Reader{Project: memory.Shop}, memory.Far{From: "file:docs/contracts/supply.docx", To: memory.Rule, Through: memory.Company})
		if err != nil {
			t.Fatal(err)
		}
		return time.Since(began), j.By
	}
	driver, err := neo4j.NewDriver(os.Getenv("NEO4J_URI"), neo4j.BasicAuth(os.Getenv("NEO4J_USERNAME"), os.Getenv("NEO4J_PASSWORD"), ""))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = driver.Close(context.Background()) }()
	forgets := func() { // as it does when it starts again
		t.Helper()
		if _, err := neo4j.ExecuteQuery(t.Context(), driver, "CALL db.clearQueryCaches()", nil, neo4j.EagerResultTransformer); err != nil {
			t.Fatal(err)
		}
	}
	forgets()
	began := time.Now()
	k.FillNow(t)
	filled := time.Since(began)
	with, by := first()
	if by != "Neo4j" {
		t.Errorf("answered by %s", by)
	}
	forgets()
	without, _ := first()
	t.Logf("ready in %v. The first question took %v, and without its plans %v", filled.Round(time.Millisecond), with.Round(time.Millisecond), without.Round(time.Millisecond))
	if with > without/2 {
		t.Error("it had no plan for it")
	}
}

// Both homes give the same ways, for whatever is asked, and whoever asks.
func TestHomesGiveTheSameWays(t *testing.T) {
	neo := aNeo4j(t)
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
	asked, found, open := 0, 0, 0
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
		k, home := memory.KeeperWith(store, nil).WithWays(neo), memory.OwnWays(store)
		put(files[:40])
		k.FillNow(t)
		if round%2 == 1 { // some change, some go, some come
			put(files[30:])
			if err := store.Memory().Remove(t.Context(), memory.Shop, files[5:12]); err != nil {
				t.Fatal(err)
			}
			k.FillNow(t)
		}
		sets, err := store.Memory().Sets(t.Context(), memory.Shop)
		if err != nil {
			t.Fatal(err)
		}
		for range 80 {
			w := memory.Walk{Index: k.Index(), Project: memory.Shop, From: strings.Replace(one(files), "change:", "ticket:", 1), Steps: 1 + luck.IntN(neo.Far()), Limit: 200,
				Kinds: [][]string{memory.Kinds, {memory.Refers, memory.Names}, {memory.Refers, memory.Names, memory.BasedOn}}[luck.IntN(3)]}
			end := func() memory.End {
				return []memory.End{{Kinds: []string{memory.Rule}}, {Kinds: []string{memory.Decision, memory.Text}}, {Sort: memory.Company}, {Sort: memory.Law}, {At: []string{strings.Replace(one(files), "change:", "ticket:", 1)}}, {At: []string{one(names), one(names)}}}[luck.IntN(6)]
			}
			if w.To = end(); luck.IntN(2) == 0 {
				w.Through = end()
			}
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
			own, err := home.Ways(t.Context(), w)
			if err != nil {
				t.Fatal(err)
			}
			other, err := neo.Ways(t.Context(), w)
			if err != nil {
				t.Fatalf("%+v: %v", w, err)
			}
			// When there are two shortest ways to what lies between, each home takes one of them, and what comes after can differ.
			two := severalWays(t, store, w)
			keep := func(all []memory.Trail) (lines []string) {
				for _, a := range all {
					if two[a.Through] {
						open++
						continue
					}
					lines = append(lines, fmt.Sprintf("%s > %s in %d", a.Through, a.To, steps(t, store, a)))
				}
				return lines
			}
			asked, found = asked+1, found+len(own)
			if a, b := keep(own), keep(other); !slices.Equal(a, b) {
				t.Fatalf("round %d: %+v\nown   %v\nneo4j %v\nown%s\nneo4j%s", round, w, a, b, wayByWay(t, store, own, other), wayByWay(t, store, other, own))
			}
		}
		if err := neo.Drop(t.Context(), k.Index()); err != nil {
			t.Error(err)
		}
	}
	t.Logf("%d questions, %d ways, %d of them not compared", asked, found, open)
	if found < 1000 || open == 0 || open > found {
		t.Error("too few ways to say something")
	}
}

// wayByWay writes out the relations of the ways that the other one does not have.
func wayByWay(t *testing.T, store persistence.Store, all, others []memory.Trail) (lines string) {
	t.Helper()
	var sets []int64
	is, err := store.Memory().Sets(t.Context(), memory.Shop)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range is {
		sets = append(sets, s.ID)
	}
	for _, a := range all {
		if slices.ContainsFunc(others, func(o memory.Trail) bool {
			return o.Through == a.Through && o.To == a.To && steps(t, store, o) == steps(t, store, a)
		}) {
			continue
		}
		lines += "\n  " + a.Through + " > " + a.To
		for _, id := range a.Way {
			says, err := store.Memory().Relations(t.Context(), sets, persistence.MemoryRelationQuery{IDs: []int64{id}})
			if err != nil || len(says) != 1 {
				lines += fmt.Sprintf("\n    %d is not there: %v", id, err)
				continue
			}
			lines += fmt.Sprintf("\n    %d: %s (%d) %s %s, %s", id, says[0].From, says[0].Source, says[0].Kind, says[0].Target, says[0].MadeBy)
		}
	}
	return lines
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

// severalWays are the things that Walk.Through can mean and that are reached by more than one shortest way.
func severalWays(t *testing.T, store persistence.Store, w memory.Walk) map[string]bool {
	t.Helper()
	two := map[string]bool{}
	if len(w.Through.Kinds) == 0 && len(w.Through.At) == 0 && w.Through.Sort == "" {
		return two
	}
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
	far, ways := map[string]int{one(w.From): 0}, map[string]int{one(w.From): 1}
	for d := 1; d < w.Steps; d++ {
		reached := map[string]int{}
		for _, e := range edges {
			if e.kind == memory.Called {
				continue
			}
			from, to := one(e.from), one(e.to)
			for _, h := range [][2]string{{from, to}, {to, from}} {
				if at, is := far[h[0]]; !is || at != d-1 {
					continue
				}
				if _, was := far[h[1]]; !was {
					reached[h[1]] += ways[h[0]]
				}
			}
		}
		for to, n := range reached {
			far[to], ways[to] = d, n
		}
	}
	for to, n := range ways {
		two[to] = n > 1
	}
	for _, e := range edges {
		if e.kind == memory.Called {
			two[e.to] = two[one(e.to)]
		}
	}
	return two
}
