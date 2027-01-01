package people

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func open(t *testing.T, dir, names string) *People {
	t.Helper()
	p, err := Open(dir, names)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func letIn(t *testing.T, p *People, name string) (token, id string) {
	t.Helper()
	code, _, err := p.Invite("", "")
	if err == nil {
		token, id, err = p.ComeIn(code, name, "")
	}
	if err != nil {
		t.Fatal(err)
	}
	return token, id
}

func TestSomebodyComesInByALink(t *testing.T) {
	dir := t.TempDir()
	p := open(t, dir, "")
	first := p.First()
	if first == "" || p.Several() || p.NameOf("") != "The first person" {
		t.Errorf("at the start: %q, several %v, %q", first, p.Several(), p.NameOf(""))
	}
	code, l, err := p.Invite("", "")
	if err != nil || time.Until(l.Until) > 24*time.Hour || time.Until(l.Until) < 23*time.Hour {
		t.Fatal(l, err)
	}
	if _, _, err := p.ComeIn(code, " \u200b ", ""); err == nil {
		t.Error("somebody came in without a name")
	}
	token, id, err := p.ComeIn(code, "  Grace\u202e   Hopper ", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.ComeIn(code, "Eve", ""); !errors.Is(err, ErrLink) {
		t.Errorf("the link works twice: %v", err)
	}
	if _, _, err := p.ComeIn("", "Eve", ""); !errors.Is(err, ErrLink) {
		t.Errorf("no code: %v", err)
	}
	// Nobody can read in the file what lets somebody in.
	b, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil || strings.Contains(string(b), token) || strings.Contains(string(b), code) {
		t.Errorf("the file has a secret (%v)", err)
	}
	if at, _ := os.Stat(filepath.Join(dir, file)); at.Mode().Perm() != 0o600 {
		t.Errorf("the file: %v", at.Mode())
	}
	for _, at := range []*People{p, open(t, dir, "")} { // the same after a restart
		v, ok := at.BySession(token)
		if !ok || v.Person != id || v.Session == "" || id == first || at.First() != first || at.NameOf(id) != "Grace Hopper" || !at.Several() {
			t.Errorf("%+v %v, %q", v, ok, at.NameOf(id))
		}
		if _, ok := at.BySession(token[:len(token)-1]); ok {
			t.Error("a part of the token is enough")
		}
	}
	// One more browser of the same person.
	code, _, err = p.Invite(id, "")
	if err != nil {
		t.Fatal(err)
	}
	if again, same, err := p.ComeIn(code, "Eve", ""); err != nil || same != id || again == token || p.NameOf(id) != "Grace Hopper" {
		t.Errorf("%q, %v, %q", same, err, p.NameOf(id))
	}
}

func TestOfTwoWhoUseALinkAtOnceOneComesIn(t *testing.T) {
	p := open(t, t.TempDir(), "")
	code, _, err := p.Invite("", "")
	if err != nil {
		t.Fatal(err)
	}
	var in sync.Map
	var all sync.WaitGroup
	for i := range 20 {
		all.Go(func() {
			if token, _, err := p.ComeIn(code, "Person "+string(rune('a'+i)), ""); err == nil {
				in.Store(token, true)
			}
		})
	}
	all.Wait()
	n := 0
	in.Range(func(any, any) bool { n++; return true })
	if n != 1 || len(p.List()) != 2 {
		t.Errorf("%d came in, %d people", n, len(p.List()))
	}
}

// To ask whose link it is does not use it up, and a file of before says who has made it.
func TestWhoHasMadeALink(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		p := open(t, dir, "")
		_, grace := letIn(t, p, "Grace")
		code, l, err := p.Invite(grace, p.First())
		if err != nil {
			t.Fatal(err)
		}
		for _, at := range []*People{p, open(t, dir, "")} {
			if of, there := at.LinkOf(code); !there || of.ID != l.ID || of.For != grace || of.By != p.First() {
				t.Errorf("%+v, %v", of, there)
			}
			for _, other := range []string{"", code[1:], l.ID} {
				if of, there := at.LinkOf(other); there {
					t.Errorf("%q is a code of %+v", other, of)
				}
			}
		}
		time.Sleep(24 * time.Hour)
		if of, there := p.LinkOf(code); there {
			t.Errorf("a day later: %+v", of)
		}
		code, _, _ = p.Invite(grace, grace)
		if _, _, err := p.ComeIn(code, "", ""); err != nil {
			t.Fatal(err)
		}
		if _, there := p.LinkOf(code); there {
			t.Error("it is there after it was used")
		}
	})
}

func TestALinkAndASessionEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := open(t, t.TempDir(), "")
		late, _, _ := p.Invite("", "")
		back, l, _ := p.Invite("", "")
		if was, err := p.TakeBack(l.ID); !was || err != nil {
			t.Error(was, err)
		}
		if _, _, err := p.ComeIn(back, "Eve", ""); !errors.Is(err, ErrLink) {
			t.Errorf("a link that was taken back: %v", err)
		}
		token, _ := letIn(t, p, "Grace")
		time.Sleep(24 * time.Hour)
		if _, _, err := p.ComeIn(late, "Eve", ""); !errors.Is(err, ErrLink) || len(p.Links()) != 0 {
			t.Errorf("a day later: %v, %v", err, p.Links())
		}
		for range 5 {
			time.Sleep(80 * 24 * time.Hour)
			if _, ok := p.BySession(token); !ok {
				t.Fatal("a browser that comes again and again has to sign in anew")
			}
		}
		time.Sleep(91 * 24 * time.Hour)
		if _, ok := p.BySession(token); ok {
			t.Error("a browser that did not come for 91 days is still signed in")
		}
	})
}

func TestWhoIsTakenOutIsOutAtOnce(t *testing.T) {
	dir := t.TempDir()
	p := open(t, dir, "")
	token, id := letIn(t, p, "Grace")
	stays, _ := letIn(t, p, "Alan")
	link, _, _ := p.Invite(id, "")
	v, _ := p.BySession(token)
	phone, _ := p.Visit(id)
	other, _ := p.BySession(stays)
	if err := p.TakeOut(id); err != nil {
		t.Fatal(err)
	}
	if v.Over.Err() == nil || phone.Over.Err() == nil || other.Over.Err() != nil {
		t.Errorf("what is open: %v, %v; of somebody else: %v", v.Over.Err(), phone.Over.Err(), other.Over.Err())
	}
	for _, at := range []*People{p, open(t, dir, "")} {
		if _, ok := at.BySession(token); ok {
			t.Error("the session goes on")
		}
		if _, err := at.Visit(id); !errors.Is(err, ErrOut) {
			t.Errorf("the phone goes on: %v", err)
		}
		if _, _, err := at.ComeIn(link, "Grace", ""); !errors.Is(err, ErrLink) {
			t.Errorf("their link: %v", err)
		}
		if _, _, err := at.Invite(id, ""); !errors.Is(err, ErrNobody) {
			t.Errorf("a new link for them: %v", err)
		}
		if at.NameOf(id) != "Grace" {
			t.Errorf("their name on what they have said: %q", at.NameOf(id))
		}
	}
	if err := p.TakeOut(p.First()); !errors.Is(err, ErrFirst) {
		t.Errorf("the first person: %v", err)
	}
	if err := p.LetBack(id); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.BySession(token); ok {
		t.Error("the old session came back too")
	}
	if v, err := p.Visit(id); err != nil || v.Over.Err() != nil {
		t.Error("they are back:", v, err)
	}
}

