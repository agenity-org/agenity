package equivalence

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

func projectPeople(t *testing.T, r persistence.ProjectPeopleRepository) {
	ctx := context.Background()
	at := time.Date(2027, 1, 10, 16, 0, 0, 123456000, time.UTC)
	is := func(want map[string]string, when string) {
		t.Helper()
		all, err := r.All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, one := range all {
			if !one.Since.Equal(at) {
				t.Errorf("%s: since is %v, want %v", when, one.Since, at)
			}
			got[one.Project+"/"+one.Kind+"/"+one.Who] = one.May + "/" + one.By
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", when, got, want)
		}
	}
	put := func(all map[string][]persistence.ProjectPerson, changes ...persistence.ProjectChange) {
		t.Helper()
		if err := r.Put(ctx, all, changes); err != nil {
			t.Fatal(err)
		}
	}
	is(map[string]string{}, "at the beginning")
	put(map[string][]persistence.ProjectPerson{
		"shop":  {{Kind: "person", May: "owns", Since: at}, {Kind: "person", Who: "p-1", May: "looks", Since: at}, {Kind: "mail", Who: "eve@example.org", May: "orders", By: "p-1", Since: at}},
		"other": {{Kind: "person", Who: "p-1", May: "owns", Since: at.In(time.FixedZone("", 4*3600))}},
	})
	is(map[string]string{"shop/person/": "owns/", "shop/person/p-1": "looks/", "shop/mail/eve@example.org": "orders/p-1", "other/person/p-1": "owns/"}, "two projects")

	twice := []persistence.ProjectPerson{{Kind: "person", Who: "p-2", May: "owns", Since: at}, {Kind: "person", Who: "p-2", May: "looks", Since: at}}
	if r.Put(ctx, map[string][]persistence.ProjectPerson{"shop": twice}, []persistence.ProjectChange{{ID: "lost", Project: "shop", At: at}}) == nil {
		t.Error("the same person is twice in a project")
	}
	is(map[string]string{"shop/person/": "owns/", "shop/person/p-1": "looks/", "shop/mail/eve@example.org": "orders/p-1", "other/person/p-1": "owns/"}, "after something that did not work")

	look := func(id, project string, from time.Time) {
		t.Helper()
		if err := r.Look(ctx, persistence.ProjectLook{ID: id, Project: project, Person: "p-3", Why: "a question of " + id, At: from, Until: from.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	looks := func(project string, after time.Time, want ...string) {
		t.Helper()
		all, err := r.Looks(ctx, project, after)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, one := range all {
			got = append(got, one.Project+" "+one.ID)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the looks into %q after %v: %v, want %v", project, after, got, want)
		}
	}
	look("a", "shop", at)
	look("b", "shop", at.Add(2*time.Hour))
	look("c", "other", at.Add(time.Hour))
	looks("shop", time.Time{}, "shop b", "shop a")
	looks("", at.Add(90*time.Minute), "shop b", "other c")
	all, _ := r.Looks(ctx, "other", time.Time{})
	if want := (persistence.ProjectLook{ID: "c", Project: "other", Person: "p-3", Why: "a question of c", At: at.Add(time.Hour), Until: at.Add(2 * time.Hour)}); len(all) != 1 || all[0] != want {
		t.Errorf("a look that comes back: %+v", all)
	}

	for _, at := range []time.Time{at.Add(70 * time.Minute), at.Add(80 * time.Minute)} { // the second one changes nothing
		if err := r.LooksEnd(ctx, []string{"c", "nobody has"}, at); err != nil {
			t.Fatal(err)
		}
	}
	looks("", at.Add(69*time.Minute), "shop b", "other c")
	looks("", at.Add(71*time.Minute), "shop b")

	change := persistence.ProjectChange{ID: "1", Project: "shop", Kind: "person", Who: "p-1", Was: "looks", Now: "orders", By: "p-2", Why: "given", At: at}
	later := persistence.ProjectChange{ID: "2", Project: "shop", Kind: "mail", Who: "eve@example.org", Was: "orders", By: "p-2", Why: "taken", At: at.Add(time.Minute)}
	put(nil, change, later)
	changes := func(project string, most int, want ...persistence.ProjectChange) {
		t.Helper()
		if got, err := r.Changes(ctx, project, most); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("the changes in %q: %+v, %v, want %+v", project, got, err, want)
		}
	}
	changes("shop", 9, later, change)
	changes("shop", 1, later)
	changes("other", 9)

	if err := r.Rename(ctx, "shop", "store"); err != nil {
		t.Fatal(err)
	}
	changes("shop", 9)
	change.Project, later.Project = "store", "store"
	changes("store", 9, later, change)
	is(map[string]string{"store/person/": "owns/", "store/person/p-1": "looks/", "store/mail/eve@example.org": "orders/p-1", "shop/person/": "owns/", "other/person/p-1": "owns/"}, "with another name")
	looks("store", time.Time{}, "store b", "store a")
	looks("shop", time.Time{})

	put(map[string][]persistence.ProjectPerson{"store": {{Kind: "person", Who: "p-1", May: "owns", Since: at}}, "other": nil})
	is(map[string]string{"store/person/p-1": "owns/", "shop/person/": "owns/"}, "in place of what was there")
	if err := r.Rename(ctx, "store", "shop"); err != nil {
		t.Fatal(err)
	}
	is(map[string]string{"store/person/p-1": "owns/", "shop/person/p-1": "owns/"}, "with a name that was there before")
}
