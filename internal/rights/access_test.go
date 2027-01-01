package rights

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// twoProjects are shop, which ada owns with bob, who orders in it, and site, which the first person owns.
func twoProjects(t *testing.T) *Book {
	t.Helper()
	b := aBook(t, onDisk(t))
	ok(t, b.Begins("shop", "ada"))
	ok(t, b.Begins("site", ""))
	ok(t, b.Let("shop", Who{Person: "bob", May: Orders, By: "ada"}))
	return b
}

var both = []string{"shop", "site"}

// has asks what somebody has in a project, "" for the installation: now, and after a restart.
func has(t *testing.T, b *Book, project, person string, want Can) {
	t.Helper()
	for when, b := range map[string]*Book{"now": b, "after a restart": aBook(t, b.repo.(*disk))} {
		got := b.In(project, person)
		if project == "" {
			got = b.Here(person)
		}
		if got != want {
			t.Errorf("%s %q has %q in %q, want %q", when, person, got, project, want)
		}
	}
}

func aRole(t *testing.T, b *Book, name string, can Can) string {
	t.Helper()
	is, err := b.MakeRole(name, can, "")
	ok(t, err)
	return is.ID
}

func lacks(t *testing.T, err error, want Can, in ...string) {
	t.Helper()
	var is *Lacks
	if !errors.As(err, &is) {
		t.Fatalf("somebody gives what they do not have: %v", err)
	}
	if is.Can != want || !slices.Equal(is.In, in) {
		t.Errorf("they lack %q in %q, want %q in %q", is.Can, is.In, want, in)
	}
}

const reader = SeeProject | ReadHistory

// ─── roles ───────────────────────────────────────────────────────

func TestARoleHoldsAtOnce(t *testing.T) {
	b := twoProjects(t)
	id := aRole(t, b, "Reader", reader)
	_, _, err := b.Gives(Grant{Kind: ToPerson, Who: "eve", Role: id, Scope: ForProject, Project: "shop", By: "ada"}, "", both)
	ok(t, err)
	has(t, b, "shop", "eve", reader)
	has(t, b, "site", "eve", 0)

	// bob is no owner, and has no right to change a role, which the caller asks. Here it is that he may only add what he has.
	more := reader | CommentProject | ChangePeople | ChangeProject
	_, err = b.ChangeRole(id, nil, &more, "bob", both)
	lacks(t, err, ChangePeople|ChangeProject, "shop")
	has(t, b, "shop", "eve", reader)

	more = reader | CommentProject
	var gone []string
	b.Tells(func(person string) { gone = append(gone, person) })
	_, err = b.ChangeRole(id, nil, &more, "ada", both)
	ok(t, err)
	has(t, b, "shop", "eve", more)
	if len(gone) != 0 {
		t.Errorf("%q have lost something by a right more", gone)
	}

	// Whoever has the role open hears that a right of it is gone, and it is gone although the database does not work.
	ctx, stop := b.While(t.Context(), func() bool { return b.Of("shop", "eve").Has(CommentProject) })
	defer stop()
	less := reader
	b.repo.(*disk).broken.Store(true)
	if _, err := b.ChangeRole(id, nil, &less, "ada", both); !errors.Is(err, ErrNotKept) {
		t.Errorf("a right was taken away and not written down: %v", err)
	}
	b.repo.(*disk).broken.Store(false)
	if <-ctx.Done(); b.Of("shop", "eve") != reader || !slices.Equal(gone, []string{"eve"}) {
		t.Errorf("eve has %q, and %q have lost something", b.Of("shop", "eve"), gone)
	}
}

