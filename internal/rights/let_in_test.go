package rights

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// openTo are those who are here only because a sign-in service knows them. beside says whether agents run on the computer of Agenity itself.
func openTo(b *Book, beside *bool, strangers ...string) {
	b.Strangers(func(person string) bool { return slices.Contains(strangers, person) }, func() bool { return *beside })
}

func gives(t *testing.T, b *Book, is Grant) Grant {
	t.Helper()
	_, now, err := b.Gives(is, "", both)
	ok(t, err)
	return now
}

func orders(who, by string) Grant {
	return Grant{Kind: ToPerson, Who: who, Role: string(Orders), Scope: ForProject, Project: "shop", By: by}
}

func TestAStrangerBeginsNothingBesideAgenity(t *testing.T) {
	b, beside := twoProjects(t), true
	openTo(b, &beside, "eve")
	if err := b.Begins("hers", "eve"); !errors.Is(err, ErrNotLetIn) || b.Known("hers") {
		t.Errorf("she has begun a project: %v", err)
	}
	for _, one := range []string{"", "ada", "dan"} { // the first person, and two whom nobody calls a stranger
		ok(t, b.Begins("of-"+one, one))
	}
	beside = false
	ok(t, b.Begins("hers", "eve"))
	if got := b.In("hers", "eve"); got != Owns.Can() {
		t.Errorf("where agents have containers of their own she has %q", got)
	}
	beside = true // they have none any more: she keeps what is hers, and gives no work in it
	if got := b.In("hers", "eve"); got != Owns.Can()&^OrderWork {
		t.Errorf("she has %q", got)
	}
	if !b.StrangerIn("hers") || b.StrangerIn("shop") {
		t.Error("nobody says where a stranger has given work")
	}
	if err := b.Begins("hers-too", "eve"); !errors.Is(err, ErrNotLetIn) {
		t.Errorf("her own project has let her in: %v", err)
	}
	gives(t, b, orders("eve", "ada"))
	if got := b.In("hers", "eve"); got != Owns.Can() || b.StrangerIn("hers") {
		t.Errorf("she is let in and has %q", got)
	}
	ok(t, b.Begins("hers-too", "eve"))
}

func TestWhoHasLetSomebodyIn(t *testing.T) {
	for what, one := range map[string]struct {
		gives func(t *testing.T, b *Book)
		in    bool
	}{
		"nobody":                                {func(*testing.T, *Book) {}, false},
		"somebody who is in":                    {func(t *testing.T, b *Book) { gives(t, b, orders("eve", "ada")) }, true},
		"the first person, into their project":  {func(t *testing.T, b *Book) { ok(t, b.Let("site", Who{Person: "eve", May: Looks, By: ""})) }, true},
		"a group without a role":                {func(t *testing.T, b *Book) { aGroup(t, b, "Makers", "eve") }, false},
		"a group of the service without a role": {func(t *testing.T, b *Book) { sent(t, b, "", "Engineers", "eve") }, false},
		"a group with a role": {func(t *testing.T, b *Book) {
			toGroupIn(t, b, sent(t, b, "", "Engineers", "eve").ID, Looks, "site")
		}, true},
		"another stranger": {func(t *testing.T, b *Book) {
			ok(t, b.Let("shop", Who{Person: "eve", May: Orders, By: "mallory"}))
		}, false},
		"two strangers each other": {func(t *testing.T, b *Book) {
			ok(t, b.Let("shop", Who{Person: "eve", May: Orders, By: "mallory"}))
			ok(t, b.Let("site", Who{Person: "mallory", May: Orders, By: "eve"}))
		}, false},
		"a stranger who has been let in": {func(t *testing.T, b *Book) {
			ok(t, b.Let("shop", Who{Person: "eve", May: Orders, By: "mallory"}))
			ok(t, b.Let("site", Who{Person: "mallory", May: Orders, By: ""}))
		}, true},
	} {
		t.Run(what, func(t *testing.T) {
			b, beside := twoProjects(t), true
			openTo(b, &beside, "eve", "mallory")
			one.gives(t, b)
			if b.Stranger("eve") == one.in || b.StartsNothing("eve") == one.in {
				t.Errorf("a stranger: %v, starts nothing: %v", b.Stranger("eve"), b.StartsNothing("eve"))
			}
			again := aBook(t, b.repo.(*disk))
			openTo(again, &beside, "eve", "mallory")
			if again.Stranger("eve") == one.in {
				t.Error("after a restart it is another way")
			}
			if b.In("shop", "eve").Has(OrderWork) && !one.in {
				t.Error("she gives work in the shop")
			}
		})
	}
}

func TestNobodyIsAStrangerWithoutASignInService(t *testing.T) {
	b := twoProjects(t)
	if b.Stranger("eve") || b.StartsNothing("eve") || b.StrangerIn("shop") {
		t.Error("she is one")
	}
	ok(t, b.Begins("hers", "eve"))
}

func TestARoleThatHasEndedLetsNobodyIn(t *testing.T) {
	d := onDisk(t)
	synctest.Test(t, func(t *testing.T) {
		b, beside := aBook(t, d), true
		ok(t, b.Begins("shop", "ada"))
		openTo(b, &beside, "eve")
		one := orders("eve", "ada")
		one.Until = time.Now().Add(time.Hour)
		gives(t, b, one)
		if b.StartsNothing("eve") || !b.In("shop", "eve").Has(OrderWork) {
			t.Error("she is not let in")
		}
		time.Sleep(time.Hour)
		synctest.Wait()
		if !b.StartsNothing("eve") || b.In("shop", "eve") != 0 {
			t.Error("she is let in for ever")
		}
	})
}

func TestTheSentenceSaysWhoCanHelp(t *testing.T) {
	if says := ErrNotLetIn.Error(); !strings.Contains(says, "role") || !strings.Contains(says, "Ask the person") {
		t.Error(says)
	}
}
