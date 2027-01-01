package rights

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func sent(t *testing.T, b *Book, id, name string, members ...string) Group {
	t.Helper()
	_, is, err := b.SendsGroup(id, "there-"+name, name, members)
	ok(t, err)
	return is
}

func toGroupIn(t *testing.T, b *Book, group string, role Set, project string) {
	t.Helper()
	by := map[string]string{"shop": "ada", "site": ""}[project]
	_, _, err := b.Gives(Grant{Kind: ToGroup, Who: group, Role: string(role), Scope: ForProject, Project: project, By: by}, "", both)
	ok(t, err)
}

func TestAGroupIsThereBeforeAnybodySignsIn(t *testing.T) {
	b := twoProjects(t)
	eng := sent(t, b, "", "Engineers")
	groups(t, b, "Engineers: ")
	if one := b.Groups()[0]; one.Source != GroupSignIn || one.Sent != "there-Engineers" {
		t.Errorf("%+v", one)
	}
	toGroupIn(t, b, eng.ID, Orders, "shop")
	has(t, b, "shop", "eve", 0)
	sent(t, b, eng.ID, "Engineers", "eve", "eve", Nobody)
	groups(t, b, "Engineers: eve")
	has(t, b, "shop", "eve", Orders.Can())

	// Nobody changes it here, and what is kept here is not the service's.
	if _, _, err := b.ChangeGroup(eng.ID, nil, []string{"dan"}, nil, "", both); !errors.Is(err, ErrFromSignIn) {
		t.Errorf("somebody is put into it: %v", err)
	}
	here := aGroup(t, b, "Design", "dan")
	if _, _, err := b.SendsGroup(here, "x", "Engineers", nil); !errors.Is(err, ErrSent) {
		t.Errorf("the service changes a group from here: %v", err)
	}
	if _, err := b.SendsNoGroup(here); !errors.Is(err, ErrSent) {
		t.Errorf("the service removes a group from here: %v", err)
	}

	// Who is taken out of it has less at once, and it gets another name.
	var gone []string
	b.Tells(func(person string) { gone = append(gone, person) })
	sent(t, b, eng.ID, "Makers", "dan")
	groups(t, b, "Design: dan, Makers: dan")
	has(t, b, "shop", "eve", 0)
	has(t, b, "shop", "dan", Orders.Can())
	if !slices.Equal(gone, []string{"eve"}) {
		t.Errorf("%v have less", gone)
	}

	// It goes, and stays by its name as long as it has a role here.
	gone = nil
	_, err := b.SendsNoGroup(eng.ID)
	ok(t, err)
	groups(t, b, "Design: dan, Makers: ")
	has(t, b, "shop", "dan", 0)
	if !slices.Equal(gone, []string{"dan"}) {
		t.Errorf("%v have less", gone)
	}
	if again := sent(t, b, "", "Makers", "eve"); again.ID != eng.ID {
		t.Error("it comes again as another one")
	}
	has(t, b, "shop", "eve", Orders.Can())
}

func TestTheSameGroupAgain(t *testing.T) {
	b := twoProjects(t)
	eng := sent(t, b, "", "Engineers", "eve", "dan")
	b.repo.(*disk).broken.Store(true) // so nothing is written for it
	sent(t, b, eng.ID, "Engineers", "dan", "eve")
	b.repo.(*disk).broken.Store(false)
	if _, _, err := b.SendsGroup("", "other", "Engineers", nil); !errors.Is(err, ErrSentName) {
		t.Errorf("two with one name: %v", err)
	}
	for _, name := range []string{"", " ", "a\nb", strings.Repeat("x", 201)} {
		if _, _, err := b.SendsGroup("", "x", name, nil); err == nil {
			t.Errorf("%q is a name", name)
		}
	}
}

