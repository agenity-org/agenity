package people

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const at = "https://service.example"

func there(subject string) SignIn {
	return SignIn{Issuer: at, Subject: subject, Name: "Person " + subject, Mail: subject + "@example.org", MailIsTheirs: true, Made: time.Now()}
}

func serviced(t *testing.T, dir string) *People {
	t.Helper()
	p := open(t, dir, "")
	if err := p.Uses(at); err != nil {
		t.Fatal(err)
	}
	return p
}

func goes(subject, key string, lasts time.Duration) Goes {
	return Goes{Issuer: at, Subject: subject, Key: key, Until: time.Now().Add(lasts), Asked: time.Now()}
}

func comes(t *testing.T, p *People, is SignIn, key string) (token, id string) {
	t.Helper()
	id, err := p.Comes(is, Door{Anybody: true})
	if err == nil {
		token, err = p.Begins(id, "", goes(is.Subject, key, 5*time.Minute))
	}
	if err != nil {
		t.Fatal(err)
	}
	return token, id
}

func TestWhoComesInByTheService(t *testing.T) {
	p := open(t, t.TempDir(), "")
	if _, err := p.Comes(there("ada"), Door{Anybody: true}); !errors.Is(err, ErrNobody) {
		t.Errorf("no service is connected: %v", err)
	}
	if err := p.Uses(at); err != nil {
		t.Fatal(err)
	}
	for what, is := range map[string]SignIn{"of another service": {Issuer: "https://another.example", Subject: "ada"}, "without a name there": {Issuer: at}, "of none": {Subject: "ada"}} {
		if _, err := p.Comes(is, Door{Anybody: true}); !errors.Is(err, ErrNobody) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, err := p.Comes(there("ada"), Door{}); !errors.Is(err, ErrUnknown) || len(p.List()) != 1 {
		t.Errorf("nobody has added them: %v, %v", err, p.List())
	}
	id, err := p.Comes(there("ada"), Door{Anybody: true})
	if err != nil || id == p.First() || p.NameOf(id) != "Person ada" {
		t.Fatalf("somebody new: %q %v", id, err)
	}
	if first, _ := p.Get(""); first.Subject != "" {
		t.Error("whoever comes first has become the first person")
	}
	// The name there decides, whatever they are called now.
	is := there("ada")
	is.Name, is.Mail, is.MailIsTheirs = "Ada King", "king@example.org", false
	if again, err := p.Comes(is, Door{}); err != nil || again != id || p.NameOf(id) != "Ada King" {
		t.Errorf("the same: %q %v %q", again, err, p.NameOf(id))
	}
	if err := p.TakeOut(id); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Comes(is, Door{Anybody: true}); !errors.Is(err, ErrOut) {
		t.Errorf("taken out: %v", err)
	}
	if _, err := p.Begins(id, "", goes("ada", "", time.Hour)); !errors.Is(err, ErrOut) {
		t.Errorf("a session for somebody who is out: %v", err)
	}
	if err := p.Says(id, is); !errors.Is(err, ErrOut) {
		t.Errorf("their sign-in goes on: %v", err)
	}
}

func TestAnAddressJoinsOnlyWhomSomebodyHasPrepared(t *testing.T) {
	dir := t.TempDir()
	p := serviced(t, dir)
	one, err := p.Prepare("Ada", "Ada@example.org")
	if err != nil {
		t.Fatal(err)
	}
	code, _, err := p.Invite(one.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	is := there("ada")
	is.MailIsTheirs = false
	if _, err := p.Comes(is, Door{}); !errors.Is(err, ErrUnknown) || !p.Awaits(one.ID) {
		t.Errorf("the service does not say that it has checked the address: %v", err)
	}
	other, err := p.Comes(is, Door{Anybody: true})
	if err != nil || other == one.ID {
		t.Errorf("they are somebody new: %q %v", other, err)
	}
	is = there("ada2")
	is.Mail = "ada@example.org"
	if got, err := p.Comes(is, Door{}); err != nil || got != one.ID || p.Awaits(one.ID) || !p.IsHere(one.ID) {
		t.Errorf("whom it was prepared for: %q %v", got, err)
	}
	if _, _, err := p.ComeIn(code, "", ""); !errors.Is(err, ErrLink) {
		t.Errorf("whoever has the link of before comes in as them: %v", err)
	}
	// Somebody who is here by a link has written the address themselves, or nobody has checked it.
	_, ben := letIn(t, p, "Ben")
	mail := "ben@example.org"
	if err := p.Describe(ben, nil, &mail); err != nil {
		t.Fatal(err)
	}
	if got, err := p.Comes(there("ben"), Door{Anybody: true}); err != nil || got == ben {
		t.Errorf("an address alone makes somebody another one: %q %v", got, err)
	}
	if got, _ := open(t, dir, "").Get(one.ID); got.Subject != "ada2" {
		t.Errorf("after a restart: %+v", got)
	}
}

// An address that somebody types is checked by nobody, also where the one before it was. It means nobody else.
func TestATypedAddressIsNotChecked(t *testing.T) {
	p := serviced(t, t.TempDir())
	_, ada := comes(t, p, there("ada"), "k1")
	if err := p.Uses(""); err != nil {
		t.Fatal(err)
	}
	name, same, typed := "Ada", "ada@example.org", "boss@example.org"
	if err := p.Describe(ada, &name, &same); err != nil {
		t.Fatal(err)
	}
	if one, _ := p.Get(ada); !one.MailChecked {
		t.Errorf("it is the same address, and the service has checked it: %+v", one)
	}
	if err := p.Describe(ada, nil, &typed); err != nil {
		t.Fatal(err)
	}
	if one, _ := p.Get(ada); one.MailChecked || !one.MailAt.IsZero() {
		t.Errorf("a typed address counts as checked: %+v", one)
	}
	if one, known := p.ByAddress(typed); known {
		t.Errorf("by the address of somebody else one finds %s", one.ID)
	}
	if err := p.Uses(at); err != nil {
		t.Fatal(err)
	}
	if is := sends(t, p, "", asSent("boss")); is.Person.ID == ada {
		t.Error("the service sends the boss, and she is taken for them")
	}
}

// Whoever is out here does not come in as somebody new: not by the next service, and not with another ID at the same one.
func TestWhoIsOutHereIsNotSomebodyNew(t *testing.T) {
	const other = "https://another.example"
	for what, one := range map[string]struct {
		out    func(p *People, id string) error
		issuer string
		sent   bool
	}{
		"another service":               {(*People).TakeOut, other, false},
		"another service sends them":    {(*People).TakeOut, other, true},
		"another ID at the service":     {(*People).TakeOut, at, false},
		"blocked, with another service": {func(p *People, id string) error { return p.Block(id, time.Time{}) }, other, false},
	} {
		t.Run(what, func(t *testing.T) {
			p := serviced(t, t.TempDir())
			_, ada := comes(t, p, there("ada"), "k1")
			if err := one.out(p, ada); err != nil {
				t.Fatal(err)
			}
			if err := p.Uses(one.issuer); err != nil {
				t.Fatal(err)
			}
			if one.sent {
				sends(t, p, "", asSent("ada"))
			}
			anew := there("ada")
			anew.Issuer, anew.Subject = one.issuer, "4711"
			if who, err := p.Comes(anew, Door{Anybody: true}); !errors.Is(err, ErrOut) || errors.As(err, new(*off)) {
				t.Errorf("she is %q, %v", who, err)
			}
			typed := anew
			typed.MailIsTheirs = false
			if who, err := p.Comes(typed, Door{Anybody: true}); err != nil || who == ada {
				t.Errorf("somebody of whom the service says no checked address is somebody else: %q %v", who, err)
			}
		})
	}
}

// The person who runs it lets them in: as who they were, or by adding them again.
func TestWhoIsOutHereIsLetInAgain(t *testing.T) {
	for what, lets := range map[string]func(p *People, id string) error{
		"let in":      (*People).LetBack,
		"added again": func(p *People, _ string) error { _, err := p.Prepare("Ada", "ada@example.org"); return err },
	} {
		p := serviced(t, t.TempDir())
		_, ada := comes(t, p, there("ada"), "k1")
		if err := p.TakeOut(ada); err != nil {
			t.Fatal(err)
		}
		if err := lets(p, ada); err != nil {
			t.Fatal(err)
		}
		anew := there("ada")
		anew.Subject = "4711"
		if _, err := p.Comes(anew, Door{Anybody: true}); err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
}

func TestASessionOfTheServiceCountsAsLongAsItSays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		p := serviced(t, dir)
		var gone []string
		p.Forgets(func(key string) { gone = append(gone, key) })
		token, id := comes(t, p, there("ada"), "key-1")
		v, ok := p.BySession(token)
		if !ok || v.Person != id || v.Session == "" {
			t.Fatalf("%+v %v", v, ok)
		}
		time.Sleep(4 * time.Minute)
		if !p.GoesOn(v.Session, time.Now().Add(5*time.Minute)) {
			t.Error("it goes on, and nobody knows it")
		}
		time.Sleep(4 * time.Minute)
		if _, ok := p.BySession(token); !ok || v.Over.Err() != nil {
			t.Error("the service said that it goes on")
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if _, ok := p.BySession(token); ok || v.Over.Err() == nil {
			t.Errorf("the time is over: %v, and what is open: %v", ok, v.Over.Err())
		}
		// It can be asked again: then it goes on, and until then it lets nobody in, also after a restart.
		for _, p := range []*People{p, open(t, dir, "")} {
			if s, is := p.Serviced(token); !is || s.Key != "key-1" || s.Subject != "ada" || s.Person != id {
				t.Errorf("%+v %v", s, is)
			}
			if _, ok := p.BySession(token); ok {
				t.Error("it counts again")
			}
		}
		p.GoesOn(v.Session, time.Now().Add(time.Minute))
		if again, ok := p.BySession(token); !ok || again.Over.Err() != nil {
			t.Error("after the service was asked again")
		}
		if err := p.SignOut(v.Session); err != nil || !slices.Equal(gone, []string{"key-1"}) || p.GoesOn(v.Session, time.Now().Add(time.Hour)) {
			t.Errorf("signed out: %v, forgotten: %v", err, gone)
		}
		// With nothing to ask with it is over when it is over.
		token, _ = comes(t, p, there("ada"), "")
		v, _ = p.BySession(token)
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if _, is := p.Serviced(token); is || v.Over.Err() == nil {
			t.Error("a session that cannot go on is still there")
		}
	})
}

func TestAVersionBeforeLetsNobodyInWithASessionOfTheService(t *testing.T) {
	dir := t.TempDir()
	p := serviced(t, dir)
	link, _ := letIn(t, p, "Ben")
	token, _ := comes(t, p, there("ada"), "key-1")
	b, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		t.Fatal(err)
	}
	links, service, both := strings.Cut(string(b), `"serviced"`)
	if !both || !strings.Contains(links, sumOf(link)) || strings.Contains(links, sumOf(token)) || !strings.Contains(service, sumOf(token)) {
		t.Errorf("the file: %s", b)
	}
	if strings.Contains(string(b), token) {
		t.Error("the file has what lets somebody in")
	}
	// Another service, or none, lets nobody in who came by this one. The links go on.
	var gone []string
	p.Forgets(func(key string) { gone = append(gone, key) })
	v, _ := p.BySession(token)
	if err := p.Uses("https://another.example"); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.BySession(token); ok || v.Over.Err() == nil || !slices.Equal(gone, []string{"key-1"}) {
		t.Errorf("another service is connected, and they are in: %v, %v", ok, gone)
	}
	if _, ok := p.BySession(link); !ok {
		t.Error("whoever came by a link is out")
	}
}