func TestWhatARoleCanBe(t *testing.T) {
	b := twoProjects(t)
	id := aRole(t, b, "  Night   shift ", Looks.Can()|OrderWork)
	for what, err := range map[string]error{
		"no right":                  second(b.MakeRole("a", 0, "")),
		"everything on the machine": second(b.MakeRole("a", SeeProject|SeeMachine, "")),
		"work that nobody can read": second(b.MakeRole("a", SeeProject|OrderWork, "")),
		"no name":                   second(b.MakeRole(" \n ", reader, "")),
		"a long name":               second(b.MakeRole(strings.Repeat("a", 61), reader, "")),
		"the name of a built-in":    second(b.MakeRole("owner", reader, "")),
		"the name of another one":   second(b.MakeRole("night shift", reader, "")),
		"a built-in is changed":     second(b.ChangeRole("owns", nil, new(Can), "", both)),
		"a built-in is removed":     second(b.EndRole("looks", "orders", "", both)),
		"one that there is not":     second(b.EndRole("r-none", "orders", "", both)),
	} {
		if err == nil {
			t.Errorf("a role with %s", what)
		}
	}
	name := "Nights"
	_, err := b.ChangeRole(id, &name, nil, "", both)
	ok(t, err)
	if all := aBook(t, b.repo.(*disk)).Roles(); len(all) != 4 || !all[0].BuiltIn || all[3].Name != "Nights" || all[3].Can != Looks.Can()|OrderWork {
		t.Errorf("the roles: %+v", all)
	}
	all := []string{}
	for _, one := range Permissions() {
		all = append(all, one.ID)
	}
	if slices.Contains(all, "machine.see") || len(all) != 10 {
		t.Errorf("a role can have %q", all)
	}
}

func second[T any](_ T, err error) error { return err }

func TestWhoeverHasARoleGetsAnotherOneWhenItGoes(t *testing.T) {
	b := twoProjects(t)
	id := aRole(t, b, "Reader", reader)
	for _, one := range []Grant{
		{Kind: ToPerson, Who: "eve", Scope: ForProject, Project: "shop"},
		{Kind: ToMail, Who: "zoe@example.org", Scope: ForProject, Project: "shop"},
	} {
		one.Role, one.By = id, "ada"
		_, _, err := b.Gives(one, "", both)
		ok(t, err)
	}
	for instead, want := range map[string]error{"": ErrStillHas, id: ErrStillHas, "r-none": ErrStillHas} {
		if _, err := b.EndRole(id, instead, "", both); !errors.Is(err, want) {
			t.Errorf("a role goes that somebody has, for %q: %v", instead, err)
		}
	}
	_, err := b.EndRole(id, "orders", "", both) // the first person is not in shop
	lacks(t, err, CommentProject|OrderWork|ChangePeople, "shop")
	_, err = b.EndRole(id, "orders", "ada", both)
	ok(t, err)
	is(t, b, "shop", "ada owns, bob orders, eve orders, zoe@example.org orders")
	if len(b.Roles()) != 3 {
		t.Error("the role is still there")
	}
}

// ─── what is given ───────────────────────────────────────────────

