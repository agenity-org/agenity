package equivalence

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence"
)

func library(t *testing.T, r persistence.LibraryRepository) {
	ctx := context.Background()
	row := func(id, team, person string, waits bool, changed int64, title string) persistence.LibraryRow {
		return persistence.LibraryRow{ID: id, Team: team, Level: "project", Person: person, Waits: waits, Ticket: 17, Agent: "agent-" + id, Program: "codex", Kind: "page", Title: title,
			Path: "out/" + id + ".html", Changed: changed, Bytes: 1 << 40, Body: []byte(`{"id": "` + id + `"}`)}
	}
	change := func(c persistence.LibraryChange) {
		t.Helper()
		if err := r.Change(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	ids := func(q persistence.LibraryQuery) string {
		t.Helper()
		all, err := r.Artifacts(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, a := range all {
			ids = append(ids, a.ID)
		}
		return strings.Join(ids, " ")
	}
	version := func(artifact string, n int, sum string) persistence.LibraryVersionRow {
		return persistence.LibraryVersionRow{Artifact: artifact, N: n, Sum: sum, Body: []byte(`{"n": 1}`)}
	}
	table := row("c", "shop", "ada", true, 1<<60+3, "100% of the prices, Ångström_1")
	table.Kind, table.Program, table.Ticket, table.Wants = "table", "claude-code", 0, "org"
	change(persistence.LibraryChange{
		Artifacts: []persistence.LibraryRow{row("a", "shop", "", false, 1<<60+1, "Colours"), row("b", "reader", "", false, 1<<60+2, "Colours for reading"), table},
		Versions:  []persistence.LibraryVersionRow{version("a", 2, "s2"), version("a", 1, "s1"), version("b", 1, "s1"), version("c", 1, "s3")},
	})
	ada, first := "ada", ""
	for q, want := range map[string]persistence.LibraryQuery{
		"c b a": {}, "c a": {Teams: []string{"shop"}}, "": {None: true}, "b a": {For: &first}, "c b": {For: &ada, Limit: 2},
		"a": {Title: "COLOURS", Teams: []string{"shop"}}, "b": {Agent: "agent-b"}, "c": {Title: "100% of"}, " c": {Title: "ström_1"}, "b  a": {Ticket: 17},
		"  c": {Waits: true}, "   c": {Wants: "org"}, " a": {Exactly: "Colours"}, " b": {Path: "out/b.html"}, "  a": {Before: 1<<60 + 2}, "    c": {Kind: "table", Program: "claude-code", Level: "project"},
		"  ": {Title: "100_"}, "     c": {ID: "c"}, "    ": {ID: "c", Teams: []string{"reader"}}, "      ": {Left: true}, "c  b a": {Any: true}, "c  b  a": {NotMine: true},
	} {
		if got := ids(want); got != strings.Join(strings.Fields(q), " ") {
			t.Errorf("%+v picks %q and not %q", want, got, q)
		}
	}
	alone := row("d", "", "bob", false, 1<<60, "In no project")
	change(persistence.LibraryChange{Artifacts: []persistence.LibraryRow{alone}, Versions: []persistence.LibraryVersionRow{version("d", 1, "s4")}})
	bob := "bob"
	for q, want := range map[string]persistence.LibraryQuery{
		"c b a": {Own: &ada}, "c b a d": {Own: &bob}, "d": {Own: &bob, Teams: []string{"", "default"}, None: true}, "a d": {Own: &bob, Teams: []string{"", "shop"}, Kind: "page"},
		"c": {Whose: &ada}, "c d": {Whose: &bob},
	} {
		if got := ids(want); got != q {
			t.Errorf("%+v picks %q and not %q", want, got, q)
		}
	}
	if teams, err := r.Teams(ctx); err != nil || !reflect.DeepEqual(teams, []string{"", "reader", "shop"}) {
		t.Errorf("there is something of the projects %q, %v", teams, err)
	}
	change(persistence.LibraryChange{Remove: []string{"d"}})
	all, err := r.Artifacts(ctx, persistence.LibraryQuery{ID: "c"})
	if err != nil || len(all) != 1 || !reflect.DeepEqual(all[0], table) {
		t.Errorf("a row comes back as %+v, %v", all, err)
	}
	counts, err := r.Tally(ctx, persistence.LibraryQuery{Limit: 1, Before: 5})
	if want := []persistence.LibraryCount{{Kind: "page", Program: "codex", Count: 2, Bytes: 2 << 40}, {Kind: "table", Program: "claude-code", Count: 1, Bytes: 1 << 40}}; err != nil || !reflect.DeepEqual(counts, want) {
		t.Errorf("counted: %+v, %v", counts, err)
	}
	versions, err := r.Versions(ctx, "a")
	if err != nil || len(versions) != 2 || !reflect.DeepEqual(versions[0], version("a", 1, "s1")) {
		t.Errorf("the versions of one: %+v, %v", versions, err)
	}
	if v, ok, err := r.SameFiles(ctx, "shop", "s1"); err != nil || !ok || v.Artifact != "a" || v.N != 1 {
		t.Errorf("the same files in this project: %+v, %v, %v", v, ok, err)
	}
	if _, ok, err := r.SameFiles(ctx, "elsewhere", "s1"); err != nil || ok {
		t.Errorf("the same files in no other project: %v, %v", ok, err)
	}
	gone := row("a", "shop", "", false, 1<<60+9, "Colours")
	gone.Left = 7
	change(persistence.LibraryChange{Artifacts: []persistence.LibraryRow{gone}, Remove: []string{"b"}, Forget: []persistence.LibraryVersionRow{{Artifact: "a", N: 1}, {Artifact: "c"}}})
	if there, left := ids(persistence.LibraryQuery{}), ids(persistence.LibraryQuery{Left: true}); there != "c" || left != "a" {
		t.Errorf("there are %q, and %q has left", there, left)
	}
	if teams, err := r.Teams(ctx); err != nil || !reflect.DeepEqual(teams, []string{"shop"}) {
		t.Errorf("there is something left of the projects %q, %v", teams, err)
	}
	away := row("e", "", "bob", false, 1<<60+10, "Put away")
	away.Away = true
	yes := func(id, person string, at int64) persistence.LibraryYesRow {
		return persistence.LibraryYesRow{ID: id, Person: person, At: at, Body: []byte(`{"id": "` + id + `"}`)}
	}
	change(persistence.LibraryChange{Artifacts: []persistence.LibraryRow{away}, Yeses: []persistence.LibraryYesRow{yes("y1", "", 1<<60), yes("y2", "", 1<<60+1), yes("y3", "bob", 3)}})
	if all, here := ids(persistence.LibraryQuery{}), ids(persistence.LibraryQuery{Here: true}); all != "e c" || here != "c" {
		t.Errorf("there are %q, and without what was put away %q", all, here)
	}
	change(persistence.LibraryChange{Yeses: []persistence.LibraryYesRow{yes("y3", "", 4)}, Undone: []string{"y2"}, Remove: []string{"e"}})
	if said, err := r.Yeses(ctx, ""); err != nil || !reflect.DeepEqual(said, []persistence.LibraryYesRow{yes("y1", "", 1<<60), yes("y3", "", 4)}) {
		t.Errorf("the first person has said %+v, %v", said, err)
	}
	if v, ok, _ := r.SameFiles(ctx, "shop", "s2"); !ok || v.Artifact != "a" {
		t.Error("what has left the library is not known by its files any more")
	}
	for id, want := range map[string]int{"a": 1, "b": 0, "c": 0} {
		if versions, err := r.Versions(ctx, id); err != nil || len(versions) != want {
			t.Errorf("%d versions of %s are left, %v", len(versions), id, err)
		}
	}
}