// Somebody who is blocked is out at once and keeps what they have: afterwards their browser and their phone are in again.
func TestWhoIsBlockedIsOutForATime(t *testing.T) {
	dir := t.TempDir()
	p := open(t, dir, "")
	token, id := letIn(t, p, "Grace")
	link, _, _ := p.Invite(id, "")
	made, _, _ := p.Invite("", id)
	if err := p.Own(Subscription, "s-1", id); err != nil {
		t.Fatal(err)
	}
	v, _ := p.BySession(token)
	phone, _ := p.Visit(id)
	if err := p.Block(id, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if v.Over.Err() == nil || phone.Over.Err() == nil {
		t.Errorf("what is open goes on: %v, %v", v.Over.Err(), phone.Over.Err())
	}
	for _, at := range []*People{p, open(t, dir, "")} {
		if _, ok := at.BySession(token); ok {
			t.Error("the session goes on")
		}
		if err := at.NotNow(token); !errors.Is(err, ErrOut) || !strings.Contains(err.Error(), "You are blocked") {
			t.Errorf("their browser hears %v", err)
		}
		if _, err := at.Visit(id); !errors.Is(err, ErrOut) {
			t.Errorf("the phone goes on: %v", err)
		}
		for _, code := range []string{link, made} {
			if _, _, err := at.ComeIn(code, "Eve", ""); !errors.Is(err, ErrLink) {
				t.Errorf("a link for them, or by them: %v", err)
			}
		}
		if _, here := at.WhoseSubscription("s-1"); here || at.IsHere(id) {
			t.Error("something runs on what is theirs")
		}
		if one, _ := at.Get(id); one.Out.IsZero() || !one.Blocked {
			t.Errorf("they are %+v", one)
		}
		if !at.Several() {
			t.Error("whoever comes back does not count")
		}
	}
	if err := p.LetBack(id); err != nil {
		t.Fatal(err)
	}
	for _, at := range []*People{p, open(t, dir, "")} {
		if v, ok := at.BySession(token); !ok || v.Over.Err() != nil || at.NotNow(token) != nil {
			t.Errorf("their browser is not in again: %v", v)
		}
		if v, err := at.Visit(id); err != nil || v.Over.Err() != nil {
			t.Errorf("their phone is not in again: %v %v", v, err)
		}
		if _, here := at.WhoseSubscription("s-1"); !here {
			t.Error("their subscription does not count again")
		}
	}

	if err := p.Block(p.First(), time.Time{}); !errors.Is(err, ErrFirst) {
		t.Errorf("the first person: %v", err)
	}
	if err := p.Block(id, time.Now().Add(-time.Minute)); !errors.Is(err, ErrBefore) {
		t.Errorf("a block that is over: %v", err)
	}
	if err := p.Block("p-none", time.Time{}); !errors.Is(err, ErrNobody) {
		t.Errorf("nobody: %v", err)
	}
	// Whoever is blocked can be taken out for good, and not the other way round.
	if err := p.Block(id, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := p.TakeOut(id); err != nil {
		t.Fatal(err)
	}
	if one, _ := p.Get(id); one.Out.IsZero() || one.Blocked {
		t.Errorf("taken out: %+v", one)
	}
	if err := p.Block(id, time.Time{}); !errors.Is(err, ErrNobody) {
		t.Errorf("blocked after that: %v", err)
	}
	if err := p.NotNow(token); err != nil {
		t.Errorf("their browser after that: %v", err)
	}
}

// A block with an end is over by itself, also when Agenity did not run at that moment, and whoever listens hears it once.
func TestABlockEndsByItself(t *testing.T) {
	dir := t.TempDir()
	p := open(t, dir, "")
	token, id := letIn(t, p, "Grace")
	heard := make(chan []string, 9)
	p.ComesBack(func(people []string) { heard <- people })
	if err := p.Block(id, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := p.NotNow(token); err == nil || !strings.Contains(err.Error(), "until ") {
		t.Errorf("it does not say until when: %v", err)
	}
	if p.IsHere(id) {
		t.Error("they are here")
	}
	b, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Block(id, time.Now().Add(500*time.Millisecond)); err != nil { // another end for the same block
		t.Fatal(err)
	}
	select {
	case who := <-heard:
		if len(who) != 1 || who[0] != id || !p.IsHere(id) {
			t.Errorf("%v came back, here: %v", who, p.IsHere(id))
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the block goes on")
	}
	if _, ok := p.BySession(token); !ok {
		t.Error("their browser is not in again")
	}
	if one, _ := open(t, dir, "").Get(id); !one.Out.IsZero() || one.Blocked || !one.Until.IsZero() {
		t.Errorf("the file has %+v", one)
	}

	// The same file, read after the end.
	dir = t.TempDir()
	b = regexp.MustCompile(`"until": "[^"]*"`).ReplaceAll(b, []byte(`"until": "2026-02-03T04:05:06Z"`))
	if err := os.WriteFile(filepath.Join(dir, file), b, 0o600); err != nil {
		t.Fatal(err)
	}
	p = open(t, dir, "")
	if one, _ := p.Get(id); !one.Out.IsZero() || one.Blocked || !p.IsHere(id) {
		t.Errorf("after a restart: %+v", one)
	}
	p.ComesBack(func(people []string) { heard <- people })
	if len(heard) != 1 {
		t.Error("nobody hears that they are back")
	}
}

// What a version before has written is read as it was: whoever was taken out stays out.
func TestAFileFromBeforeBlocks(t *testing.T) {
	dir := t.TempDir()
	before := `{"first":"p-1","people":[{"id":"p-1","name":"Ada","since":"2026-01-02T03:04:05Z"},{"id":"p-2","name":"Grace","since":"2026-01-02T03:04:05Z","out":"2026-02-03T04:05:06Z"},{"id":"p-3","name":"Eve","since":"2026-01-02T03:04:05Z"}]}`
	if err := os.WriteFile(filepath.Join(dir, file), []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	p := open(t, dir, "")
	p.ComesBack(func(people []string) { t.Errorf("%v came back", people) })
	if p.IsHere("p-2") || !p.IsHere("p-3") || !p.IsHere("") {
		t.Error("somebody else is here than before")
	}
	if _, err := p.Visit("p-2"); err != ErrOut {
		t.Errorf("they hear %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, file)); string(b) != before {
		t.Errorf("the file was written anew: %s", b)
	}
}

func TestSigningOutEndsOneBrowser(t *testing.T) {
	p := open(t, t.TempDir(), "")
	one, id := letIn(t, p, "Grace")
	code, _, _ := p.Invite(id, "")
	two, _, _ := p.ComeIn(code, "", "")
	here, _ := p.BySession(one)
	there, _ := p.BySession(two)
	if err := p.SignOut(here.Session); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.BySession(one); ok || here.Over.Err() == nil || there.Over.Err() != nil {
		t.Errorf("here %v %v, there %v", ok, here.Over.Err(), there.Over.Err())
	}
}

// nothing is there from before, and something.
func nothing() bool   { return false }
func something() bool { return true }

func signIn(subject string) SignIn {
	return SignIn{Issuer: "https://id.example.org", Subject: subject, Name: "Person " + subject, Mail: subject + "@example.org", MailIsTheirs: true}
}

func TestWhoTheFirstPersonIsAtACompany(t *testing.T) {
	come := func(t *testing.T, p *People, is SignIn) string {
		t.Helper()
		v, err := p.BySignIn(is, nothing)
		if err != nil {
			t.Fatal(err)
		}
		return v.Person
	}
	t.Run("nobody says it: the first who comes, and they are told", func(t *testing.T) {
		dir := t.TempDir()
		first := open(t, dir, "").First() // the update
		p := open(t, dir, "")
		if ada := come(t, p, signIn("ada")); ada != first || !p.Found(ada) {
			t.Errorf("%s, told %v", ada, p.Found(ada))
		}
		grace := come(t, p, signIn("grace"))
		if grace == first || p.Found(grace) || !p.Several() {
			t.Error(grace)
		}
		again := open(t, dir, "")
		if come(t, again, signIn("grace")) != grace || come(t, again, signIn("ada")) != first || !again.Found(first) {
			t.Error("another one after a restart")
		}
		if err := again.HasReadIt(); err != nil || again.Found(first) || open(t, dir, "").Found(first) {
			t.Error("told again", err)
		}
	})
	for what, names := range map[string]string{"by the address": "ADA@example.org", "by the name that the issuer has": "ada"} {
		t.Run("the installation says it "+what, func(t *testing.T) {
			p := open(t, t.TempDir(), names)
			first := p.First()
			if come(t, p, signIn("grace")) == first {
				t.Error("somebody who came sooner")
			}
			liar := signIn("eve")
			liar.Mail, liar.MailIsTheirs = "ada@example.org", false
			if come(t, p, liar) == first {
				t.Error("an address that nobody has checked")
			}
			if come(t, p, signIn("ada")) != first || p.Found(first) {
				t.Error("not the one who is named, or they are told")
			}
		})
	}
	t.Run("it is the name at the issuer, not the address", func(t *testing.T) {
		p := open(t, t.TempDir(), "")
		ada := come(t, p, signIn("ada"))
		moved := signIn("ada")
		moved.Name, moved.Mail = "Ada L.", "ada@example.net"
		if come(t, p, moved) != ada || p.NameOf(ada) != "Ada L." {
			t.Error("a new address, a new person")
		}
		heir := signIn("nine")
		heir.Mail = "ada@example.org"
		elsewhere := signIn("ada")
		elsewhere.Issuer = "https://id.example.net"
		if come(t, p, heir) == ada || come(t, p, elsewhere) == ada {
			t.Error("somebody who got the old address, or has the same name elsewhere, is taken for her")
		}
	})
	t.Run("whoever is out stays out", func(t *testing.T) {
		p := open(t, t.TempDir(), "")
		come(t, p, signIn("ada"))
		grace := come(t, p, signIn("grace"))
		if err := p.TakeOut(grace); err != nil {
			t.Fatal(err)
		}
		if _, err := p.BySignIn(signIn("grace"), nothing); !errors.Is(err, ErrOut) {
			t.Error(err)
		}
		if err := p.LetBack(grace); err != nil || come(t, p, signIn("grace")) != grace {
			t.Error("not back", err)
		}
	})
}

// Whom the installation names IS the first person, whenever they come and whoever was it before.
func TestTheInstallationNamesTheFirstPerson(t *testing.T) {
	come := func(t *testing.T, p *People, is SignIn, past func() bool) string {
		t.Helper()
		v, err := p.BySignIn(is, past)
		if err != nil {
			t.Fatal(err)
		}
		return v.Person
	}
	t.Run("they came before their address was checked", func(t *testing.T) {
		dir := t.TempDir()
		p := open(t, dir, "ada@example.org")
		early := signIn("ada")
		early.MailIsTheirs = false
		was := come(t, p, early, something)
		grace := come(t, p, signIn("grace"), something)
		if was == p.First() || grace == p.First() {
			t.Fatal("somebody who is not named is the first person")
		}
		if err := errors.Join(p.Own(Subscription, "hers", was), p.Own(Subscription, "graces", grace)); err != nil {
			t.Fatal(err)
		}
		open := mustVisit(t, p, was)
		var news []Change
		p.Hears(func(c Change) { news = append(news, c) })
		if len(news) != 2 {
			t.Errorf("two have come who are not it, and it is told %+v", news)
		}
		news = nil
		if come(t, p, signIn("ada"), something) != p.First() || p.Found(p.First()) {
			t.Fatal("not the first person, or told that she was the first who came")
		}
		if len(news) != 1 || news[0].Was != was || !strings.Contains(news[0].Text, "Person ada") {
			t.Errorf("what is told: %+v", news)
		}
		select {
		case <-open.Over.Done(): // it had begun as somebody who may less
		default:
			t.Error("what she had open goes on as somebody else")
		}
		for _, p := range []*People{p, reopen(t, dir, "ada@example.org"), reopen(t, dir, "")} {
			if p.OwnerOf(Subscription, "hers") != p.First() || p.OwnerOf(Subscription, "graces") != grace || p.WhoIs(was, time.Time{}) != "" ||
				p.NameOf(was) != "Person ada" || len(p.List()) != 2 || !slices.Contains(p.IDsOf(p.First()), was) {
				t.Errorf("what she had did not come along: %+v %q", p.List(), p.IDsOf(""))
			}
			if come(t, p, signIn("ada"), something) != p.First() || come(t, p, signIn("grace"), something) != grace {
				t.Error("another one the next time")
			}
		}
	})
	t.Run("they come and are not recognised", func(t *testing.T) {
		notChecked := signIn("ada")
		notChecked.MailIsTheirs = false
		for says, one := range map[string]struct {
			names string
			is    SignIn
		}{"has checked it": {"ada@example.org", notChecked}, "who has not come yet": {"adaa@example.org", signIn("ada")}} {
			p := open(t, t.TempDir(), one.names)
			var news []Change
			p.Hears(func(c Change) { news = append(news, c) })
			for range 2 {
				if come(t, p, one.is, something) == p.First() {
					t.Fatal("she is the first person")
				}
			}
			if len(news) != 1 || news[0].Was+news[0].Left != "" || !strings.HasPrefix(news[0].Text, "Person ada has signed in and does not see what is from before") || !strings.Contains(news[0].Text, says) {
				t.Errorf("it is told %+v, and not once that %q", news, says)
			}
		}
	})
	t.Run("somebody else was it until the setting came", func(t *testing.T) {
		dir := t.TempDir()
		p := open(t, dir, "")
		if err := p.Own(Phone, "from before", ""); err != nil {
			t.Fatal(err)
		}
		if come(t, p, signIn("eve"), nothing) != p.First() {
			t.Fatal("she is the first of a new one")
		}
		if err := p.Own(Subscription, "eves", ""); err != nil {
			t.Fatal(err)
		}
		during := time.Now()
		p = open(t, dir, "ada")
		var news []Change
		p.Hears(func(c Change) { news = append(news, c) })
		if len(news) != 1 || !strings.Contains(news[0].Text, "Person eve") {
			t.Fatalf("the start does not say it: %+v", news)
		}
		eve := come(t, p, signIn("eve"), nothing) // before Ada has come
		if eve == p.First() {
			t.Fatal("she is still the first person")
		}
		if news[0].Left != eve {
			t.Errorf("it is told that she goes on as %q, and she is %q", news[0].Left, eve)
		}
		if ada := come(t, p, signIn("ada"), something); ada != p.First() {
			t.Fatal("Ada is not the first person")
		}
		p = open(t, dir, "ada")
		if p.OwnerOf(Subscription, "eves") != eve || p.OwnerOf(Subscription, "nobody said") != p.First() {
			t.Error("Eve lost what she has connected, or has what was there")
		}
		if p.WhoIs("", during) != eve || p.WhoIs("", time.Time{}) != "" || p.WhoIs("", time.Now()) != "" || !slices.Contains(p.IDsOf(eve), "") {
			t.Errorf("who said something then: %q, now: %q", p.WhoIs("", during), p.WhoIs("", time.Now()))
		}
		if err := p.TakeOut(eve); err != nil {
			t.Error(err)
		}
		// Back again: she takes with her what she had in between.
		if err := p.LetBack(eve); err != nil {
			t.Fatal(err)
		}
		p = open(t, dir, "eve")
		if come(t, p, signIn("eve"), something) != p.First() || p.OwnerOf(Subscription, "eves") != p.First() || p.WhoIs("", during) != "" {
			t.Error("not all is hers again")
		}
		if ada := come(t, p, signIn("ada"), something); ada == p.First() || len(p.List()) != 2 {
			t.Error("two are the first person, or one is there twice", p.List())
		}
	})
	t.Run("what opens something of theirs goes with the human", func(t *testing.T) {
		dir := t.TempDir()
		p := open(t, dir, "")
		if err := p.Own(Source, "connected on the PC", ""); err != nil { // before there was a company
			t.Fatal(err)
		}
		if come(t, p, signIn("eve"), nothing) != p.First() {
			t.Fatal("she is the first of a new one")
		}
		p = open(t, dir, "ada") // from here on, before anybody has come
		eve, here := p.Whose(Source, "connected on the PC")
		if eve == p.First() || !here {
			t.Errorf("it waits for the next first person: %q, %v", eve, here)
		}
		ada := come(t, p, signIn("ada"), something)
		if err := p.Own(Source, "hers", ada); err != nil {
			t.Fatal(err)
		}
		for name, p := range map[string]*People{"now": p, "after a start": open(t, dir, "ada")} {
			if is, _ := p.Whose(Source, "connected on the PC"); is != eve || is != come(t, p, signIn("eve"), something) {
				t.Errorf("%s: Eve does not have what she has connected, but %q", name, is)
			}
			if is, here := p.Whose(Source, "hers"); is != p.First() || !here {
				t.Errorf("%s: Ada does not have hers, but %q", name, is)
			}
			if is, here := p.Whose(Source, "nobody noted it"); is != "" || here {
				t.Errorf("%s: what nobody has noted is that of %q", name, is)
			}
		}
		if err := p.TakeOut(eve); err != nil {
			t.Fatal(err)
		}
		if is, here := p.Whose(Source, "connected on the PC"); is != eve || here {
			t.Errorf("she was taken out, and it is of %q, %v", is, here)
		}
	})
	t.Run("what somebody wrote under an ID of their own stays theirs", func(t *testing.T) {
		dir := t.TempDir()
		come(t, open(t, dir, "eve"), signIn("eve"), something)
		p := open(t, dir, "eve")
		was := come(t, p, signIn("ada"), something)
		during := time.Now() // Eve is the first person, and both write something
		p = open(t, dir, "ada")
		if come(t, p, signIn("ada"), something) != p.First() {
			t.Fatal("Ada is not the first person")
		}
		eve := come(t, p, signIn("eve"), something)
		if p.WhoIs(was, during) != "" || p.WhoIs("", during) != eve || p.WhoIs(p.First(), during) != eve {
			t.Errorf("Ada wrote it, and it is that of %q; Eve wrote the other, and it is that of %q", p.WhoIs(was, during), p.WhoIs("", during))
		}
		p = open(t, dir, "eve") // and back
		if come(t, p, signIn("eve"), something) != p.First() {
			t.Fatal("Eve is not the first person")
		}
		if ada := come(t, p, signIn("ada"), something); p.WhoIs(was, during) != ada || p.WhoIs("", during) != "" {
			t.Errorf("after the way back Ada wrote it as %q, and Eve as %q", p.WhoIs(was, during), p.WhoIs("", during))
		}
	})
	t.Run("a new address at the issuer takes nothing away", func(t *testing.T) {
		dir := t.TempDir()
		come(t, open(t, dir, "ada@example.org"), signIn("ada"), something)
		moved := signIn("ada")
		moved.Mail = "ada@example.net"
		p := open(t, dir, "ada@example.org")
		come(t, p, moved, something)
		if p = open(t, dir, "ada@example.org"); come(t, p, moved, something) != p.First() {
			t.Error("she married, and lost her Agenity")
		}
		// Somebody else gets the old address. That is no reason to give them hers.
		heir := signIn("nine")
		heir.Mail = "ada@example.org"
		if come(t, p, heir, something) == p.First() || come(t, p, moved, something) != p.First() {
			t.Error("two take it from each other")
		}
	})
	t.Run("nobody is named, and there is something from before", func(t *testing.T) {
		dir := t.TempDir()
		p := open(t, dir, "")
		for range 2 {
			if v, err := p.BySignIn(signIn("eve"), something); !errors.Is(err, ErrNoFirst) {
				t.Error("she comes in", v, err)
			}
		}
		if len(p.List()) != 1 || p.List()[0].Subject != "" {
			t.Errorf("somebody was written down: %+v", p.List())
		}
		if p = open(t, dir, "ada"); come(t, p, signIn("ada"), something) != p.First() {
			t.Error("with the setting she does not get what is hers")
		}
		// The setting goes away again. Ada stays who she is, and nobody else becomes it.
		p = open(t, dir, "")
		if come(t, p, signIn("eve"), something) == p.First() || come(t, p, signIn("ada"), something) != p.First() {
			t.Error("another first person without the setting")
		}
		open(t, dir, "bob") // Ada is it no more, and Bob never comes
		if _, err := open(t, dir, "").BySignIn(signIn("mallory"), nothing); !errors.Is(err, ErrNoFirst) {
			t.Error("an Agenity that belonged to somebody goes to whoever comes:", err)
		}
	})
	t.Run("one who was taken out is not the first person, also when they are named", func(t *testing.T) {
		dir := t.TempDir()
		p := open(t, dir, "ada")
		grace := come(t, p, signIn("grace"), something)
		if err := p.TakeOut(grace); err != nil {
			t.Fatal(err)
		}
		if _, err := open(t, dir, "grace").BySignIn(signIn("grace"), something); !errors.Is(err, ErrOut) {
			t.Error(err)
		}
	})
	t.Run("it counts only when it is written down", func(t *testing.T) {
		dir := t.TempDir()
		p := open(t, dir, "ada@example.org")
		early := signIn("ada")
		early.MailIsTheirs = false
		was := come(t, p, early, something)
		if err := errors.Join(p.Own(Phone, "hers", was), os.Mkdir(filepath.Join(dir, file+".tmp"), 0o700)); err != nil {
			t.Fatal(err)
		}
		if v, err := p.BySignIn(signIn("ada"), something); err == nil {
			t.Error("the first person until the restart", v)
		}
		if p.OwnerOf(Phone, "hers") != was || len(p.List()) != 2 || p.WhoIs(was, time.Time{}) != was {
			t.Errorf("half of it stayed: %+v", p.List())
		}
		if err := os.Remove(filepath.Join(dir, file+".tmp")); err != nil {
			t.Fatal(err)
		}
		if come(t, p, signIn("ada"), something) != p.First() || p.OwnerOf(Phone, "hers") != p.First() {
			t.Error("not later either")
		}
	})
}

func reopen(t *testing.T, dir, names string) *People { return open(t, dir, names) }

func mustVisit(t *testing.T, p *People, id string) Visit {
	t.Helper()
	v, err := p.Visit(id)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// What a phone does says nothing about whether the company still lets somebody in.
func TestWhenASignInWasChecked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		p := open(t, dir, "ada")
		v, err := p.BySignIn(signIn("ada"), something)
		if err != nil {
			t.Fatal(err)
		}
		since := func(p *People) time.Duration {
			one, _ := p.Get(v.Person)
			return time.Since(one.Checked)
		}
		for range 3 * 24 {
			time.Sleep(time.Hour)
			mustVisit(t, p, v.Person)
		}
		if is, again := since(p), since(open(t, dir, "ada")); is != 3*24*time.Hour || again != is {
			t.Errorf("checked %v ago, after a restart %v", is, again)
		}
		// Somebody who is there all day: after a restart it is at most an hour wrong, and never too young.
		for range 5 {
			time.Sleep(25 * time.Minute)
			mustVisit(t, p, v.Person)
			if _, err := p.BySignIn(signIn("ada"), something); err != nil {
				t.Fatal(err)
			}
		}
		if is, again := since(p), since(open(t, dir, "ada")); is != 0 || again > time.Hour || again < 0 {
			t.Errorf("checked %v ago, after a restart %v", is, again)
		}
	})
}

// Of two who come first at the same moment one is it, also after a restart.
func TestOneIsTheFirst(t *testing.T) {
	dir := t.TempDir()
	p := open(t, dir, "")
	ids := make([]string, 20)
	var all sync.WaitGroup
	for i := range ids {
		all.Go(func() {
			v, _ := p.BySignIn(signIn("p"+string(rune('a'+i))), nothing)
			ids[i] = v.Person
		})
	}
	all.Wait()
	n := 0
	for i, id := range ids {
		if id == p.First() {
			n++
			if v, err := open(t, dir, "").BySignIn(signIn("p"+string(rune('a'+i))), nothing); err != nil || v.Person != id {
				t.Error("after a restart", v, err)
			}
		}
	}
	if n != 1 || len(p.List()) != 20 {
		t.Errorf("%d are the first person of %d", n, len(p.List()))
	}
}

// With an empty list the next one to come would get everything. So a file that cannot be read ends the start.
func TestAFileThatCannotBeRead(t *testing.T) {
	for what, text := range map[string]string{"cut off": `{"first": "p-1", "peo`, "empty": "", "nobody is the first": `{"first":"","people":[]}`, "the first is not there": `{"first":"p-1","people":[]}`} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(dir, ""); err == nil {
			t.Errorf("%s: nobody noticed", what)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, file)); string(b) != text {
			t.Errorf("%s: the file was changed", what)
		}
	}
}

// What cannot be written down does not count either: after a restart it would be different.
func TestNothingCountsThatIsNotWrittenDown(t *testing.T) {
	dir := t.TempDir()
	p := open(t, dir, "")
	code, _, _ := p.Invite("", "")
	if err := os.Mkdir(filepath.Join(dir, file+".tmp"), 0o700); err != nil { // the file cannot be written
		t.Fatal(err)
	}
	if _, _, err := p.ComeIn(code, "Grace", ""); err == nil || len(p.List()) != 1 {
		t.Error("somebody came in", err)
	}
	if v, err := p.BySignIn(signIn("ada"), nothing); err == nil {
		t.Error("somebody is the first person only until the restart", v)
	}
	if err := p.Own(Phone, "a", p.First()); err == nil {
		t.Error("a phone has an owner only until the restart")
	}
	if err := os.Remove(filepath.Join(dir, file+".tmp")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.ComeIn(code, "Grace", ""); err != nil {
		t.Error("the link was used up by the attempt that failed:", err)
	}
}

func TestNobodyIsTakenForSomebodyElse(t *testing.T) {
	p := open(t, t.TempDir(), "")
	if err := p.Rename("", "Ada"); err != nil {
		t.Fatal(err)
	}
	code, _, _ := p.Invite("", "")
	for _, name := range []string{"Ada", "ada", " A\u200bda"} {
		if _, _, err := p.ComeIn(code, name, ""); !errors.Is(err, ErrName) {
			t.Errorf("%q: %v", name, err)
		}
	}
	_, id := letIn(t, p, "Grace")
	if err := p.Rename(id, "ADA"); !errors.Is(err, ErrName) {
		t.Error(err)
	}
	// A company can have two of a name.
	c := open(t, t.TempDir(), "")
	one, two := signIn("a1"), signIn("a2")
	one.Name, two.Name = "Ada", "Ada"
	a, _ := c.BySignIn(one, nothing)
	b, _ := c.BySignIn(two, nothing)
	if c.NameOf(a.Person) != "Ada (a1@example.org)" || c.NameOf(b.Person) != "Ada (a2@example.org)" {
		t.Error(c.NameOf(a.Person), c.NameOf(b.Person))
	}
	if err := c.Rename(b.Person, "Grace"); err == nil {
		t.Error("the company says the name")
	}
}

func TestWhoseItIs(t *testing.T) {
	dir := t.TempDir()
	p := open(t, dir, "")
	_, grace := letIn(t, p, "Grace")
	if err := p.Own(Phone, "a", grace); err != nil {
		t.Fatal(err)
	}
	again := open(t, dir, "")
	if again.OwnerOf(Phone, "a") != grace || again.OwnerOf(Phone, "b") != p.First() || again.OwnerOf(Subscription, "a") != p.First() || len(again.Of(Phone, grace)) != 1 {
		t.Error("not whose it is")
	}
	if err := p.Own(Phone, "c", "p-nobody"); !errors.Is(err, ErrNobody) {
		t.Error(err)
	}
	again.Disown(Phone, "a")
	if open(t, dir, "").OwnerOf(Phone, "a") != p.First() {
		t.Error("still hers")
	}
}

// Whoever makes a link for somebody can come in as them. They see it, in each of their own browsers, and end it.
func TestAPersonSeesWhereTheyAreSignedIn(t *testing.T) {
	p := open(t, t.TempDir(), "")
	comes := func(whom, by, what string) (session string) {
		t.Helper()
		code, _, err := p.Invite(whom, by)
		if err != nil {
			t.Fatal(err)
		}
		token, _, err := p.ComeIn(code, "Grace", what)
		if err != nil {
			t.Fatal(err)
		}
		v, _ := p.BySession(token)
		time.Sleep(2 * time.Millisecond)
		return v.Session
	}
	ada := p.First()
	desk := comes("", ada, "Firefox")
	grace := p.List()[1].ID
	news := func(at string) (all []string) {
		for _, b := range p.Browsers(grace, at) {
			if b.New {
				if b.By != "" && b.By != ada {
					t.Errorf("made by %q", b.By)
				}
				all = append(all, b.What+map[bool]string{true: " with a link of Ada"}[b.By == ada])
			}
		}
		return all
	}
	phone := comes(grace, grace, "Safari")
	other := comes(grace, ada, "Chrome")
	for at, want := range map[string][]string{desk: {"Chrome with a link of Ada", "Safari"}, phone: {"Chrome with a link of Ada"}, other: nil, "": nil} {
		if got := news(at); !slices.Equal(got, want) {
			t.Errorf("new for %q: %q, want %q", at, got, want)
		}
	}
	// Who came in as her says that they have read it. That takes the word away from nobody else.
	if err := p.HasReadOf(other); err != nil || len(news(desk)) != 2 || len(news(phone)) != 1 {
		t.Errorf("%v: %q, %q", err, news(desk), news(phone))
	}
	if err := p.HasReadOf(desk); err != nil || len(news(desk)) != 0 || len(news(phone)) != 1 {
		t.Errorf("%v: %q, %q", err, news(desk), news(phone))
	}
	if len(p.Browsers(ada, desk)) != 0 {
		t.Errorf("somebody else sees them: %+v", p.Browsers(ada, desk))
	}
	if err := p.EndsBrowser(ada, other); !errors.Is(err, ErrNobody) || len(p.Browsers(grace, desk)) != 3 {
		t.Errorf("somebody else ends one: %v", err)
	}
	if err := p.EndsBrowser(grace, other); err != nil || len(p.Browsers(grace, desk)) != 2 {
		t.Errorf("she ends it: %v, %+v", err, p.Browsers(grace, desk))
	}
}

// An address can move to somebody else: it is theirs of whom the company has said it last, also while a page of the one who had
// it before still brings what was so then.
func TestAnAddressIsOfWhoeverHasItNow(t *testing.T) {
	dir := t.TempDir()
	p := open(t, dir, "")
	at := time.Now().Add(-time.Hour).UTC()
	comes := func(who, mail string, theirs bool, made time.Time) string {
		t.Helper()
		v, err := p.BySignIn(SignIn{Issuer: "https://id.example.org", Subject: who, Name: who, Mail: mail, MailIsTheirs: theirs, Made: made}, nothing)
		if err != nil {
			t.Fatal(err)
		}
		return v.Person
	}
	has := func(when, want string) {
		t.Helper()
		for what, p := range map[string]*People{"now": p, "after a restart": open(t, dir, "")} {
			if one, _ := p.ByAddress(" Desk@example.org "); one.ID != want {
				t.Errorf("%s, %s: %q (%s) has the address, want %q", when, what, one.ID, one.Name, want)
			}
		}
	}
	comes("ada", "ada@example.org", true, at)
	has("before anybody comes with it", "")
	cat := comes("cat", "desk@example.org", true, at)
	has("cat has it", cat)
	comes("eve", "desk@example.org", false, at.Add(time.Minute))
	has("the company has not checked that it is hers", cat)
	dan := comes("dan", "desk@example.org", true, at.Add(10*time.Minute))
	has("dan has it now", dan)
	comes("cat", "desk@example.org", true, at.Add(5*time.Minute))
	has("a page of cat from before", dan)
	comes("cat", "cat@example.org", true, at.Add(20*time.Minute))
	comes("cat", "desk@example.org", true, at.Add(5*time.Minute))
	if one, _ := p.Get(cat); one.Mail != "cat@example.org" {
		t.Errorf("what was so before counts again: %+v", one)
	}
	if err := p.TakeOut(dan); err != nil {
		t.Fatal(err)
	}
	has("dan has no access any more", dan)
	if _, is := p.ByAddress(""); is {
		t.Error("somebody has no address")
	}
}
