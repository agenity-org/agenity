package rights

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func aGroup(t *testing.T, b *Book, name string, members ...string) string {
	t.Helper()
	is, err := b.MakeGroup(name, members, "")
	ok(t, err)
	return is.ID
}

func (g Group) persons() string {
	var all []string
	for _, one := range g.Members {
		all = append(all, one.Person)
	}
	slices.Sort(all)
	return strings.Join(all, " ")
}

// groups asks who is in which group: now, and after a restart.
func groups(t *testing.T, b *Book, want string) {
	t.Helper()
	for when, b := range map[string]*Book{"now": b, "after a restart": aBook(t, b.repo.(*disk))} {
		var all []string
		for _, one := range b.Groups() {
			all = append(all, one.Name+": "+one.persons())
		}
		if got := strings.Join(all, ", "); got != want {
			t.Errorf("%s the groups are %q, want %q", when, got, want)
		}
	}
}

func TestAGroupGivesAndTakes(t *testing.T) {
	b := twoProjects(t)
	design := aGroup(t, b, " The  designers ", "eve")
	groups(t, b, "The designers: eve")
	has(t, b, "shop", "eve", 0)
	_, _, err := b.Gives(Grant{Kind: ToGroup, Who: design, Role: string(Orders), Scope: ForProject, Project: "shop", By: "ada"}, "", both)
	ok(t, err)
	has(t, b, "shop", "eve", Orders.Can())
	has(t, b, "site", "eve", 0)

	var gone []string
	b.Tells(func(person string) { gone = append(gone, person) })
	was, is, err := b.ChangeGroup(design, nil, []string{"dan", "dan", "eve"}, nil, "ada", both)
	ok(t, err)
	if was.persons() != "eve" || is.persons() != "dan eve" {
		t.Errorf("from %q to %q", was.persons(), is.persons())
	}
	has(t, b, "shop", "dan", Orders.Can())
	if len(gone) > 0 {
		t.Errorf("%v have less", gone)
	}

	// Who leaves the group loses only what the group gave them.
	ok(t, b.Let("shop", Who{Person: "eve", May: Looks, By: "ada"}))
	name := "Design"
	_, _, err = b.ChangeGroup(design, &name, nil, []string{"eve", "nobody"}, "ada", both)
	ok(t, err)
	groups(t, b, "Design: dan")
	has(t, b, "shop", "eve", Looks.Can())
	if !slices.Equal(gone, []string{"eve"}) {
		t.Errorf("%v have less", gone)
	}

	// With the group goes all that it has.
	_, err = b.EndGroup(design, "ada")
	ok(t, err)
	groups(t, b, "")
	has(t, b, "shop", "dan", 0)
	if !slices.Equal(gone, []string{"eve", "dan"}) {
		t.Errorf("%v have less", gone)
	}
	for _, one := range b.Grants(both) {
		if one.Kind == ToGroup {
			t.Errorf("there is still %+v", one)
		}
	}
	if _, err := b.EndGroup(design, "ada"); !errors.Is(err, ErrNoGroup) {
		t.Errorf("a group that there is not: %v", err)
	}
}

// Who puts somebody into a group gives them all that the group has.
func TestWhoPutsSomebodyIntoAGroup(t *testing.T) {
	b := twoProjects(t)
	id := aRole(t, b, "Keeps the users", ChangeUsers)
	_, _, err := b.Gives(Grant{Kind: ToPerson, Who: "carl", Role: id, Scope: ForAll}, "", both)
	ok(t, err)
	shop := aGroup(t, b, "Shop")
	_, _, err = b.Gives(Grant{Kind: ToGroup, Who: shop, Role: string(Orders), Scope: ForProject, Project: "shop", By: "ada"}, "", both)
	ok(t, err)

	name := "Shops"
	_, _, err = b.ChangeGroup(shop, &name, []string{"carl"}, nil, "carl", both) // himself
	lacks(t, err, Orders.Can()|ChangePeople, "shop")
	_, _, err = b.ChangeGroup(shop, nil, []string{"dan"}, nil, "carl", both)
	lacks(t, err, Orders.Can()|ChangePeople, "shop")
	groups(t, b, "Shop: ")

	// He can give a name, and take somebody out.
	_, _, err = b.ChangeGroup(shop, nil, []string{"dan"}, nil, "ada", both)
	ok(t, err)
	_, _, err = b.ChangeGroup(shop, &name, nil, []string{"dan"}, "carl", both)
	ok(t, err)
	groups(t, b, "Shops: ")

	// A group never makes an owner, so the last one stays.
	_, _, err = b.Gives(Grant{Kind: ToGroup, Who: shop, Role: string(Owns), Scope: ForProject, Project: "shop", By: "ada"}, "", both)
	ok(t, err)
	_, _, err = b.ChangeGroup(shop, nil, []string{"bob"}, nil, "ada", both)
	ok(t, err)
	has(t, b, "shop", "bob", Owns.Can())
	if _, err := b.TakesBack(ofRow("shop", Who{Person: "ada"}).ID, "bob", both); !errors.Is(err, ErrLast) {
		t.Errorf("the last owner goes: %v", err)
	}
}

