package people

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agenity-org/agenity/internal/scim"
)

func asSent(id string) scim.User {
	return scim.User{External: id, UserName: id + "@example.org", Shown: "Sent " + id, Mails: []scim.Mail{{Value: id + "@example.org", Primary: true}}}
}

func sends(t *testing.T, p *People, id string, as scim.User) Heard {
	t.Helper()
	is, err := p.Sends(id, as)
	if err != nil {
		t.Fatal(err)
	}
	return is
}

func TestWhoIsSentWaitsForTheirFirstSignIn(t *testing.T) {
	dir := t.TempDir()
	p := serviced(t, dir)
	is := sends(t, p, "", asSent("ada"))
	id := is.Person.ID
	if !is.New || !is.Changed || is.Gone || !is.Person.Awaited || is.Person.Name != "Sent ada" || is.Person.Mail != "ada@example.org" || is.Person.MailChecked {
		t.Fatalf("%+v", is)
	}
	if p.IsHere(id) || !p.SignsIn(id) || p.Several() {
		t.Error("they are not here before they have signed in, and come in by the service")
	}
	if _, _, err := p.InviteAwaited(id, ""); !errors.Is(err, ErrService) {
		t.Errorf("a link for somebody of the service: %v", err)
	}
	name := "Another"
	if err := p.Describe(id, &name, nil); !errors.Is(err, ErrCompany) {
		t.Errorf("their name comes from the service: %v", err)
	}

	// The same again is nothing new, and nothing is written for it.
	at := filepath.Join(dir, file)
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	if again := sends(t, p, id, asSent("ada")); again.Changed || again.New || again.Person.ID != id {
		t.Errorf("the same again: %+v", again)
	}
	if _, err := os.Stat(at); err == nil {
		t.Error("the same again is written down")
	}
	taken := asSent("bob")
	taken.UserName = "ADA@example.org"
	if _, err := p.Sends("", taken); !errors.Is(err, ErrTaken) {
		t.Errorf("two with one name: %v", err)
	}
	if _, err := p.Sends("nobody", asSent("bob")); !errors.Is(err, ErrNobody) {
		t.Errorf("an ID that nobody has: %v", err)
	}
	if _, err := p.Sends(p.First(), asSent("bob")); !errors.Is(err, ErrNobody) {
		t.Errorf("the ID of somebody whom it has not sent: %v", err)
	}

	// They come in by the ID that they have there, also when the door is closed.
	if got, err := p.Comes(SignIn{Issuer: at2, Subject: "ada"}, Door{Anybody: true}); !errors.Is(err, ErrNobody) {
		t.Errorf("of another service: %q %v", got, err)
	}
	got, err := p.Comes(there("ada"), Door{})
	if one, _ := p.Get(id); err != nil || got != id || one.Awaited || one.Name != "Person ada" || !p.IsHere(id) {
		t.Fatalf("their first sign-in: %q %v %+v", got, err, one)
	}
	if p = serviced(t, dir); !p.IsHere(id) || len(p.AllSent()) != 1 {
		t.Error("after a restart")
	}
}

const at2 = "https://another.example"

func TestWhomASignInMeans(t *testing.T) {
	for name, is := range map[string]struct {
		sent  string // the ID that the service has sent
		comes SignIn
		means bool
	}{
		"the ID there":                      {"ada", SignIn{Subject: "ada"}, true},
		"the ID there by another claim":     {"ada", SignIn{Subject: "x1", Called: "ada"}, true},
		"a checked address":                 {"", SignIn{Subject: "x1", Mail: "ADA@example.org", MailIsTheirs: true}, true},
		"an address that is not checked":    {"", SignIn{Subject: "x1", Mail: "ada@example.org"}, false},
		"another address":                   {"", SignIn{Subject: "x1", Mail: "bob@example.org", MailIsTheirs: true}, false},
		"nothing in common":                 {"", SignIn{Subject: "x1"}, false},
		"the address of somebody else's ID": {"ada", SignIn{Subject: "ada@example.org"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			p := serviced(t, t.TempDir())
			as := asSent("ada")
			as.External = is.sent
			id := sends(t, p, "", as).Person.ID
			is.comes.Issuer = at
			if got, err := p.Comes(is.comes, Door{}); is.means && (err != nil || got != id) || !is.means && !errors.Is(err, ErrUnknown) {
				t.Errorf("%q %v", got, err)
			}
		})
	}
}

