package people

import (
	"errors"
	"os"
	"path/filepath"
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
	code, _, err := p.Invite("")
	if err == nil {
		token, id, err = p.ComeIn(code, name)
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
	code, l, err := p.Invite("")
	if err != nil || time.Until(l.Until) > 24*time.Hour || time.Until(l.Until) < 23*time.Hour {
		t.Fatal(l, err)
	}
	if _, _, err := p.ComeIn(code, " \u200b "); err == nil {
		t.Error("somebody came in without a name")
	}
	token, id, err := p.ComeIn(code, "  Grace\u202e   Hopper ")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.ComeIn(code, "Eve"); !errors.Is(err, ErrLink) {
		t.Errorf("the link works twice: %v", err)
	}
	if _, _, err := p.ComeIn("", "Eve"); !errors.Is(err, ErrLink) {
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
	code, _, err = p.Invite(id)
	if err != nil {
		t.Fatal(err)
	}
	if again, same, err := p.ComeIn(code, "Eve"); err != nil || same != id || again == token || p.NameOf(id) != "Grace Hopper" {
		t.Errorf("%q, %v, %q", same, err, p.NameOf(id))
	}
}

func TestOfTwoWhoUseALinkAtOnceOneComesIn(t *testing.T) {
	p := open(t, t.TempDir(), "")
	code, _, err := p.Invite("")
	if err != nil {
		t.Fatal(err)
	}
	var in sync.Map
	var all sync.WaitGroup
	for i := range 20 {
		all.Go(func() {
			if token, _, err := p.ComeIn(code, "Person "+string(rune('a'+i))); err == nil {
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

func TestALinkAndASessionEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := open(t, t.TempDir(), "")
		late, _, _ := p.Invite("")
		back, l, _ := p.Invite("")
		if was, err := p.TakeBack(l.ID); !was || err != nil {
			t.Error(was, err)
		}
		if _, _, err := p.ComeIn(back, "Eve"); !errors.Is(err, ErrLink) {
			t.Errorf("a link that was taken back: %v", err)
		}
		token, _ := letIn(t, p, "Grace")
		time.Sleep(24 * time.Hour)
		if _, _, err := p.ComeIn(late, "Eve"); !errors.Is(err, ErrLink) || len(p.Links()) != 0 {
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
	link, _, _ := p.Invite(id)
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
		if _, _, err := at.ComeIn(link, "Grace"); !errors.Is(err, ErrLink) {
			t.Errorf("their link: %v", err)
		}
		if _, _, err := at.Invite(id); !errors.Is(err, ErrNobody) {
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

func TestSigningOutEndsOneBrowser(t *testing.T) {
	p := open(t, t.TempDir(), "")
	one, id := letIn(t, p, "Grace")
	code, _, _ := p.Invite(id)
	two, _, _ := p.ComeIn(code, "")
	here, _ := p.BySession(one)
	there, _ := p.BySession(two)
	if err := p.SignOut(here.Session); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.BySession(one); ok || here.Over.Err() == nil || there.Over.Err() != nil {
		t.Errorf("here %v %v, there %v", ok, here.Over.Err(), there.Over.Err())
	}
}

func signIn(subject string) SignIn {
	return SignIn{Issuer: "https://id.example.org", Subject: subject, Name: "Person " + subject, Mail: subject + "@example.org", MailIsTheirs: true}
}

func TestWhoTheFirstPersonIsAtACompany(t *testing.T) {
	come := func(t *testing.T, p *People, is SignIn) string {
		t.Helper()
		v, err := p.BySignIn(is)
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
			if come(t, p, signIn("ada")) != first || p.Found(first) || p.NamesFirst() {
				t.Error("not the one who is named, or they are told")
			}
		})
	}
	t.Run("a name that comes too late", func(t *testing.T) {
		dir := t.TempDir()
		ada := come(t, open(t, dir, ""), signIn("ada"))
		p := open(t, dir, "grace")
		if come(t, p, signIn("grace")) == ada || p.First() != ada || !p.NamesFirst() {
			t.Error("the first person changed")
		}
	})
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
		if _, err := p.BySignIn(signIn("grace")); !errors.Is(err, ErrOut) {
			t.Error(err)
		}
		if err := p.LetBack(grace); err != nil || come(t, p, signIn("grace")) != grace {
			t.Error("not back", err)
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
			v, _ := p.BySignIn(signIn("p" + string(rune('a'+i))))
			ids[i] = v.Person
		})
	}
	all.Wait()
	n := 0
	for i, id := range ids {
		if id == p.First() {
			n++
			if v, err := open(t, dir, "").BySignIn(signIn("p" + string(rune('a'+i)))); err != nil || v.Person != id {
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
	code, _, _ := p.Invite("")
	if err := os.Mkdir(filepath.Join(dir, file+".tmp"), 0o700); err != nil { // the file cannot be written
		t.Fatal(err)
	}
	if _, _, err := p.ComeIn(code, "Grace"); err == nil || len(p.List()) != 1 {
		t.Error("somebody came in", err)
	}
	if v, err := p.BySignIn(signIn("ada")); err == nil {
		t.Error("somebody is the first person only until the restart", v)
	}
	if err := p.Own(Phone, "a", p.First()); err == nil {
		t.Error("a phone has an owner only until the restart")
	}
	if err := os.Remove(filepath.Join(dir, file+".tmp")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.ComeIn(code, "Grace"); err != nil {
		t.Error("the link was used up by the attempt that failed:", err)
	}
}

func TestNobodyIsTakenForSomebodyElse(t *testing.T) {
	p := open(t, t.TempDir(), "")
	if err := p.Rename("", "Ada"); err != nil {
		t.Fatal(err)
	}
	code, _, _ := p.Invite("")
	for _, name := range []string{"Ada", "ada", " A\u200bda"} {
		if _, _, err := p.ComeIn(code, name); !errors.Is(err, ErrName) {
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
	a, _ := c.BySignIn(one)
	b, _ := c.BySignIn(two)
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
