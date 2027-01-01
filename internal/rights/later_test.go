package rights

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// ─── a look lasts as long as the right to look ───────────────────

// auditor gives carl the right to look into projects, by a role of his own or by a group.
func auditor(t *testing.T, b *Book, grant Grant) (id string) {
	t.Helper()
	grant.Role, grant.Scope = aRole(t, b, "Auditor", OpenProject), ForAll
	_, now, err := b.Gives(grant, "", both)
	ok(t, err)
	return now.ID
}

func TestALookEndsWithTheRightToLook(t *testing.T) {
	for name, ends := range map[string]func(t *testing.T, b *Book) func() error{
		"the role is taken back": func(t *testing.T, b *Book) func() error {
			id := auditor(t, b, Grant{Kind: ToPerson, Who: "carl"})
			return func() error { return second(b.TakesBack(id, "", both)) }
		},
		"the role can less": func(t *testing.T, b *Book) func() error {
			auditor(t, b, Grant{Kind: ToPerson, Who: "carl"})
			id, can := b.Roles()[len(b.Roles())-1].ID, ChangeInstallation
			return func() error { return second(b.ChangeRole(id, nil, &can, "", both)) }
		},
		"they leave the group that has it": func(t *testing.T, b *Book) func() error {
			group := aGroup(t, b, "Audit", "carl")
			auditor(t, b, Grant{Kind: ToGroup, Who: group})
			return func() error { return third(b.ChangeGroup(group, nil, nil, []string{"carl"}, "", both)) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := twoProjects(t)
			less := ends(t, b)
			ok(t, second(b.Look("shop", "carl", "a check")))
			ctx, stop := b.While(t.Context(), func() bool { return b.Of("shop", "carl").Has(SeeProject) })
			defer stop()
			if b.Of("shop", "carl") != Reading || ctx.Err() != nil {
				t.Fatalf("with a look he has %q", b.Of("shop", "carl"))
			}
			ok(t, less())
			for when, b := range map[string]*Book{"now": b, "after a restart": aBook(t, b.repo.(*disk))} {
				if got := b.Of("shop", "carl"); got != 0 {
					t.Errorf("%s he has %q", when, got)
				}
			}
			if ctx.Err() == nil {
				t.Error("what he has open goes on")
			}
			if err := second(b.Look("shop", "carl", "a check")); !errors.Is(err, ErrNoLook) {
				t.Errorf("he opens another one: %v", err)
			}
		})
	}
}

func TestALookEndsWithTheEndOfTheRole(t *testing.T) {
	d := onDisk(t)
	synctest.Test(t, func(t *testing.T) {
		b := aBook(t, d)
		ok(t, b.Begins("shop", "ada"))
		auditor(t, b, Grant{Kind: ToPerson, Who: "carl", Until: time.Now().Add(time.Hour)})
		time.Sleep(time.Hour - time.Minute)
		ok(t, second(b.Look("shop", "carl", "a check")))
		ctx, stop := b.While(t.Context(), func() bool { return b.Of("shop", "carl").Has(SeeProject) })
		defer stop()
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		if b.Of("shop", "carl") != 0 || ctx.Err() == nil {
			t.Errorf("he has %q, and what he has open: %v", b.Of("shop", "carl"), ctx.Err())
		}
	})
}

// ─── nobody gives themselves something by a group ────────────────

// keeper is a book in which ada owns the shop and may change the users.
func keeper(t *testing.T) *Book {
	t.Helper()
	b := twoProjects(t)
	ok(t, b.Ends("site", ""))
	ok(t, third(b.Gives(Grant{Kind: ToPerson, Who: "ada", Role: aRole(t, b, "Keeps users", ChangeUsers), Scope: ForAll}, "", both)))
	return b
}

// What somebody gives to a group counts for the others in it and not for themselves, whichever comes first, also after another one has
// changed it to less.
func TestWhoGivesToTheirOwnGroup(t *testing.T) {
	hers := []string{"shop"} // all projects that there are, and she owns them
	for name, both := range map[string]func(b *Book, group string) error{
		"she is in it and gives it a role": func(b *Book, group string) error {
			return errors.Join(third(b.ChangeGroup(group, nil, []string{"ada"}, nil, "ada", hers)),
				third(b.Gives(Grant{Kind: ToGroup, Who: group, Role: string(Owns), Scope: ForAll, By: "ada"}, "", hers)))
		},
		"she gives it a role and then goes in": func(b *Book, group string) error {
			return errors.Join(third(b.Gives(Grant{Kind: ToGroup, Who: group, Role: string(Owns), Scope: ForAll, By: "ada"}, "", hers)),
				third(b.ChangeGroup(group, nil, []string{"ada"}, nil, "ada", hers)))
		},
		"somebody else puts an end to it": func(b *Book, group string) error {
			_, is, err := b.Gives(Grant{Kind: ToGroup, Who: group, Role: string(Owns), Scope: ForAll, By: "ada"}, "", hers)
			is.By, is.Until = "", time.Now().Add(time.Hour)
			return errors.Join(err, third(b.Gives(is, is.ID, hers)), third(b.ChangeGroup(group, nil, []string{"ada"}, nil, "ada", hers)))
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := keeper(t)
			group := aGroup(t, b, "Office", "dan")
			ok(t, both(b, group))
			ok(t, b.Begins("secret", "eve"))
			has(t, b, "secret", "dan", Owns.Can())
			has(t, b, "secret", "ada", 0)
			ok(t, b.Let("shop", Who{Person: "eve", May: Owns, By: "ada"}))
			ok(t, b.LetGo("shop", "ada", "", "eve"))
			has(t, b, "shop", "ada", 0)
			// Whoever becomes another person has given it still.
			ok(t, b.Becomes("ada", "ada-2"))
			has(t, b, "shop", "ada-2", 0)
		})
	}
}