// Somebody who has signed in before the service sent them stays who they are.
func TestWhoWasHereIsSentAfterwards(t *testing.T) {
	p := serviced(t, t.TempDir())
	_, ada := comes(t, p, there("ada"), "")
	bob := there("x2")
	bob.Mail = "bob@example.org"
	_, byMail := comes(t, p, bob, "")
	no := there("x3")
	no.Mail, no.MailIsTheirs = "eve@example.org", false
	_, unchecked := comes(t, p, no, "")
	if is := sends(t, p, "", asSent("ada")); is.New || is.Person.ID != ada || is.Person.Name != "Person ada" {
		t.Errorf("by their ID: %+v", is)
	}
	if is := sends(t, p, "", asSent("bob")); is.New || is.Person.ID != byMail {
		t.Errorf("by the address that the service has checked: %+v", is)
	}
	if is := sends(t, p, "", asSent("eve")); !is.New || is.Person.ID == unchecked {
		t.Errorf("by an address that it has not checked: %+v", is)
	}
	// Somebody whom a person here has prepared stays apart until the service says that the address is theirs.
	prepared, err := p.Prepare("Cy", "cy@example.org")
	if err != nil {
		t.Fatal(err)
	}
	is := sends(t, p, "", asSent("cy"))
	if !is.New || is.Person.ID == prepared.ID {
		t.Fatalf("somebody who was prepared: %+v", is)
	}
	var heard []Change
	p.Hears(func(c Change) { heard = append(heard, c) })
	if got, err := p.Comes(there("cy"), Door{}); err != nil || got != is.Person.ID || p.WhoIs(prepared.ID, time.Now()) != got {
		t.Errorf("they are one now: %q %v", got, err)
	}
	if len(heard) != 1 || heard[0].Was != prepared.ID || heard[0].Now != is.Person.ID {
		t.Errorf("what was given to them moves: %+v", heard)
	}
}

func TestWhoIsOffThereIsOutHere(t *testing.T) {
	p := serviced(t, t.TempDir())
	id := sends(t, p, "", asSent("ada")).Person.ID
	token, _ := comes(t, p, there("ada"), "k")
	visit, in := p.BySession(token)
	if !in {
		t.Fatal("their session does not count")
	}
	var forgotten []string
	p.Forgets(func(key string) { forgotten = append(forgotten, key) })
	off := asSent("ada")
	off.Off = true
	is := sends(t, p, id, off)
	if !is.Gone || !is.Person.Blocked || is.Person.Out.IsZero() || p.IsHere(id) {
		t.Errorf("%+v", is)
	}
	if visit.Over.Err() == nil || len(forgotten) != 1 {
		t.Errorf("what they have open goes on: %v", forgotten)
	}
	if _, in := p.BySession(token); in {
		t.Error("their session counts")
	}
	if _, err := p.Comes(there("ada"), Door{Anybody: true}); !errors.Is(err, ErrOut) || !strings.Contains(err.Error(), "not active there") {
		t.Errorf("they sign in again: %v", err)
	}
	if err := p.LetBack(id); !errors.Is(err, ErrOff) {
		t.Errorf("somebody here lets them in: %v", err)
	}
	if again := sends(t, p, id, off); again.Changed || again.Gone {
		t.Errorf("the same again: %+v", again)
	}
	if is := sends(t, p, id, asSent("ada")); !is.Back || !is.Person.Out.IsZero() || !p.IsHere(id) {
		t.Errorf("active again: %+v", is)
	}
	if _, in := p.BySession(token); in {
		t.Error("the old session counts again")
	}

	// Somebody who has not come yet and is off there does not come in.
	eve := asSent("eve")
	eve.Off = true
	if is := sends(t, p, "", eve); is.Gone || !is.Person.Awaited {
		t.Errorf("%+v", is)
	}
	if _, err := p.Comes(there("eve"), Door{Anybody: true}); !errors.Is(err, ErrOut) {
		t.Errorf("somebody who is off there: %v", err)
	}
}