func TestNobodyRaisesThemselves(t *testing.T) {
	b := twoProjects(t)
	all := aRole(t, b, "Runs it", InProject|ChangeUsers|ChangeInstallation)
	people := aRole(t, b, "Lets people in", SeeProject|ChangePeople)
	users := aRole(t, b, "Keeps the users", ChangeUsers)
	_, _, err := b.Gives(Grant{Kind: ToPerson, Who: "carl", Role: users, Scope: ForAll}, "", both)
	ok(t, err)
	has(t, b, "", "carl", ChangeUsers)
	_, _, err = b.Gives(Grant{Kind: ToPerson, Who: "dora", Role: people, Scope: ForProject, Project: "shop", By: "ada"}, "", both)
	ok(t, err)

	for what, one := range map[string]Grant{
		"carl for everything":       {Kind: ToPerson, Who: "carl", Role: all, Scope: ForAll, By: "carl"},
		"carl in a project":         {Kind: ToPerson, Who: "carl", Role: "looks", Scope: ForProject, Project: "shop", By: "carl"},
		"carl somebody else":        {Kind: ToPerson, Who: "eve", Role: all, Scope: ForAll, By: "carl"},
		"carl somebody in shop":     {Kind: ToPerson, Who: "eve", Role: "looks", Scope: ForProject, Project: "shop", By: "carl"},
		"carl a reader of all":      {Kind: ToPerson, Who: "eve", Role: "looks", Scope: ForAll, By: "carl"},
		"bob, who says nothing":     {Kind: ToPerson, Who: "eve", Role: "looks", Scope: ForProject, Project: "shop", By: "bob"},
		"bob himself":               {Kind: ToPerson, Who: "bob", Role: "owns", Scope: ForProject, Project: "shop", By: "bob"},
		"dora an owner":             {Kind: ToPerson, Who: "eve", Role: "owns", Scope: ForProject, Project: "shop", By: "dora"},
		"dora herself":              {Kind: ToPerson, Who: "dora", Role: people, Scope: ForProject, Project: "shop", By: "dora", Until: time.Now().Add(time.Hour)},
		"ada for everything":        {Kind: ToPerson, Who: "eve", Role: "looks", Scope: ForAll, By: "ada"},
		"the first person in shop":  {Kind: ToPerson, Who: "eve", Role: "looks", Scope: ForProject, Project: "shop"},
		"the first one everything":  {Kind: ToPerson, Who: "eve", Role: "looks", Scope: ForAll},
		"nobody":                    {Kind: ToPerson, Who: "eve", Role: "looks", Scope: ForProject, Project: "shop", By: Nobody},
		"to nobody":                 {Kind: ToPerson, Who: Nobody, Role: "looks", Scope: ForProject, Project: "shop", By: "ada"},
		"a role that there is not":  {Kind: ToPerson, Who: "eve", Role: "r-none", Scope: ForProject, Project: "shop", By: "ada"},
		"a project that is not":     {Kind: ToPerson, Who: "eve", Role: "looks", Scope: ForProject, Project: "none", By: "ada"},
		"the installation in shop":  {Kind: ToPerson, Who: "eve", Role: users, Scope: ForProject, Project: "shop", By: "ada"},
		"a kind that is not":        {Kind: "team", Who: "eve", Role: "looks", Scope: ForProject, Project: "shop", By: "ada"},
		"a scope that is not":       {Kind: ToPerson, Who: "eve", Role: "looks", Scope: "label", Project: "shop", By: "ada"},
		"a group that is not":       {Kind: ToGroup, Who: "g-none", Role: "looks", Scope: ForProject, Project: "shop", By: "ada"},
		"what has ended already":    {Kind: ToPerson, Who: "eve", Role: "looks", Scope: ForProject, Project: "shop", By: "ada", Until: time.Now().Add(-time.Minute)},
		"an address that is none":   {Kind: ToMail, Who: "eve", Role: "looks", Scope: ForProject, Project: "shop", By: "ada"},
		"bob what he has, to ada":   {Kind: ToPerson, Who: "ada", Role: "orders", Scope: ForAll, By: "bob"},
		"what somebody has already": {Kind: ToPerson, Who: "bob", Role: "looks", Scope: ForProject, Project: "shop", By: "ada"},
	} {
		if _, _, err := b.Gives(one, "", both); err == nil {
			t.Errorf("%s: it was given", what)
		}
	}
	for who, want := range map[string]Can{"carl": 0, "eve": 0, "bob": Orders.Can(), "dora": SeeProject | ChangePeople, "ada": InProject, "": 0} {
		has(t, b, "shop", who, want)
	}
	has(t, b, "", "carl", ChangeUsers)
	has(t, b, "", "eve", 0)

	// Nor by what they have: not longer, not more, not for more.
	mine := func(who string) Grant {
		t.Helper()
		all := b.Grants(both)
		i := slices.IndexFunc(all, func(one Grant) bool { return one.Who == who })
		if i < 0 {
			t.Fatalf("%s has nothing", who)
		}
		return all[i]
	}
	for _, now := range []Grant{{Role: "owns", Scope: ForProject, Project: "shop"}, {Role: people, Scope: ForAll}, {Role: people, Scope: ForProject, Project: "site"}} {
		now.By = "dora"
		if _, _, err := b.Gives(now, mine("dora").ID, both); err == nil {
			t.Errorf("dora has made hers to %+v", now)
		}
	}
	can := InProject
	if _, err := b.ChangeRole(people, nil, &can, "dora", both); !errors.Is(err, ErrSelf) {
		t.Errorf("dora puts more into the role that she has: %v", err)
	}
	// Less is their own affair.
	_, now, err := b.Gives(Grant{Role: people, Scope: ForProject, Project: "shop", Until: time.Now().Add(time.Hour), By: "dora"}, mine("dora").ID, both)
	ok(t, err)
	if _, _, err := b.Gives(Grant{Role: people, Scope: ForProject, Project: "shop", By: "dora"}, now.ID, both); err == nil {
		t.Error("dora takes away an end that she has set")
	}
	_, err = b.TakesBack(mine("bob").ID, "bob", both)
	ok(t, err)
	has(t, b, "shop", "bob", 0)
}

