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
	given(t, r, at)
}

// given is what stands besides the rows of the projects: roles, groups and grants (docs/adr/0076).
func given(t *testing.T, r persistence.ProjectPeopleRepository, at time.Time) {
	ctx := context.Background()
	is := func(want persistence.Access, when string) {
		t.Helper()
		if got, err := r.Access(ctx); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, %v, want %+v", when, got, err, want)
		}
	}
	put := func(now, gone persistence.Access) {
		t.Helper()
		if err := r.Put(ctx, nil, nil, persistence.AccessChange{Now: now, Gone: gone}); err != nil {
			t.Fatal(err)
		}
	}
	is(persistence.Access{}, "before anything is given")
	all := persistence.Access{
		Roles:   []persistence.AccessRole{{ID: "r-1", Name: "Reader", Can: "project.see history.read", By: "p-1", Since: at}},
		Groups:  []persistence.AccessGroup{{ID: "g-1", Name: "Design", Source: persistence.GroupHere, By: "p-1", Since: at}, {ID: "g-2", Name: "Design", Source: persistence.GroupSignIn, Issuer: "https://service.example", Sent: "there-2", By: "-", Since: at}},
		Members: []persistence.AccessMember{{Group: "g-1", Person: "", By: "p-1", Since: at}, {Group: "g-1", Person: "p-2", By: "p-1", Since: at}},
		Grants: []persistence.AccessGrant{
			{ID: "a-1", Kind: persistence.ByGroup, Who: "g-1", Role: "r-1", Scope: persistence.ScopeProject, What: "shop", By: "p-1", Since: at, Until: at.Add(time.Hour)},
			{ID: "a-2", Kind: persistence.ByPerson, Who: "", Role: "owns", Scope: persistence.ScopeAll, Since: at},
			{ID: "a-3", Kind: persistence.ByMail, Who: "eve@example.org", Role: "looks", Scope: persistence.ScopeProject, What: "store", By: "p-1", Since: at.Add(time.Minute)},
		},
		SignIns: []persistence.AccessSignIn{{Person: "p-2", Made: at}},
	}
	put(all, persistence.Access{})
	is(all, "all at once")

	// One of the two groups with that name would be there twice: nothing of this step is written.
	if r.Put(ctx, map[string][]persistence.ProjectPerson{"third": {{Kind: "person", May: "owns", Since: at}}}, nil, persistence.AccessChange{Now: persistence.Access{
		Roles:  []persistence.AccessRole{{ID: "r-2", Name: "Other", Can: "project.see", Since: at}},
		Groups: []persistence.AccessGroup{{ID: "g-3", Name: "Design", Source: persistence.GroupHere, Since: at}},
	}}) == nil {
		t.Error("two groups of the same kind have one name")
	}
	is(all, "after something that did not work")
	if rows, err := r.All(ctx); err != nil || len(rows) != 2 {
		t.Errorf("a project of a step that did not work is there: %+v %v", rows, err)
	}

	all.Roles[0].Name, all.Roles[0].Can = "Guest", "project.see"
	all.Groups[0].Name, all.Groups[1].Sent = "Shop", ""
	all.Grants[0].Until, all.Grants[1].Role, all.Grants[1].Until = time.Time{}, "r-1", at.Add(time.Minute)
	all.SignIns[0].Made = at.Add(time.Second)
	put(all, persistence.Access{})
	is(all, "with other values")

	if err := r.Rename(ctx, "store", "bakery"); err != nil {
		t.Fatal(err)
	}
	all.Grants[2].What = "bakery"
	is(all, "with another name of a project")

	put(persistence.Access{}, persistence.Access{Members: all.Members[:1], Grants: all.Grants[:1]})
	all.Members, all.Grants = all.Members[1:], all.Grants[1:]
	is(all, "when some of it has gone")
	put(persistence.Access{}, all)
	is(persistence.Access{}, "when all of it has gone")

	// The whole of it in place of what is there, and a line of the history that is there already is written once.
	put(all, persistence.Access{})
	line := []persistence.ProjectChange{{ID: "h-again", Project: "shop", Kind: persistence.ByPerson, Who: "p-2", Was: "looks", By: "p-1", Why: "taken", At: at}}
	for range 2 {
		if err := r.Put(ctx, nil, line, persistence.AccessChange{Now: persistence.Access{Roles: all.Roles, Groups: all.Groups[1:]}, Whole: true}); err != nil {
			t.Fatal(err)
		}
		is(persistence.Access{Roles: all.Roles, Groups: all.Groups[1:]}, "the whole of it")
	}
	changes, err := r.Changes(ctx, "shop", 200)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, c := range changes {
		if c.ID == "h-again" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("one line of the history is there %d times", n)
	}
	if r.Put(ctx, nil, nil, persistence.AccessChange{Now: persistence.Access{Members: all.Members}, Whole: true}) != nil { // of a group that is not in it
		is(persistence.Access{Roles: all.Roles, Groups: all.Groups[1:]}, "after a whole that did not work")
	}
	if err := r.Put(ctx, nil, nil, persistence.AccessChange{Whole: true}); err != nil {
		t.Fatal(err)
	}
	is(persistence.Access{}, "nothing is the whole of it")
}