// What somebody here has decided and what the service says hold beside each other.
func TestOffThereAndBlockedHere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := serviced(t, t.TempDir())
		id := sends(t, p, "", asSent("ada")).Person.ID
		comes(t, p, there("ada"), "")
		back := 0
		p.ComesBack(func([]string) { back++ })
		if err := p.Block(id, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		off := asSent("ada")
		off.Off = true
		if is := sends(t, p, id, off); is.Gone {
			t.Error("they were out already")
		}
		time.Sleep(2 * time.Hour)
		synctest.Wait()
		if p.IsHere(id) || back != 0 {
			t.Errorf("the end of the block here has let them in: %d", back)
		}
		if is := sends(t, p, id, asSent("ada")); !is.Back || !p.IsHere(id) {
			t.Errorf("active again, and the block is over: %+v", is)
		}
		if err := p.Block(id, time.Time{}); err != nil {
			t.Fatal(err)
		}
		sends(t, p, id, off)
		if is := sends(t, p, id, asSent("ada")); is.Back || p.IsHere(id) {
			t.Error("the service has lifted a block from here")
		}
		if err := p.LetBack(id); err != nil || !p.IsHere(id) {
			t.Errorf("who has blocked them lets them in: %v", err)
		}
	})
}

func TestTheFirstPersonIsNotTheServices(t *testing.T) {
	p := serviced(t, t.TempDir())
	if err := p.Joins("", there("owner")); err != nil {
		t.Fatal(err)
	}
	first := p.First()
	visit, err := p.Visit("")
	if err != nil {
		t.Fatal(err)
	}
	as := asSent("owner")
	if is := sends(t, p, "", as); is.New || is.Person.ID != first {
		t.Fatalf("%+v", is)
	}
	as.Off = true
	if is := sends(t, p, first, as); is.Gone || !is.Person.Out.IsZero() {
		t.Errorf("off there: %+v", is)
	}
	if is, err := p.SendsNoMore(first); err != nil || is.Gone {
		t.Errorf("not there any more: %+v %v", is, err)
	}
	if visit.Over.Err() != nil || !p.IsHere(first) || p.First() != first {
		t.Error("the first person is out")
	}
	if got, err := p.Comes(there("owner"), Door{}); err != nil || got != first {
		t.Errorf("they sign in: %q %v", got, err)
	}
	if _, err := p.SendsNoMore(first); !errors.Is(err, ErrNobody) {
		t.Errorf("once more: %v", err)
	}
}

func TestWhoIsNotThereAnyMore(t *testing.T) {
	p := serviced(t, t.TempDir())
	waits := sends(t, p, "", asSent("bob")).Person.ID
	if is, err := p.SendsNoMore(waits); err != nil || !is.Gone {
		t.Fatalf("%+v %v", is, err)
	}
	if _, known := p.Get(waits); known {
		t.Error("somebody who has never come in stays in the list")
	}
	id := sends(t, p, "", asSent("ada")).Person.ID
	token, _ := comes(t, p, there("ada"), "")
	is, err := p.SendsNoMore(id)
	if err != nil || !is.Gone || is.Person.Blocked || is.Person.Out.IsZero() {
		t.Fatalf("%+v %v", is, err)
	}
	if _, in := p.BySession(token); in || p.IsHere(id) || len(p.AllSent()) != 0 {
		t.Error("they are still in")
	}
	if _, err := p.Comes(there("ada"), Door{Anybody: true}); !errors.Is(err, ErrOut) {
		t.Errorf("they sign in: %v", err)
	}
	// Another one with their address is not them.
	other := asSent("ada")
	other.External = "new"
	if is := sends(t, p, "", other); !is.New || is.Person.ID == id {
		t.Errorf("somebody new with the address of somebody who has left: %+v", is)
	}
	if got, err := p.Comes(SignIn{Issuer: at, Subject: "new"}, Door{}); err != nil || got == id {
		t.Errorf("they sign in: %q %v", got, err)
	}
	// And the same one is sent again.
	again := asSent("ada")
	again.UserName = "ada.again@example.org"
	if is := sends(t, p, "", again); is.New || is.Person.ID != id || !is.Back || !p.IsHere(id) {
		t.Errorf("sent again: %+v", is)
	}
}

// Where the service does not say the ID of somebody, what it has sent is about them when they sign in as the same as before.
func TestWhoIsSentAnewWithoutTheirID(t *testing.T) {
	p := serviced(t, t.TempDir())
	as := asSent("ada")
	as.External = ""
	id := sends(t, p, "", as).Person.ID
	comes(t, p, there("ada"), "")
	if _, err := p.SendsNoMore(id); err != nil {
		t.Fatal(err)
	}
	anew := sends(t, p, "", as).Person.ID
	if anew == id {
		t.Fatal("an address alone has brought back somebody who had left")
	}
	if got, err := p.Comes(there("ada"), Door{}); err != nil || got != id || p.WhoIs(anew, time.Now()) != id || len(p.AllSent()) != 1 {
		t.Errorf("%q %v", got, err)
	}
}

