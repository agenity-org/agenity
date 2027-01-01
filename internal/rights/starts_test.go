package rights

import (
	"errors"
	"testing"
	"time"
)

// somebody is a book that knows who has come and who is awaited.
type somebody struct{ awaited, gone map[string]bool }

func (s somebody) in(b *Book) {
	b.KnowsPeople(func(person string) bool { return !s.awaited[person] && !s.gone[person] })
	b.Awaits(func(person string) bool { return s.awaited[person] })
}

func TestWhatSomebodyHasBeforeTheyCome(t *testing.T) {
	b, who := twoProjects(t), somebody{map[string]bool{"new": true}, map[string]bool{"gone": true}}
	who.in(b)
	design := aGroup(t, b, "Design")
	_, _, err := b.Gives(Grant{Kind: ToGroup, Who: design, Role: string(Orders), Scope: ForProject, Project: "site"}, "", both)
	ok(t, err)
	all, err := b.Starts("new", []Grant{
		{Kind: ToPerson, Who: "new", Role: string(Owns), Scope: ForProject, Project: "shop"},
		{Kind: ToPerson, Who: "new", Role: string(Looks), Scope: ForProject, Project: "site", Until: time.Now().Add(time.Hour)},
	}, []string{design}, "ada", []string{"shop"})
	if err == nil {
		t.Fatalf("Ada gives something in a project of the first person: %+v", all)
	}
	if b.In("shop", "new") != 0 || len(b.Grants(both)) != 4 {
		t.Errorf("something of it is given: %+v", b.Grants(both))
	}

	users := aRole(t, b, "Keeps the users", ChangeUsers)
	_, err = b.Starts("new", []Grant{
		{Kind: ToPerson, Who: "new", Role: string(Looks), Scope: ForProject, Project: "site", Until: time.Now().Add(time.Hour)},
		{Kind: ToPerson, Who: "new", Role: users, Scope: ForAll},
	}, []string{design}, "", both)
	ok(t, err)
	_, _, err = b.Gives(Grant{Kind: ToPerson, Who: "new", Role: string(Owns), Scope: ForProject, Project: "shop", By: "ada"}, "", both)
	ok(t, err)

	// They have nothing of it until they come, and count as no owner.
	for _, project := range both {
		if got := b.In(project, "new") | b.Of(project, "new") | b.Here("new"); got != 0 {
			t.Errorf("before they come they have %q in %s", got, project)
		}
	}
	if err := b.LetGo("shop", "ada", "", "ada"); !errors.Is(err, ErrLast) {
		t.Errorf("the only owner who is here goes: %v", err)
	}
	here, in := b.Comes(ToPerson, "new", both)
	if here != ChangeUsers || in["shop"] != Owns.Can() || in["site"] != Orders.Can() || len(in) != 2 {
		t.Errorf("they will have %q and %q", here, in)
	}
	delete(who.awaited, "new")
	has(t, b, "shop", "new", Owns.Can())
	has(t, b, "site", "new", Orders.Can())
	has(t, b, "", "new", ChangeUsers)

	_, err = b.Starts("gone", []Grant{{Kind: ToPerson, Who: "gone", Role: string(Looks), Scope: ForProject, Project: "shop"}}, nil, "ada", both)
	if !errors.Is(err, ErrAway) {
		t.Errorf("somebody who was taken out is given something: %v", err)
	}
	_, err = b.Starts("ada", []Grant{{Kind: ToPerson, Who: "ada", Role: string(Looks), Scope: ForProject, Project: "shop"}}, nil, "ada", both)
	if !errors.Is(err, ErrSelf) {
		t.Errorf("somebody gives themselves something: %v", err)
	}
}

// Whoever holds the link of somebody is them. So nobody makes one for somebody who has more than they can give.
func TestWhoMakesTheWayInForSomebodyElse(t *testing.T) {
	b, who := twoProjects(t), somebody{map[string]bool{"new": true}, nil}
	who.in(b)
	keeps := func(person string) {
		_, _, err := b.Gives(Grant{Kind: ToPerson, Who: person, Role: aRole(t, b, "Keeps the users of "+person, ChangeUsers), Scope: ForAll}, "", both)
		ok(t, err)
	}
	keeps("carl")
	made := 0
	asks := func(by string) error {
		return b.AsThem("new", by, both, func() error { made++; return nil })
	}
	ok(t, asks("carl"))
	_, _, err := b.Gives(Grant{Kind: ToPerson, Who: "new", Role: string(Orders), Scope: ForProject, Project: "shop", By: "ada"}, "", both)
	ok(t, err)
	lacks(t, asks("carl"), Orders.Can()|ChangePeople, "shop")
	ok(t, asks("ada"))
	ok(t, asks(""))
	design := aGroup(t, b, "Design", "new")
	_, _, err = b.Gives(Grant{Kind: ToGroup, Who: design, Role: string(Looks), Scope: ForProject, Project: "site"}, "", both)
	ok(t, err)
	lacks(t, asks("ada"), Looks.Can()|ChangePeople, "site")
	if made != 3 {
		t.Errorf("%d links were made", made)
	}
	if err := b.AsThem("new", "", both, func() error { made++; return nil }, func() error { return ErrAway }); !errors.Is(err, ErrAway) || made != 3 {
		t.Errorf("nobody is asked before: %v", err)
	}
}

func TestAnAddressIsPreparedAndForgotten(t *testing.T) {
	b := twoProjects(t)
	give := func() []Grant {
		return []Grant{
			{Kind: ToMail, Who: " Eve@Example.org", Role: string(Orders), Scope: ForProject, Project: "shop"},
			{Kind: ToMail, Who: "eve@example.org", Role: string(Looks), Scope: ForProject, Project: "shop", Until: time.Now().Add(time.Hour)},
		}
	}
	_, err := b.Starts(Nobody, give(), nil, "", both)
	lacks(t, err, Orders.Can()|ChangePeople, "shop") // the first person is not in it
	all, err := b.Starts(Nobody, give(), nil, "ada", both)
	ok(t, err)
	if len(all) != 2 || all[0].Who != "eve@example.org" {
		t.Errorf("she is given %+v", all)
	}
	if _, in := b.Comes(ToMail, "eve@example.org", both); len(in) != 1 || in["shop"] != Orders.Can() {
		t.Errorf("she will have %q", in)
	}
	design := aGroup(t, b, "Design")
	if _, err := b.Starts(Nobody, nil, []string{design}, "", both); !errors.Is(err, ErrAway) {
		t.Errorf("an address is in a group: %v", err)
	}
	was, err := b.Forgets(" EVE@example.org ", "ada")
	ok(t, err)
	if _, in := b.Comes(ToMail, "eve@example.org", both); len(was) != 2 || len(in) != 0 {
		t.Errorf("%+v is taken back, and she will have %q", was, in)
	}
	if _, err := b.Forgets("eve@example.org", "ada"); !errors.Is(err, ErrAway) {
		t.Errorf("an address that has nothing: %v", err)
	}
	into, err := b.Came("eve", "eve@example.org")
	ok(t, err)
	if len(into) != 0 || b.In("shop", "eve") != 0 {
		t.Errorf("she came into %q", into)
	}
}