func TestNobodyGivesForLongerThanTheyHaveIt(t *testing.T) {
	b := twoProjects(t)
	friday := time.Now().Add(48 * time.Hour)
	role := aRole(t, b, "Nearly an owner", InProject)
	_, _, err := b.Gives(Grant{Kind: ToPerson, Who: "dora", Role: role, Scope: ForProject, Project: "shop", Until: friday, By: "ada"}, "", both)
	ok(t, err)
	give := Grant{Kind: ToPerson, Who: "eve", Role: "looks", Scope: ForProject, Project: "shop", By: "dora"}
	_, _, err = b.Gives(give, "", both)
	lacks(t, err, Looks.Can()|ChangePeople, "shop")
	give.Until = friday.Add(time.Hour)
	_, _, err = b.Gives(give, "", both)
	lacks(t, err, Looks.Can()|ChangePeople, "shop")
	give.Until = friday.Add(-time.Hour)
	_, _, err = b.Gives(give, "", both)
	ok(t, err)
	has(t, b, "shop", "eve", Looks.Can())
	if err := b.LetGo("shop", "ada", "", "dora"); !errors.Is(err, ErrLast) {
		t.Errorf("the last owner goes, and somebody has all rights until Friday: %v", err)
	}
}

func TestTheLastOwnerStays(t *testing.T) {
	b := twoProjects(t)
	b.KnowsPeople(func(person string) bool { return person != "gone" })
	role := aRole(t, b, "Nearly an owner", InProject)
	everything := Grant{Kind: ToPerson, Who: "dora", Role: role, Scope: ForProject, Project: "shop", By: "ada"}
	_, _, err := b.Gives(everything, "", both)
	ok(t, err)
	row := ""
	for _, one := range b.Grants([]string{"shop"}) {
		if one.Who == "ada" {
			row = one.ID
		}
	}
	for what, change := range map[string]func() error{
		"goes":          func() error { return second(b.TakesBack(row, "dora", both)) },
		"takes her own": func() error { return second(b.TakesBack(row, "ada", both)) },
		"has less": func() error {
			return third(b.Gives(Grant{Role: "orders", Scope: ForProject, Project: "shop", By: "ada"}, row, both))
		},
		"has an end": func() error {
			return third(b.Gives(Grant{Role: "owns", Scope: ForProject, Project: "shop", Until: time.Now().Add(time.Hour), By: "ada"}, row, both))
		},
		"goes to site": func() error {
			return third(b.Gives(Grant{Role: "owns", Scope: ForProject, Project: "site", By: "ada"}, row, both))
		},
		"another role": func() error {
			return third(b.Gives(Grant{Role: role, Scope: ForProject, Project: "shop", By: "ada"}, row, both))
		},
		"has let her in": func() error { return b.Let("shop", Who{Person: "ada", May: Looks, By: "dora"}) },
	} {
		if err := change(); err == nil {
			t.Errorf("the last owner %s", what)
		}
	}
	is(t, b, "shop", "ada owns, bob orders, dora ")

	// Somebody who does not use this Agenity any more is no owner who is left.
	b.KnowsPeople(nil)
	ok(t, b.Let("shop", Who{Person: "gone", May: Owns, By: "ada"}))
	b.KnowsPeople(func(person string) bool { return person != "gone" })
	if err := b.LetGo("shop", "ada", "", "ada"); !errors.Is(err, ErrLast) {
		t.Errorf("only somebody who is gone owns it now: %v", err)
	}
	if can := b.Of("shop", "gone"); can != 0 {
		t.Errorf("somebody who is gone has %q", can)
	}
}

func third[A, B any](_ A, _ B, err error) error { return err }