func TestSomebodyHereTakesOutWhoWasSent(t *testing.T) {
	p := serviced(t, t.TempDir())
	id := sends(t, p, "", asSent("ada")).Person.ID
	if err := p.TakeOut(id); err != nil {
		t.Fatal(err)
	}
	changed := asSent("ada")
	changed.Shown = "Ada King"
	if is := sends(t, p, id, changed); is.Back || is.Person.Awaited || is.Person.Out.IsZero() {
		t.Errorf("the service has brought them back: %+v", is)
	}
	if _, err := p.Comes(there("ada"), Door{Anybody: true}); !errors.Is(err, ErrOut) {
		t.Errorf("they sign in: %v", err)
	}
	if err := p.LetBack(id); err != nil {
		t.Fatal(err)
	}
	if one, _ := p.Get(id); !one.Awaited || one.Name != "Ada King" {
		t.Errorf("they wait again: %+v", one)
	}
	if got, err := p.Comes(there("ada"), Door{}); err != nil || got != id {
		t.Errorf("they sign in: %q %v", got, err)
	}
}

// Whoever somebody here has taken out before they ever came stays out, also when the service drops them for a moment and sends them again.
func TestTakenOutHereAndSentAgain(t *testing.T) {
	nameless := asSent("ada")
	nameless.External = ""
	for what, one := range map[string]struct {
		as    scim.User
		drops func(p *People, id string) error
	}{
		"one by one":     {asSent("ada"), func(p *People, id string) error { _, err := p.SendsNoMore(id); return err }},
		"without an ID":  {nameless, func(p *People, id string) error { _, err := p.SendsNoMore(id); return err }},
		"the whole list": {asSent("ada"), func(p *People, _ string) error { _, err := p.SendsAll([]scim.User{asSent("ben")}); return err }},
	} {
		t.Run(what, func(t *testing.T) {
			dir := t.TempDir()
			p := serviced(t, dir)
			id := sends(t, p, "", one.as).Person.ID
			isOut := func(when string) {
				t.Helper()
				for _, door := range []Door{{}, {Anybody: true}} {
					if who, err := p.Comes(there("ada"), door); !errors.Is(err, ErrOut) {
						t.Errorf("%s: she was taken out here, and is %q, %v", when, who, err)
					}
				}
			}
			if err := p.TakeOut(id); err != nil {
				t.Fatal(err)
			}
			isOut("taken out")
			if err := one.drops(p, id); err != nil {
				t.Fatal(err)
			}
			p = serviced(t, dir)
			isOut("not there any more")
			if is := sends(t, p, "", one.as); is.Person.ID != id || is.New || is.Person.Awaited || is.Person.Out.IsZero() {
				t.Errorf("sent again: %+v", is)
			}
			isOut("sent again")

			// Somebody here lets her in.
			if err := p.LetBack(id); err != nil {
				t.Fatal(err)
			}
			if got, err := p.Comes(there("ada"), Door{}); err != nil || got != id {
				t.Errorf("let in: %q %v", got, err)
			}
		})
	}
}

