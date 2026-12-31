package equivalence

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence"
)

// outbox: another store hears of every change at least once, in the step in which it happened, and of what it was told while
// the source changed once more it hears again.
func outbox(t *testing.T, r persistence.MemoryRepository) {
	ctx := context.Background()
	const project, home = "outbox", "graph"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	put := func(addresses ...string) {
		t.Helper()
		var all []persistence.MemorySource
		for _, a := range addresses {
			all = append(all, persistence.MemorySource{Address: a, Readers: "*", Kind: "text", Title: a,
				Relations: []persistence.MemoryRelation{{Kind: "refers", Target: "file:plan.md", MadeBy: "rule:link", State: "checked"}}})
		}
		must(r.Put(ctx, project, all))
	}
	waits := func(what, by string, want ...string) (some []persistence.MemoryChange) {
		t.Helper()
		some, all, err := r.Waiting(ctx, home, by, 1000) // with what the tests before have left
		must(err)
		var is []string
		some = slices.DeleteFunc(some, func(c persistence.MemoryChange) bool { return c.Project != project })
		for _, c := range some {
			is = append(is, c.Address)
		}
		if !reflect.DeepEqual(is, want) || all < len(want) {
			t.Errorf("%s: %v of %d wait, want %v", what, is, all, want)
		}
		return some
	}
	fill := func(made string, anew bool) persistence.MemoryFilling {
		t.Helper()
		f, err := r.Fill(ctx, home, made, anew)
		must(err)
		if f.Index == "" {
			t.Fatal("a filling without a name")
		}
		return f
	}

	put("file:a", "file:b")
	waits("before there is a store", "one")
	first := fill("1", false)
	if first.Old != "" || first.Taken != 0 {
		t.Errorf("the first filling: %+v", first)
	}
	all, _, err := r.Waiting(ctx, home, "one", 1000) // with what the tests before have left
	must(err)
	waits("what was there", "one", "file:a", "file:b")
	must(r.Took(ctx, home, first.Index, all))
	waits("when it has all", "one")
	newest := all[len(all)-1].Nr
	if again := fill("1", false); again.Index != first.Index || again.Taken != newest || again.Given != 0 {
		t.Errorf("nothing has changed, and the filling is another one: %+v, newest %d", again, newest)
	}

	// One that changes twice waits once, with its last number.
	put("file:a")
	put("file:c")
	put("file:a")
	some := waits("three changes", "one", "file:c", "file:a")
	if again := fill("1", false); again.Given != some[1].Nr {
		t.Errorf("the newest that waits: %+v, want %d", again, some[1].Nr)
	}
	if n, err := r.Lacks(ctx, home, project); err != nil || n != 2 {
		t.Errorf("two wait: %d, %v", n, err)
	}
	if n, err := r.Lacks(ctx, home, project+"x"); err != nil || n != 0 {
		t.Errorf("nothing of another project waits: %d, %v", n, err)
	}
	// Another Agenity gets none while the first one fills it.
	waits("somebody else", "two")
	// It changes while the store takes it, and stays.
	must(r.Remove(ctx, project, []string{"file:a", "file:nobody"}))
	must(r.Took(ctx, home, first.Index, some))
	some = waits("what was overtaken", "one", "file:a", "file:nobody")
	// Another one has already said that the store has it: then it can have been the older state that came last.
	must(r.Took(ctx, home, first.Index, some))
	must(r.Took(ctx, home, first.Index, some[:1]))
	some = waits("what two have brought", "one", "file:a")
	must(r.Took(ctx, home, first.Index, some))
	must(r.Took(ctx, home, first.Index, nil))

	// Filled in another way, or because the store lost it: all of it once more, under another name.
	second := fill("2", false)
	if second.Index == first.Index || second.Old != first.Index || second.Taken != 0 {
		t.Errorf("filled in another way: %+v after %+v", second, first)
	}
	some = waits("all once more", "one", "file:b", "file:c")
	must(r.Took(ctx, home, first.Index, some)) // for the one before: that counts no more
	waits("what the one before took", "one", "file:b", "file:c")
	must(r.Took(ctx, home, second.Index, some))
	if third := fill("2", true); third.Index == second.Index {
		t.Error("filled anew under the same name")
	}
	waits("filled anew", "one", "file:b", "file:c")

	must(r.Forget(ctx, home))
	waits("a store that is forgotten", "one")
	put("file:b")
	waits("a change without a store", "one")
}

// steps are relations without their text, for who may see them.
func steps(t *testing.T, r persistence.MemoryRepository) {
	ctx := context.Background()
	const project = "steps"
	source := func(address, readers string, says ...string) persistence.MemorySource {
		s := persistence.MemorySource{Address: address, Readers: readers, Kind: "text", Title: address}
		for _, target := range says {
			s.Relations = append(s.Relations, persistence.MemoryRelation{Kind: "refers", Target: target, MadeBy: "rule:link", State: "checked"})
		}
		return s
	}
	if err := r.Put(ctx, project, []persistence.MemorySource{source("file:a", "*", "file:b", "name:x"), source("file:b", "ada", "file:a"), source("file:c", "ada", "name:x")}); err != nil {
		t.Fatal(err)
	}
	if err := r.Put(ctx, "elsewhere", []persistence.MemorySource{source("file:a", "*", "file:z")}); err != nil {
		t.Fatal(err)
	}
	all, err := r.Sets(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	set := map[string]int64{}
	for _, s := range all {
		set[s.Who] = s.ID
	}
	found, err := r.Sources(ctx, []int64{set["ada"]}, persistence.MemorySourceQuery{Addresses: []string{"file:c"}})
	if err != nil || len(found) != 1 {
		t.Fatalf("%+v, %v", found, err)
	}
	c := found[0].ID
	is := func(what string, sets, sources []int64, addresses, kinds []string, want ...string) {
		t.Helper()
		all, err := r.Steps(ctx, project, sets, sources, addresses, kinds)
		if err != nil {
			t.Fatal(err)
		}
		var is []string
		for _, s := range all {
			if one := s.From + " " + s.Target; !slices.Contains(is, one) {
				is = append(is, one)
			}
			if s.ID == 0 || s.Source == 0 || s.Kind != "refers" || s.MadeBy != "rule:link" || s.Is != "text" || s.Title != s.From {
				t.Errorf("%s: %+v", what, s)
			}
		}
		slices.Sort(is)
		if !slices.Equal(is, want) {
			t.Errorf("%s: %q, want %q", what, is, want)
		}
	}
	refers := []string{"refers"}
	is("from and to one", []int64{set["*"], set["ada"]}, nil, []string{"file:a"}, refers, "file:a file:b", "file:a name:x", "file:b file:a")
	is("what everybody sees", []int64{set["*"]}, nil, []string{"file:a", "name:x"}, refers, "file:a file:b", "file:a name:x")
	is("and one source of ada", []int64{set["*"]}, []int64{c}, []string{"name:x"}, refers, "file:a name:x", "file:c name:x")
	is("only that source", nil, []int64{c}, []string{"name:x"}, refers, "file:c name:x")
	is("nobody", nil, nil, []string{"file:a"}, refers)
	is("another kind", []int64{set["*"]}, nil, []string{"file:a"}, []string{"changes"})
	is("no kind", []int64{set["*"]}, nil, []string{"file:a"}, nil)
}