func TestAnEndHoldsToTheMinute(t *testing.T) {
	d := onDisk(t)
	synctest.Test(t, func(t *testing.T) {
		b := aBook(t, d)
		ok(t, b.Begins("shop", "ada"))
		heard := make(chan string, 9)
		b.Tells(func(person string) { heard <- person })
		_, _, err := b.Gives(Grant{Kind: ToPerson, Who: "eve", Role: "orders", Scope: ForProject, Project: "shop", Until: time.Now().Add(time.Hour), By: "ada"}, "", both[:1])
		ok(t, err)
		ctx, stop := b.While(t.Context(), func() bool { return b.Of("shop", "eve").Has(SeeProject) })
		defer stop()
		time.Sleep(time.Hour - time.Second)
		synctest.Wait()
		if ctx.Err() != nil || b.Of("shop", "eve") != Orders.Can() {
			t.Error("it has ended before its time")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if ctx.Err() == nil || b.Of("shop", "eve") != 0 {
			t.Error("what was open goes on after the end")
		}
		if who := <-heard; who != "eve" {
			t.Errorf("%q has lost something", who)
		}
		if left := b.Grants(both[:1]); len(left) != 1 {
			t.Errorf("what is over is still written down: %+v", left)
		}
		all, err := b.Changes("shop")
		ok(t, err)
		if i := slices.IndexFunc(all, func(c Change) bool { return c.Why == over }); i < 0 || all[i].Was == None || all[i].Now != None || all[i].By != Nobody {
			t.Errorf("nobody can read that it has ended: %+v", all)
		}
	})
}

func TestWhatIsForEverything(t *testing.T) {
	b := twoProjects(t)
	_, _, err := b.Gives(Grant{Kind: ToPerson, Who: "eve", Role: "looks", Scope: ForAll}, "", both)
	lacks(t, err, Looks.Can(), "shop") // the first person is not in it
	ok(t, b.Let("shop", Who{May: Owns, By: "ada"}))
	_, _, err = b.Gives(Grant{Kind: ToPerson, Who: "eve", Role: "looks", Scope: ForAll}, "", both)
	ok(t, err)
	ok(t, b.Begins("later", "bob"))
	for project, want := range map[string]Can{"shop": Looks.Can(), "site": Looks.Can(), "later": Looks.Can(), "default": 0, "": 0, "/": 0, "never": 0} {
		if got := b.Of(project, "eve"); got != want {
			t.Errorf("eve has %q in %q, want %q", got, project, want)
		}
	}
	has(t, b, "", "eve", 0)
	if all := b.People("later"); len(all) != 2 || all[1].Person != "eve" || len(all[1].Also) != 1 || !all[1].Also[0].All {
		t.Errorf("bob does not see who reads in his project: %+v", all)
	}
	if err := b.Free("shop", "eve"); err == nil {
		t.Error("eve can begin a project with the name of one that is not hers")
	}
}

func TestWhatGoesWithAProject(t *testing.T) {
	b := twoProjects(t)
	role := aRole(t, b, "Reader", reader)
	give := Grant{Kind: ToPerson, Who: "eve", Role: role, Scope: ForProject, Project: "shop", By: "ada"}
	_, _, err := b.Gives(give, "", both)
	ok(t, err)
	ok(t, b.Renamed("shop", "store"))
	has(t, b, "store", "eve", reader)
	has(t, b, "shop", "eve", 0)
	ok(t, b.Ends("store", "ada"))
	has(t, b, "store", "eve", 0)
	ok(t, b.Begins("store", "ada"))
	has(t, b, "store", "eve", 0)
}

func TestWhatWaitsForAnAddressAndForAnotherID(t *testing.T) {
	b := twoProjects(t)
	role := aRole(t, b, "Reader", reader)
	for _, one := range []Grant{{Kind: ToMail, Who: " Eve@Example.org", Role: role, Scope: ForProject, Project: "shop", By: "ada"}, {Kind: ToMail, Who: "eve@example.org", Role: role, Scope: ForProject, Project: "site"}} {
		_, _, err := b.Gives(one, "", both)
		ok(t, err)
	}
	if b.Of("shop", "") != 0 {
		t.Error("who has not come yet is the first person")
	}
	into, err := b.Came("eve", "EVE@example.org")
	ok(t, err)
	if !slices.Equal(into, both) {
		t.Errorf("she has come into %q", into)
	}
	has(t, b, "shop", "eve", reader)
	ok(t, b.Becomes("eve", "eva"))
	has(t, b, "shop", "eve", 0)
	has(t, b, "site", "eva", reader)
}

// ─── the database ────────────────────────────────────────────────

func TestNothingIsGivenThatIsNotWrittenDown(t *testing.T) {
	b := twoProjects(t)
	role := aRole(t, b, "Reader", reader)
	b.repo.(*disk).broken.Store(true)
	if third(b.Gives(Grant{Kind: ToPerson, Who: "eve", Role: role, Scope: ForProject, Project: "shop", By: "ada"}, "", both)) == nil || second(b.MakeRole("Other", reader, "")) == nil {
		t.Error("it was given, and is gone after a restart")
	}
	if b.Of("shop", "eve") != 0 || len(b.Roles()) != 4 {
		t.Error("it holds although it is not written down")
	}
}

func TestNobodyServesWithWhatTheyDoNotKnow(t *testing.T) {
	for what, all := range map[string]persistence.Access{
		"a permission": {Roles: []persistence.AccessRole{{ID: "r", Name: "r", Can: "project.see project.fly"}}},
		"a role":       {Grants: []persistence.AccessGrant{{ID: "a", Kind: ToPerson, Who: "eve", Role: "r-none", Scope: ForAll}}},
		"a scope":      {Grants: []persistence.AccessGrant{{ID: "a", Kind: ToPerson, Who: "eve", Role: "looks", Scope: "label"}}},
		"a kind":       {Grants: []persistence.AccessGrant{{ID: "a", Kind: "team", Who: "eve", Role: "looks", Scope: ForAll}}},
		"a source":     {Groups: []persistence.AccessGroup{{ID: "g", Name: "g", Source: "elsewhere"}}},
	} {
		d := onDisk(t)
		ok(t, d.Put(t.Context(), nil, nil, persistence.AccessChange{Now: all}))
		if _, err := Open(t.Context(), d); err == nil || !strings.Contains(err.Error(), "later version") {
			t.Errorf("%s that nobody knows: %v", what, err)
		}
	}
}

// The rows of the projects are those of before: what an older version reads, and what a project gives whoever is in it.
func TestWhatIsInTheRowsStays(t *testing.T) {
	b := twoProjects(t)
	was, err := b.repo.All(t.Context())
	ok(t, err)
	role := aRole(t, b, "Reader", reader)
	_, now, err := b.Gives(Grant{Kind: ToPerson, Who: "eve", Role: role, Scope: ForProject, Project: "shop", By: "ada"}, "", both)
	ok(t, err)
	rows := func() map[string]persistence.ProjectPerson {
		all, err := b.repo.All(t.Context())
		ok(t, err)
		is := map[string]persistence.ProjectPerson{}
		for _, one := range all {
			is[one.Project+one.Who] = one
		}
		return is
	}
	want := map[string]persistence.ProjectPerson{}
	for _, one := range was {
		want[one.Project+one.Who] = one
	}
	if !maps.Equal(rows(), want) {
		t.Errorf("the rows are %+v, want %+v", rows(), want)
	}
	// A built-in role without an end is such a row, in one step with what was there before it.
	_, now, err = b.Gives(Grant{Role: "orders", Scope: ForProject, Project: "shop", By: "ada"}, now.ID, both)
	ok(t, err)
	is(t, b, "shop", "ada owns, bob orders, eve orders")
	if all, err := b.repo.Access(t.Context()); err != nil || len(all.Grants) != 0 {
		t.Errorf("it stands at two places: %+v %v", all.Grants, err)
	}
	_, _, err = b.Gives(Grant{Role: "orders", Scope: ForProject, Project: "shop", Until: time.Now().Add(time.Hour), By: "ada"}, now.ID, both)
	ok(t, err)
	if len(rows()) != 3 || b.Of("shop", "eve") != Orders.Can() {
		t.Errorf("with an end it is no row: %+v, %q", rows(), b.Of("shop", "eve"))
	}
}
