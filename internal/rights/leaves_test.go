package rights

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"
)

// gone notes who is not here any more, as internal/people does it.
type gone map[string]bool

func (g gone) goes(person string) func() error {
	return func() error { g[person] = true; return nil }
}

func heirs(all map[string]string) func(string) string {
	return func(project string) string {
		if who, named := all[project]; named {
			return who
		}
		return Nobody
	}
}

var noHeir = heirs(nil)

func TestSomebodyIsTakenOut(t *testing.T) {
	b, away := twoProjects(t), gone{}
	b.KnowsPeople(func(person string) bool { return !away[person] })
	ok(t, b.Let("site", Who{Person: "ada", May: Orders}))
	role := aRole(t, b, "Runs it", ChangeInstallation)
	_, _, err := b.Gives(Grant{Kind: ToPerson, Who: "ada", Role: role, Scope: ForAll}, "", both)
	ok(t, err)

	only := (*OnlyOwner)(nil)
	if _, err := b.Leaves("ada", "", false, both, noHeir, away.goes("ada")); !errors.As(err, &only) || !errors.Is(err, ErrLast) || !slices.Equal(only.Projects, []string{"shop"}) {
		t.Fatalf("nobody was asked who owns the shop: %v", err)
	}
	for who, want := range map[string]error{"ada": ErrAway, "gone": ErrAway} {
		away["gone"] = true
		if _, err := b.Leaves("ada", "", false, both, heirs(map[string]string{"shop": who}), away.goes("ada")); !errors.Is(err, want) {
			t.Errorf("%s owns it from now on: %v", who, err)
		}
	}
	refuses := errors.New("no")
	if _, err := b.Leaves("ada", "", false, both, heirs(map[string]string{"shop": "bob"}), func() error { return refuses }); !errors.Is(err, refuses) {
		t.Errorf("they stay, and the book has changed: %v", err)
	}
	if away["ada"] {
		t.Fatal("she is out after a refusal")
	}
	is(t, b, "shop", "ada owns, bob orders")
	has(t, b, "", "ada", ChangeInstallation)

	got, err := b.Leaves("ada", "", false, both, heirs(map[string]string{"shop": "bob", "site": "bob"}), away.goes("ada"))
	ok(t, err)
	if !maps.Equal(got, map[string]string{"shop": "bob"}) {
		t.Errorf("more than was needed went to somebody: %v", got)
	}
	is(t, b, "shop", "bob owns")
	is(t, b, "site", " owns")
	away["ada"] = false // she is let in again, and begins with nothing
	has(t, b, "shop", "ada", 0)
	has(t, b, "", "ada", 0)
	if got := b.Grants(both); len(got) != 2 {
		t.Errorf("what is left: %+v", got)
	}
	changes, err := b.Changes("shop")
	ok(t, err)
	if !slices.ContainsFunc(changes, func(c Change) bool { return c.Person == "ada" && c.Was == Owns && c.Now == None && c.Why == left }) {
		t.Errorf("it is not noted that she has left: %+v", changes)
	}

	if _, err := b.Leaves("", "bob", false, both, noHeir, away.goes("")); err == nil || away[""] {
		t.Error("the first person is out")
	}
}

func TestSomebodyIsBlocked(t *testing.T) {
	b, away := twoProjects(t), gone{}
	b.KnowsPeople(func(person string) bool { return !away[person] })
	role := aRole(t, b, "Reader", reader)
	_, _, err := b.Gives(Grant{Kind: ToPerson, Who: "ada", Role: role, Scope: ForProject, Project: "site"}, "", both)
	ok(t, err)
	ctx, stop := b.While(t.Context(), func() bool { return b.In("site", "ada").Has(SeeProject) })
	defer stop()
	if _, err := b.Leaves("ada", "", true, both, noHeir, away.goes("ada")); !errors.Is(err, ErrLast) || away["ada"] || ctx.Err() != nil {
		t.Fatalf("the last owner is blocked: %v", err)
	}
	_, err = b.Leaves("ada", "", true, both, heirs(map[string]string{"shop": "bob"}), away.goes("ada"))
	ok(t, err)
	if ctx.Err() == nil {
		t.Error("what she has open goes on")
	}
	if b.In("shop", "ada")|b.In("site", "ada")|b.Here("ada") != 0 {
		t.Error("she has something while she is blocked")
	}
	is(t, b, "shop", "ada owns, bob owns")
	away["ada"] = false
	has(t, b, "shop", "ada", InProject)
	has(t, b, "site", "ada", reader)
}

// Whoever lets somebody go gives their project to nobody with a right that they do not have themselves.
func TestWhoNamesTheNextOwner(t *testing.T) {
	b, away := twoProjects(t), gone{}
	b.KnowsPeople(func(person string) bool { return !away[person] })
	users, all := aRole(t, b, "Keeps the users", ChangeUsers), aRole(t, b, "All of it", InProject)
	_, _, err := b.Gives(Grant{Kind: ToPerson, Who: "dora", Role: users, Scope: ForAll}, "", both)
	ok(t, err)
	leaves := func(who string) error {
		_, err := b.Leaves("ada", "dora", false, both, heirs(map[string]string{"shop": who}), away.goes("ada"))
		return err
	}
	lacks(t, leaves("bob"), InProject, "shop")
	_, _, err = b.Gives(Grant{Kind: ToPerson, Who: "dora", Role: all, Scope: ForProject, Project: "shop", Until: time.Now().Add(time.Hour), By: "ada"}, "", both)
	ok(t, err)
	lacks(t, leaves("bob"), InProject, "shop") // an owner has it for good, and she has not
	for _, one := range b.Grants([]string{"shop"}) {
		if one.Role == all {
			_, _, err = b.Gives(Grant{Role: all, Scope: ForProject, Project: "shop", By: "ada"}, one.ID, both)
		}
	}
	ok(t, err)
	if err := leaves("dora"); !errors.Is(err, ErrSelf) {
		t.Errorf("she takes it herself: %v", err)
	}
	ok(t, leaves("bob"))
	is(t, b, "shop", "bob owns, dora ")
}