func TestAGroupThatCannotBe(t *testing.T) {
	b := twoProjects(t)
	b.KnowsPeople(func(person string) bool { return person != "gone" })
	aGroup(t, b, "Design")
	for name, members := range map[string][]string{"": nil, "  ": nil, "design": nil, strings.Repeat("a", 61): nil, "New": {"gone"}, "Newer": {Nobody}} {
		if is, err := b.MakeGroup(name, members, ""); err == nil {
			t.Errorf("there is the group %q with %v", is.Name, is.Members)
		}
	}
	no := errors.New("no")
	if _, err := b.MakeGroup("New", nil, "", func() error { return no }); !errors.Is(err, no) {
		t.Errorf("who may not make one makes one: %v", err)
	}
	groups(t, b, "Design: ")
}

func TestGroupsOfTheSignIn(t *testing.T) {
	b := twoProjects(t)
	at := time.Now().UTC().Truncate(time.Second)
	says := func(person string, made time.Time, want bool, names ...string) {
		t.Helper()
		changed, err := b.SignedIn(person, "", names, made)
		ok(t, err)
		if changed != want {
			t.Errorf("changed is %v", changed)
		}
	}
	says("eve", at, true, "/eng", "/all", "/eng")
	says("dan", at, true, "/all")
	groups(t, b, "/all: dan eve, /eng: eve")
	says("eve", at, false, "/boss") // the same sign-in is heard once
	eng := b.Groups()[1]
	_, _, err := b.Gives(Grant{Kind: ToGroup, Who: eng.ID, Role: string(Orders), Scope: ForProject, Project: "shop", By: "ada"}, "", both)
	ok(t, err)
	has(t, b, "shop", "eve", Orders.Can())

	// Nobody changes here who is in it.
	name := "Mine"
	if _, _, err := b.ChangeGroup(eng.ID, &name, nil, nil, "", both); !errors.Is(err, ErrFromSignIn) {
		t.Errorf("it gets a name: %v", err)
	}
	if _, _, err := b.ChangeGroup(eng.ID, nil, []string{"dan"}, nil, "", both); !errors.Is(err, ErrFromSignIn) {
		t.Errorf("somebody is put into it: %v", err)
	}
	if _, err := b.EndGroup(eng.ID, ""); !errors.Is(err, ErrFromSignIn) {
		t.Errorf("it is removed: %v", err)
	}

	// The next sign-in says the same, and after it one of in between still counts for nothing.
	says("eve", at.Add(10*time.Minute), false, "/all", "/eng")
	says("eve", at.Add(5*time.Minute), false)
	has(t, b, "shop", "eve", Orders.Can())

	var gone []string
	b.Tells(func(person string) { gone = append(gone, person) })
	says("eve", at.Add(20*time.Minute), true, "/all")
	has(t, b, "shop", "eve", 0)
	if !slices.Equal(gone, []string{"eve"}) {
		t.Errorf("%v have less", gone)
	}
	groups(t, b, "/all: dan eve, /eng: ") // it stays: it has a role here
	says("eve", at.Add(15*time.Minute), false, "/all", "/eng")
	b = aBook(t, b.repo.(*disk))
	says("eve", at.Add(15*time.Minute), false, "/all", "/eng") // nor after a restart
	has(t, b, "shop", "eve", 0)

	says("eve", at.Add(30*time.Minute), true) // it says nothing of groups
	says("dan", at.Add(30*time.Minute), true, "/eng")
	groups(t, b, "/eng: dan")
	for _, one := range b.Grants(both) {
		if one.Kind == ToGroup {
			_, err := b.TakesBack(one.ID, "ada", both)
			ok(t, err)
		}
	}
	says("dan", at.Add(40*time.Minute), true)
	groups(t, b, "")
}