// Somebody whom the service has sent came by a link while it was not in use. It is in use again, and somebody here takes them out or blocks
// them. They stay out, also when the service drops them for a moment and sends them again, by their ID or by their address alone.
func TestWhoCameByALinkStaysOutToo(t *testing.T) {
	another := asSent("ada")
	another.External = "ada-2"
	for what, one := range map[string]struct {
		goes func(p *People, id string) error
		as   scim.User
	}{
		"taken out":                   {(*People).TakeOut, asSent("ada")},
		"taken out, and another ID":   {(*People).TakeOut, another},
		"blocked":                     {func(p *People, id string) error { return p.Block(id, time.Time{}) }, asSent("ada")},
		"blocked, and another ID":     {func(p *People, id string) error { return p.Block(id, time.Time{}) }, another},
		"taken out, never sent again": {(*People).TakeOut, scim.User{}},
	} {
		t.Run(what, func(t *testing.T) {
			p := serviced(t, t.TempDir())
			id := sends(t, p, "", asSent("ada")).Person.ID
			ok := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			ok(p.Uses(""))
			code, _, err := p.Invite(id, "")
			ok(err)
			if _, who, err := p.ComeIn(code, "", "a browser"); err != nil || who != id {
				t.Fatalf("by the link: %q %v", who, err)
			}
			ok(p.Describe(id, nil, new("own@example.org"))) // what they call themselves here says nothing about who they are there
			ok(p.Uses(at))
			ok(one.goes(p, id))
			_, err = p.SendsNoMore(id)
			ok(err)
			if one.as.UserName != "" {
				if is := sends(t, p, "", one.as); is.New || is.Person.ID != id {
					t.Errorf("sent again they are somebody new: %+v", is)
				}
			}
			for _, door := range []Door{{}, {Anybody: true}} {
				if who, err := p.Comes(there("ada"), door); !errors.Is(err, ErrOut) {
					t.Errorf("they come in with %+v: %q %v", door, who, err)
				}
			}
			ok(p.LetBack(id))
			if one.as.External == "ada" {
				if who, err := p.Comes(there("ada"), Door{}); err != nil || who != id {
					t.Errorf("let in again: %q %v", who, err)
				}
			}
		})
	}
}

// Somebody here has taken out whom the service has sent. What the service calls them afterwards, and whom it sends with the ID and the
// address of before, lets them in no more than what it does not say.
func TestTakenOutHereWhateverTheyAreCalled(t *testing.T) {
	for what, calls := range map[string]func(p *People, id string) error{
		"another one": func(p *People, id string) error { _, err := p.Sends(id, asSent("nobody")); return err },
		"another one, and leaves": func(p *People, id string) error {
			_, err := p.Sends(id, asSent("nobody"))
			_, no := p.SendsNoMore(id)
			return errors.Join(err, no)
		},
		"two others": func(p *People, id string) error {
			_, err := p.Sends(id, asSent("nobody"))
			_, no := p.Sends(id, asSent("somebody"))
			return errors.Join(err, no)
		},
	} {
		t.Run(what, func(t *testing.T) {
			dir := t.TempDir()
			p := serviced(t, dir)
			id := sends(t, p, "", asSent("ada")).Person.ID
			if err := p.TakeOut(id); err != nil {
				t.Fatal(err)
			}
			if err := calls(p, id); err != nil {
				t.Fatal(err)
			}
			if one, _ := p.Get(id); one.Name != "Sent ada" || one.Mail != "ada@example.org" {
				t.Errorf("whoever is out is shown as %q, %q", one.Name, one.Mail)
			}
			sends(t, p, "", asSent("ada"))
			for when, p := range map[string]*People{"now": p, "after a restart": serviced(t, dir)} {
				for _, door := range []Door{{}, {Anybody: true}} {
					if who, err := p.Comes(there("ada"), door); !errors.Is(err, ErrOut) {
						t.Errorf("%s: she was taken out as %s, and is in as %q: %v", when, id, who, err)
					}
				}
			}
		})
	}
}

// Whoever is let in again is who the service says by then.
func TestLetInAgainAsWhoTheyAreNow(t *testing.T) {
	p := serviced(t, t.TempDir())
	id := sends(t, p, "", asSent("ada")).Person.ID
	if err := p.TakeOut(id); err != nil {
		t.Fatal(err)
	}
	sends(t, p, id, asSent("nobody"))
	if who, err := p.Comes(there("nobody"), Door{}); !errors.Is(err, ErrOut) {
		t.Errorf("they are out, and in as %q: %v", who, err)
	}
	if err := p.LetBack(id); err != nil {
		t.Fatal(err)
	}
	if one, _ := p.Get(id); one.Name != "Sent nobody" || one.Mail != "nobody@example.org" {
		t.Errorf("who is let in is shown as %q, %q", one.Name, one.Mail)
	}
	if who, err := p.Comes(there("nobody"), Door{}); err != nil || who != id {
		t.Errorf("they come in as %q: %v", who, err)
	}
}