// What the service says by itself is in place of what each sign-in names.
func TestASentGroupAndThoseOfASignIn(t *testing.T) {
	b := twoProjects(t)
	at := time.Now().UTC().Truncate(time.Second)
	_, err := b.SignedIn("eve", "", []string{"Engineers", "All"}, at)
	ok(t, err)
	named := b.Groups()[1]
	toGroupIn(t, b, named.ID, Orders, "shop")
	_, err = b.SignedIn("dan", "", []string{"Old"}, at)
	ok(t, err)
	toGroupIn(t, b, b.Groups()[2].ID, Looks, "site")

	eng := sent(t, b, "", "Engineers", "dan")
	if eng.ID != named.ID {
		t.Error("it is another one than the one that the sign-in has named, and has no role")
	}
	has(t, b, "shop", "dan", Orders.Can())
	has(t, b, "shop", "eve", 0)
	changed, err := b.SignedIn("eve", "", []string{"Engineers", "All", "New"}, at.Add(time.Minute))
	ok(t, err)
	if !changed {
		t.Error("they are still in a group that a sign-in has named")
	}
	groups(t, b, "Engineers: dan, Old: dan")
	has(t, b, "shop", "eve", 0)

	// The service gives its group the name of one that a sign-in has named: that one was meant.
	sent(t, b, eng.ID, "Old", "eve")
	groups(t, b, "Old: eve")
	has(t, b, "site", "eve", Looks.Can())
	has(t, b, "shop", "eve", Orders.Can())

	ok(t, b.NoneSent())
	_, err = b.SignedIn("eve", "", nil, at.Add(2*time.Minute))
	ok(t, err)
	has(t, b, "shop", "eve", 0)
}

// A name is a group of the service that says it. Another service with the same name has one of its own, without what was given to the first.
func TestEachServiceHasGroupsOfItsOwn(t *testing.T) {
	const here, there = "https://here.example", "https://there.example"
	b, at := twoProjects(t), time.Now()
	_, err := b.SignedIn("eve", "", []string{"Engineers"}, at)
	ok(t, err)
	toGroupIn(t, b, b.Groups()[0].ID, Looks, "site")

	// The first service: what the gate in front has named before counts for nobody any more.
	ok(t, b.Turns(here))
	has(t, b, "site", "eve", 0)
	_, err = b.SignedIn("eve", here, []string{"Engineers"}, at.Add(time.Minute))
	ok(t, err)
	has(t, b, "site", "eve", 0)
	all := b.Groups()
	first := all[slices.IndexFunc(all, func(one Group) bool { return one.Issuer == here })]
	toGroupIn(t, b, first.ID, Orders, "shop")
	has(t, b, "shop", "eve", Orders.Can())
	if _, err = b.SignedIn("dan", there, []string{"Engineers"}, at.Add(time.Minute)); err != nil || b.In("shop", "dan") != 0 {
		t.Errorf("a service that is not connected says who is in a group: %v", err)
	}

	// The second one names a group with the same name, and sends one.
	ok(t, b.Turns(there))
	has(t, b, "shop", "eve", 0)
	_, err = b.SignedIn("dan", there, []string{"Engineers"}, at.Add(2*time.Minute))
	ok(t, err)
	has(t, b, "shop", "dan", 0)
	if is := sent(t, b, "", "Engineers", "dan"); is.ID == first.ID || is.Issuer != there {
		t.Errorf("it has the one of the first service: %+v", is)
	}
	has(t, b, "shop", "dan", 0)
	if _, _, err = b.SendsGroup(first.ID, "there-Engineers", "Engineers", []string{"dan"}); !errors.Is(err, ErrSent) {
		t.Errorf("it says who is in the one of the first service: %v", err)
	}

	// The first one is back, and says it again.
	ok(t, b.Turns(here))
	groups(t, b, "Engineers: , Engineers: ")
	_, err = b.SignedIn("eve", here, []string{"Engineers"}, at.Add(3*time.Minute))
	ok(t, err)
	has(t, b, "shop", "eve", Orders.Can())
	has(t, b, "shop", "dan", 0)
}

func TestASentGroupThatCannotBeWritten(t *testing.T) {
	b := twoProjects(t)
	eng := sent(t, b, "", "Engineers", "eve")
	toGroupIn(t, b, eng.ID, Orders, "shop")
	d := b.repo.(*disk)
	d.broken.Store(true)
	if _, _, err := b.SendsGroup(eng.ID, "x", "Engineers", []string{"eve", "dan"}); err == nil {
		t.Error("nobody hears that it is not written down")
	}
	if b.In("shop", "dan") != 0 {
		t.Error("what is given and not written down holds")
	}
	if _, _, err := b.SendsGroup(eng.ID, "there-Engineers", "Engineers", nil); err == nil {
		t.Error("nobody hears that it is not written down")
	}
	if b.In("shop", "eve") != 0 {
		t.Error("what is taken away does not hold before it is written down")
	}
	d.broken.Store(false)
	sent(t, b, eng.ID, "Engineers")
	groups(t, b, "Engineers: ")
	has(t, b, "shop", "eve", 0)
}