// What a sign-in names is bounded, and a name that is none is left out.
func TestWhatASignInNames(t *testing.T) {
	b := twoProjects(t)
	names := []string{"", "  ", "a\nb", strings.Repeat("x", 201), "Eng", "eng"}
	_, err := b.SignedIn("eve", "", names, time.Now())
	ok(t, err)
	if got := len(b.Groups()); got != 2 {
		t.Errorf("there are %d groups", got)
	}
	names = nil
	for i := range 300 {
		names = append(names, fmt.Sprint("group ", i))
	}
	_, err = b.SignedIn("eve", "", names, time.Now().Add(time.Minute))
	ok(t, err)
	if got := len(b.Groups()); got != mostOfSignIn {
		t.Errorf("there are %d groups", got)
	}
	if _, err := b.SignedIn(Nobody, "", []string{"Eng"}, time.Now().Add(time.Hour)); err != nil || len(b.Groups()) != mostOfSignIn {
		t.Errorf("nobody is in a group: %v", err)
	}
}

// Who was taken out and comes back is in the groups that their sign-in says, and in none that was kept here.
func TestWhoComesBackAndTheirGroups(t *testing.T) {
	b := twoProjects(t)
	at := time.Now().UTC().Truncate(time.Second)
	_, err := b.SignedIn("bob", "", []string{"/eng"}, at)
	ok(t, err)
	aGroup(t, b, "Design", "bob")
	_, err = b.Leaves("bob", "", false, both, noHeir, func() error { return nil })
	ok(t, err)
	groups(t, b, "Design: ")
	_, err = b.SignedIn("bob", "", []string{"/eng"}, at)
	ok(t, err)
	groups(t, b, "/eng: bob, Design: ")
}

// The newest sign-in counts, also when it has changed nothing and Agenity has started again since.
func TestAnOlderSignInAfterANewOne(t *testing.T) {
	b := twoProjects(t)
	at := time.Now().UTC().Truncate(time.Second)
	ok(t, second(b.SignedIn("bob", "", []string{"/eng"}, at)))
	for seconds, names := range map[int][]string{10: {"/all"}, 40: {"/all"}} {
		ok(t, second(b.SignedIn("eve", "", names, at.Add(time.Duration(seconds)*time.Second))))
	}
	for when, b := range map[string]*Book{"now": b, "after a restart": aBook(t, b.repo.(*disk))} {
		if changed, err := b.SignedIn("eve", "", []string{"/all", "/eng"}, at.Add(30*time.Second)); changed || err != nil {
			t.Errorf("%s an older one counts: %v", when, err)
		}
	}
	groups(t, b, "/all: eve, /eng: bob")
}

// A request that was under way while somebody was taken out puts them into no group, and when they come back no older sign-in counts.
func TestASignInOfSomebodyWhoIsOut(t *testing.T) {
	b, away := twoProjects(t), gone{}
	b.KnowsPeople(func(person string) bool { return !away[person] })
	at := time.Now().UTC().Truncate(time.Second)
	ok(t, second(b.SignedIn("carl", "", []string{"/eng"}, at)))
	ok(t, third(b.Gives(Grant{Kind: ToGroup, Who: b.Groups()[0].ID, Role: string(Orders), Scope: ForProject, Project: "shop", By: "ada"}, "", both)))
	ok(t, second(b.Leaves("carl", "", false, both, noHeir, away.goes("carl"))))
	if changed, err := b.SignedIn("carl", "", []string{"/eng"}, at.Add(time.Second)); changed || err != nil {
		t.Errorf("he is in a group while he is out: %v", err)
	}
	delete(away, "carl")
	if changed, _ := b.SignedIn("carl", "", []string{"/eng"}, at.Add(-time.Second)); changed {
		t.Error("an older sign-in than the newest puts him in")
	}
	has(t, b, "shop", "carl", 0)
	ok(t, second(b.SignedIn("carl", "", []string{"/eng"}, at)))
	has(t, b, "shop", "carl", Orders.Can())
}