// Whoever waits again after that, and is taken out again, is out for the service too.
func TestTakenOutHereTwice(t *testing.T) {
	p := serviced(t, t.TempDir())
	id := sends(t, p, "", asSent("ada")).Person.ID
	if err := p.TakeOut(id); err != nil {
		t.Fatal(err)
	}
	if _, err := p.SendsNoMore(id); err != nil {
		t.Fatal(err)
	}
	if err := p.LetBack(id); err != nil {
		t.Fatal(err)
	}
	if one, _ := p.Get(id); !one.Awaited {
		t.Errorf("she waits again: %+v", one)
	}
	if err := p.TakeOut(id); err != nil {
		t.Fatal(err)
	}
	if is := sends(t, p, "", asSent("ada")); is.Person.ID != id || is.Person.Awaited {
		t.Errorf("%+v", is)
	}
	if who, err := p.Comes(there("ada"), Door{}); !errors.Is(err, ErrOut) {
		t.Errorf("she is %q, %v", who, err)
	}
}

func TestTheWholeListOfTheService(t *testing.T) {
	p := serviced(t, t.TempDir())
	all, err := p.SendsAll([]scim.User{asSent("ada"), asSent("bob"), asSent("cy")})
	if err != nil || len(all) != 3 || len(p.AllSent()) != 3 {
		t.Fatalf("%v %v", all, err)
	}
	_, ada := comes(t, p, there("ada"), "")
	_, bob := comes(t, p, there("bob"), "")
	off := asSent("bob")
	off.Off = true
	double := asSent("dan")
	double.UserName = off.UserName
	all, err = p.SendsAll([]scim.User{off, double})
	if !errors.Is(err, ErrTaken) {
		t.Errorf("two with one name: %v", err)
	}
	gone := map[string]bool{}
	for _, is := range all {
		gone[is.Person.ID] = is.Gone
	}
	if len(all) != 3 || !gone[ada] || !gone[bob] || p.IsHere(ada) || p.IsHere(bob) || len(p.List()) != 3 {
		t.Errorf("one has left, one is off, one had never come: %+v", all)
	}
}

func TestTheServiceSaysNothingByItselfAnyMore(t *testing.T) {
	p := serviced(t, t.TempDir())
	id := sends(t, p, "", asSent("ada")).Person.ID
	waits := sends(t, p, "", asSent("bob")).Person.ID
	comes(t, p, there("ada"), "")
	off := asSent("ada")
	off.Off = true
	sends(t, p, id, off)
	if err := p.NoneSent(); err != nil {
		t.Fatal(err)
	}
	if one, _ := p.Get(id); !one.Blocked || one.Out.IsZero() || one.Sent != nil || p.IsHere(id) {
		t.Errorf("who was off is in again: %+v", one)
	}
	if err := p.LetBack(id); err != nil || !p.IsHere(id) {
		t.Errorf("somebody here lets them in: %v", err)
	}
	if got, err := p.Comes(there("bob"), Door{}); err != nil || got != waits {
		t.Errorf("who waits comes in as before: %q %v", got, err)
	}
}

// Who is out is out, also when it cannot be written down, and it is written as soon as the service says it again.
func TestWhatTheServiceSaysCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	p := serviced(t, dir)
	id := sends(t, p, "", asSent("ada")).Person.ID
	comes(t, p, there("ada"), "")
	inTheWay := filepath.Join(dir, file+".tmp")
	if err := os.Mkdir(inTheWay, 0o700); err != nil {
		t.Fatal(err)
	}
	if is, err := p.Sends("", asSent("bob")); err == nil || len(p.AllSent()) != 1 {
		t.Errorf("somebody new: %+v %v", is, err)
	}
	off := asSent("ada")
	off.Off = true
	if is, err := p.Sends(id, off); err == nil || !is.Gone || p.IsHere(id) {
		t.Errorf("%+v %v", is, err)
	}
	if err := os.Remove(inTheWay); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Sends(id, off); err != nil {
		t.Fatal(err)
	}
	if p = serviced(t, dir); p.IsHere(id) {
		t.Error("they are in again after a restart")
	}
}

func TestThereAreNotEndlesslyManyWhoWait(t *testing.T) {
	p := serviced(t, t.TempDir())
	for range mostSent {
		p.kept.People = append(p.kept.People, &Person{ID: newID(), Awaited: true, Out: time.Now(), Sent: &Sent{Issuer: at}})
	}
	if _, err := p.Sends("", asSent("ada")); err == nil {
		t.Error("there is no end to them")
	}
	if _, err := p.Prepare("Bob", ""); err != nil {
		t.Errorf("they take the place of those who are here: %v", err)
	}
}
