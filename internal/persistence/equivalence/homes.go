package equivalence

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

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

	// A project that it is not used for any more, and one that it is used for again: all of it waits, and only when that is new.
	took := func() {
		t.Helper()
		some, _, err := r.Waiting(ctx, home, "one", 1000)
		must(err)
		must(r.Took(ctx, home, fill("2", false).Index, some))
	}
	leaves := func(projects []string, stays func(string) bool, want ...string) {
		t.Helper()
		now, err := r.Leave(ctx, home, projects, stays)
		if must(err); !slices.Equal(now, want) {
			t.Errorf("left out are %q, want %q", now, want)
		}
	}
	took()
	leaves(nil, nil)
	leaves([]string{project + "x"}, nil, project+"x")
	waits("another project is left out", "one")
	leaves([]string{project, project + "x"}, nil, project, project+"x")
	waits("it is left out", "one", "file:b", "file:c")
	took()
	leaves([]string{project + "x", project}, nil, project+"x", project)
	waits("it is left out already", "one")
	leaves(nil, func(p string) bool { return p == project }, project)
	waits("it stays so", "one")
	leaves(nil, nil)
	waits("it is back", "one", "file:b", "file:c")
	if _, err := r.Leave(ctx, home+"x", []string{project}, nil); err != nil {
		t.Error(err)
	}
	waits("a store that is not there", "one", "file:b", "file:c")

	must(r.Forget(ctx, home))
	waits("a store that is forgotten", "one")
	put("file:b")
	waits("a change without a store", "one")
}

// steps are relations without their text, for who may see them, and the state says that something changed.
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
	var states []int64
	state := func(what string, changed bool) {
		t.Helper()
		is, err := r.State(ctx, project)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(states); n > 0 && slices.Contains(states[:n-1], is) || n > 0 && (is != states[n-1]) != changed {
			t.Errorf("%s: the state is %d after %v", what, is, states)
		}
		states = append(states, is)
	}
	put := func(project string, all ...persistence.MemorySource) {
		t.Helper()
		if err := r.Put(ctx, project, all); err != nil {
			t.Fatal(err)
		}
	}
	state("nothing yet", false)
	put(project, source("file:a", "*", "file:b", "name:x"), source("file:b", "ada", "file:a"), source("file:c", "ada", "name:x"))
	state("three sources", true)
	put("elsewhere", source("file:a", "*", "file:z"))
	state("another project", false)
	all, err := r.Sets(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	set := map[string]int64{}
	for _, s := range all {
		set[s.Who] = s.ID
	}
	is := func(what string, sets []int64, want ...string) {
		t.Helper()
		all, err := r.Steps(ctx, sets)
		if err != nil {
			t.Fatal(err)
		}
		var is []string
		last := int64(0)
		for _, s := range all {
			is = append(is, s.Target)
			if s.ID <= last || s.Source == 0 || s.Kind != "refers" || s.MadeBy != "rule:link" {
				t.Errorf("%s: %+v after %d", what, s, last)
			}
			last = s.ID
		}
		if !slices.Equal(is, want) {
			t.Errorf("%s: %q, want %q", what, is, want)
		}
	}
	is("all of the project", []int64{set["*"], set["ada"]}, "file:b", "name:x", "file:a", "name:x")
	is("what everybody sees", []int64{set["*"]}, "file:b", "name:x")
	is("nobody", nil)
	same := source("file:c", "ada", "name:x")
	same.Title = "C"
	put(project, same)
	state("only a title is another one", true)
	if err := r.Remove(ctx, project, []string{"file:c"}); err != nil {
		t.Fatal(err)
	}
	state("one is gone", true)
	is("without it", []int64{set["*"], set["ada"]}, "file:b", "name:x", "file:a")
	if err := r.SetOrigin(ctx, project, persistence.MemoryOrigin{Origin: "repository", Learned: time.Now()}); err != nil {
		t.Fatal(err)
	}
	state("it was looked, and nothing is new", false)
}