// What a group has from somebody else nobody takes for themselves: not by going in, not by more for it, not by a role that grows.
func TestTheOwnGroupGetsNoMore(t *testing.T) {
	hers := []string{"shop"}
	b := keeper(t)
	ok(t, b.Let("shop", Who{Person: "", May: Owns, By: "ada"}))
	role, group := aRole(t, b, "Reader", SeeProject), aGroup(t, b, "Office", "dan")
	_, is, err := b.Gives(Grant{Kind: ToGroup, Who: group, Role: role, Scope: ForProject, Project: "shop"}, "", hers)
	ok(t, err)
	if err := third(b.ChangeGroup(group, nil, []string{"ada"}, nil, "ada", hers)); !errors.Is(err, ErrSelf) {
		t.Errorf("she goes into it: %v", err)
	}
	ok(t, third(b.ChangeGroup(group, nil, []string{"ada"}, nil, "", hers)))
	more := reader
	if err := second(b.ChangeRole(role, nil, &more, "ada", hers)); !errors.Is(err, ErrSelf) {
		t.Errorf("the role of her group can more: %v", err)
	}
	is.By, is.Role = "ada", string(Orders)
	if err := third(b.Gives(is, is.ID, hers)); !errors.Is(err, ErrSelf) {
		t.Errorf("her group has another role: %v", err)
	}
	if err := second(b.EndRole(role, string(Orders), "ada", hers)); !errors.Is(err, ErrSelf) {
		t.Errorf("her group has the role that comes after this one: %v", err)
	}
	less := SeeProject
	ok(t, second(b.ChangeRole(role, nil, &less, "ada", hers)))
	groups(t, b, "Office: ada dan")
}

// What somebody gives to an address is nothing for themselves when that address is theirs. What others have given to it is.
func TestWhatSomebodyGivesToTheirOwnAddress(t *testing.T) {
	const mail = "ada.two@example.org"
	hers := []string{"shop"}
	for name, comes := range map[string]string{"as they are": "ada", "under another ID": "ada-2"} {
		t.Run(name, func(t *testing.T) {
			d := onDisk(t)
			b := aBook(t, d)
			ok(t, b.Begins("shop", "ada"))
			ok(t, third(b.Gives(Grant{Kind: ToPerson, Who: "ada", Role: aRole(t, b, "Keeps users", ChangeUsers), Scope: ForAll}, "", hers)))
			ok(t, b.Let("shop", Who{Person: "eve", May: Owns, By: "ada"}))
			ok(t, b.Let("shop", Who{Mail: mail, May: Owns, By: "ada"}))
			ok(t, third(b.Gives(Grant{Kind: ToMail, Who: mail, Role: string(Owns), Scope: ForAll, By: "ada"}, "", hers)))
			ok(t, b.Begins("site", "eve"))
			ok(t, third(b.Gives(Grant{Kind: ToMail, Who: mail, Role: aRole(t, b, "Reader", reader), Scope: ForProject, Project: "site", By: "eve"}, "", both)))
			ok(t, b.LetGo("shop", "ada", "", "eve"))
			if comes != "ada" {
				ok(t, b.Becomes("ada", comes))
			}
			into, err := b.Came(comes, mail)
			ok(t, err)
			if !slices.Equal(into, []string{"site"}) {
				t.Errorf("she has come into %q", into)
			}
			ok(t, b.Begins("secret", "eve"))
			for when, b := range map[string]*Book{"now": b, "after a restart": aBook(t, d)} {
				if shop, site, secret := b.Of("shop", comes), b.Of("site", comes), b.Of("secret", comes); shop != 0 || site != reader || secret != 0 {
					t.Errorf("%s she has %q in the shop, %q in the site, %q in the secret", when, shop, site, secret)
				}
				if slices.ContainsFunc(b.Grants([]string{"shop", "site", "secret"}), func(is Grant) bool { return is.Kind == ToMail }) {
					t.Errorf("%s something still waits for her address", when)
				}
			}
		})
	}
}