func TestSomebodySaysThatTheyAreTheSame(t *testing.T) {
	p := serviced(t, t.TempDir())
	var heard []Change
	p.Hears(func(c Change) { heard = append(heard, c) })
	link, ben := letIn(t, p, "Ben")
	if err := p.Own(Subscription, "a", ben); err != nil {
		t.Fatal(err)
	}
	if err := p.Joins(ben, there("ben")); err != nil || p.NameOf(ben) != "Person ben" {
		t.Fatalf("%v, %q", err, p.NameOf(ben))
	}
	if _, ok := p.BySession(link); ok {
		t.Error("they come in by the service now, and a browser with a link of before goes on without it")
	}
	if _, _, err := p.Invite(ben, ""); !errors.Is(err, ErrService) {
		t.Errorf("a link for somebody whom the service signs in: %v", err)
	}
	name := "Another"
	if err := p.Describe(ben, &name, nil); !errors.Is(err, ErrCompany) {
		t.Errorf("another name for them: %v", err)
	}
	if err := p.Joins(ben, there("ben2")); !errors.Is(err, ErrOther) {
		t.Errorf("another one of the same service: %v", err)
	}

	// Somebody has signed in there first, and is here by a link too.
	token, twice := comes(t, p, there("eve"), "")
	v, _ := p.BySession(token)
	if err := p.Own(Subscription, "b", twice); err != nil {
		t.Fatal(err)
	}
	_, eve := letIn(t, p, "Eve")
	if err := p.Joins(eve, there("eve")); err != nil {
		t.Fatal(err)
	}
	if got := p.OwnerOf(Subscription, "b"); got != eve || p.WhoIs(twice, time.Time{}) != eve || v.Over.Err() == nil || len(heard) != 1 || heard[0].Was != twice || heard[0].Now != eve {
		t.Errorf("one person now: %q, %q, %+v", got, p.WhoIs(twice, time.Time{}), heard)
	}
	if got, err := p.Comes(there("eve"), Door{}); err != nil || got != eve {
		t.Errorf("they sign in there: %q %v", got, err)
	}

	// Whoever was taken out does not come back by the link of somebody else, or as somebody else.
	_, out := comes(t, p, there("out"), "")
	if err := p.TakeOut(out); err != nil {
		t.Fatal(err)
	}
	_, dan := letIn(t, p, "Dan")
	if err := p.Joins(dan, there("out")); !errors.Is(err, ErrOut) {
		t.Errorf("the sign-in of somebody who was taken out: %v", err)
	}
	if one, _ := p.Get(dan); one.Subject != "" {
		t.Errorf("%+v", one)
	}
}