// ─── the name of a former project ────────────────────────────────

// Whoever had a project can take its name again, and reads what was said there. So that is something that they have: a way in for them
// takes who could give it.
func TestAWayInForTheOwnerOfAFormerProject(t *testing.T) {
	for name, one := range map[string]struct {
		ends func(b *Book) error
		now  []string
	}{
		"it is deleted": {func(b *Book) error { return b.Ends("shop", "ada") }, []string{"site"}},
		"it has another name": {func(b *Book) error {
			return errors.Join(b.Renamed("shop", "store"), b.LetGo("store", "paul", "", "ada"))
		}, []string{"site", "store"}},
	} {
		t.Run(name, func(t *testing.T) {
			b, away := twoProjects(t), gone{"paul": true}
			b.KnowsPeople(func(person string) bool { return !away[person] })
			b.Awaits(func(person string) bool { return person == "paul" && away[person] })
			ok(t, b.Let("site", Who{Person: "grace", May: Owns}))
			ok(t, third(b.Gives(Grant{Kind: ToPerson, Who: "paul", Role: string(Owns), Scope: ForProject, Project: "shop", By: "ada"}, "", both)))
			nothing := func() error { return nil }
			lacks(t, b.AsThem("paul", "grace", both, nothing), Owns.Can(), "shop")
			ok(t, one.ends(b))
			lacks(t, b.AsThem("paul", "grace", one.now, nothing), Owns.Can(), "shop")
			ok(t, b.AsThem("paul", "", one.now, nothing))
			ok(t, b.AsThem("paul", "ada", one.now, func() error { delete(away, "paul"); return nil }))
			ok(t, b.Begins("shop", "paul"))
		})
	}
}

// Whoever is removed has no name of a former project any more. Whoever is blocked has it still.
func TestTheNamesOfFormerProjectsGoWithSomebody(t *testing.T) {
	d := onDisk(t)
	b, away := aBook(t, d), gone{}
	here := func(person string) bool { return !away[person] }
	b.KnowsPeople(here)
	for _, project := range []string{"shop", "site", "bakery"} {
		ok(t, b.Begins(project, "ada"))
		ok(t, b.Let(project, Who{Person: "eve", May: Owns, By: "ada"}))
	}
	ok(t, b.LetGo("bakery", "ada", "", "eve"))
	ok(t, b.Ends("shop", "ada"))
	ok(t, b.Ends("bakery", "eve"))

	ok(t, second(b.Leaves("eve", "", true, []string{"site"}, noHeir, away.goes("eve"))))
	delete(away, "eve")
	is(t, b, "shop", "ada owns, eve owns")
	is(t, b, "bakery", "eve owns")

	ok(t, second(b.Leaves("eve", "ada", false, []string{"site"}, noHeir, away.goes("eve"))))
	delete(away, "eve") // somebody lets her in again
	for when, b := range map[string]*Book{"now": b, "after a restart": aBook(t, d)} {
		b.KnowsPeople(here)
		is(t, b, "shop", "ada owns")
		is(t, b, "bakery", " owns")
		for _, one := range []struct {
			project, person string
			want            error
		}{{"shop", "eve", ErrTaken}, {"shop", "ada", nil}, {"bakery", "eve", ErrTaken}, {"bakery", "ada", ErrTaken}, {"bakery", "", nil}} {
			if err := b.Free(one.project, one.person); !errors.Is(err, one.want) {
				t.Errorf("%s %q takes the name %s: %v", when, one.person, one.project, err)
			}
		}
	}
}

// ─── two at the same moment ──────────────────────────────────────

func TestTwoOwnersTakeEachOtherOut(t *testing.T) {
	for range 30 {
		b := twoProjects(t)
		ok(t, b.Let("shop", Who{Person: "eve", May: Owns, By: "ada"}))
		away, mu := gone{}, sync.Mutex{}
		b.KnowsPeople(func(person string) bool { mu.Lock(); defer mu.Unlock(); return !away[person] })
		var all sync.WaitGroup
		for _, one := range []func(){
			func() { _ = b.LetGo("shop", "eve", "", "ada") },
			func() { _ = b.LetGo("shop", "ada", "", "eve") },
			func() {
				_, _ = b.Leaves("eve", "", true, both, noHeir, func() error { mu.Lock(); defer mu.Unlock(); away["eve"] = true; return nil })
			},
		} {
			all.Go(one)
		}
		all.Wait()
		if here := slices.DeleteFunc(b.Owners("shop"), func(who string) bool { return away[who] }); len(here) == 0 {
			t.Fatalf("nobody owns the shop: %v, away are %v", b.Owners("shop"), away)
		}
	}
}