func TestTheFirstPersonStaysTheFirst(t *testing.T) {
	p := serviced(t, t.TempDir())
	first := p.First()
	_, ada := comes(t, p, there("ada"), "")
	if err := p.Joins("", there("ada")); err != nil || p.First() != first || p.WhoIs(ada, time.Time{}) != "" {
		t.Fatalf("%v, first %q, ada is %q", err, p.First(), p.WhoIs(ada, time.Time{}))
	}
	if id, err := p.Comes(there("ada"), Door{}); err != nil || id != first {
		t.Errorf("they sign in: %q %v", id, err)
	}
	link, _, err := p.Invite(first, "")
	if err != nil {
		t.Fatalf("one more browser of theirs: %v", err)
	}
	if _, _, err := p.ComeIn(link, "", ""); err != nil {
		t.Error(err)
	}
	// Somebody here by a link shows that they are the first person: the first person is who stays.
	_, other := letIn(t, p, "Grace")
	if err := p.Joins(other, there("ada")); err != nil || p.First() != first || p.WhoIs(other, time.Time{}) != "" {
		t.Errorf("%v, first %q, the other is %q", err, p.First(), p.WhoIs(other, time.Time{}))
	}
	// They take another account there: the one of before is nobody's.
	token, _ := comes(t, p, there("ada"), "")
	if err := p.Joins("", there("ada2")); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.BySession(token); ok {
		t.Error("the account of before is still the first person")
	}
	if id, err := p.Comes(there("ada"), Door{Anybody: true}); err != nil || id == first {
		t.Errorf("who signs in with it is the first person: %q %v", id, err)
	}
}

func TestNobodyComesInWhoIsNotWrittenDown(t *testing.T) {
	dir := t.TempDir()
	p := serviced(t, dir)
	link, ben := letIn(t, p, "Ben")
	v, _ := p.BySession(link)
	if err := os.Mkdir(filepath.Join(dir, file+".tmp"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Comes(there("ada"), Door{Anybody: true}); err == nil || len(p.List()) != 2 {
		t.Errorf("%v, %d people", err, len(p.List()))
	}
	if err := p.Joins(ben, there("ben")); err == nil {
		t.Error("joined, and it is written nowhere")
	}
	if one, _ := p.Get(ben); one.Subject != "" {
		t.Errorf("%+v", one)
	}
	if _ = p.SignOut(v.Session); v.Over.Err() == nil {
		t.Error("what they have open cannot be ended any more")
	}
}
