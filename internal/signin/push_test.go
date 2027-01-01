package signin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/auth/signintest"
	"github.com/agenity-org/agenity/internal/scim"
)

func (p *place) usesAgain(s Service, anybody bool) {
	p.t.Helper()
	address, carries, err := p.k.Tries(p.t.Context(), s, signintest.Secret)
	p.must(err)
	if how, _ := p.k.Returns(p.t.Context(), carries, p.back(address, "u-grace")); how != Tried {
		p.t.Fatal(how)
	}
	is, _ := p.k.Trial()
	_, err = p.k.Uses(is.ID, anybody)
	p.must(err)
}

func (p *place) pushing() Service {
	s := p.service()
	s.Ways = Ways{Push: true, ID: "oid"}
	return s
}

// stands is how the service stands now, as a page has just shown it.
func (p *place) stands() string {
	now, _ := p.k.Now()
	return now.Stands()
}

// sends is one user of the service, sent with a key.
func (p *place) sends(key, id string) error {
	return p.k.Sends(key, func(_ Service, brings func() error) {
		p.must(brings())
		_, err := p.people.Sends("", scim.User{External: id, UserName: id})
		p.must(err)
	})
}

func TestTheKeyOfAService(t *testing.T) {
	p := begin(t)
	if _, err := p.k.Pushes(p.stands()); !errors.Is(err, ErrNone) {
		t.Errorf("nothing is connected: %v", err)
	}
	p.connects(true)
	if _, err := p.k.Pushes(p.stands()); !errors.Is(err, ErrNoPush) {
		t.Errorf("one that does not send its users: %v", err)
	}
	if p.k.Knows("") || p.k.Sends("", nil) != ErrKey {
		t.Error("no key is a key")
	}
	p.usesAgain(p.pushing(), true)
	key, err := p.k.Pushes(p.stands())
	p.must(err)
	b, err := os.ReadFile(filepath.Join(p.dir, file))
	p.must(err)
	if strings.Contains(string(b), key) {
		t.Error("the key stands in the file")
	}
	p.must(p.sends(key, "u-ada"))
	if now, _ := p.k.Now(); now.Push == nil || !now.Push.Brings || now.Push.Heard.IsZero() || now.Door() {
		t.Errorf("after the first one: %+v", now.Push)
	}

	p.starts() // it is the same after a restart
	if !p.k.Knows(key) || p.k.Knows(key[:len(key)-1]) || len(p.people.AllSent()) != 1 {
		t.Error("after a restart")
	}
	p.usesAgain(p.pushing(), true) // and when the same service is set up anew
	other, err := p.k.Pushes(p.stands())
	p.must(err)
	if now, _ := p.k.Now(); p.k.Knows(key) || !p.k.Knows(other) || !now.Push.Brings {
		t.Error("a new key, and the old one counts")
	}

	quiet := 0
	p.k.o.Quiet = func() error { quiet++; return nil }
	p.must(p.k.PushesNoMore(p.stands()))
	if now, _ := p.k.Now(); p.k.Knows(other) || p.k.Knows("") || p.sends(other, "u-eve") != ErrKey || quiet != 1 || now.Door() {
		t.Errorf("it is taken away, and %d heard of it: %+v", quiet, now)
	}
	p.must(p.k.Opens(p.stands(), true))
	_, err = p.k.Pushes(p.stands())
	p.must(err)
	p.must(p.k.PushesNoMore(p.stands())) // it has sent nobody with this one
	if now, _ := p.k.Now(); !now.Door() || quiet != 2 {
		t.Errorf("the door was open, and is shut: %+v, %d", now, quiet)
	}
	_, err = p.k.Pushes(p.stands())
	p.must(err)
	p.usesAgain(p.service(), true) // without the push
	if now, _ := p.k.Now(); now.Push != nil || quiet != 3 {
		t.Errorf("it does not send them any more: %+v, %d", now.Push, quiet)
	}
}

// Nothing that a service sends counts once its key is taken away, also what was on its way.
func TestNothingIsSentAfterTheKeyIsGone(t *testing.T) {
	p := begin(t)
	p.usesAgain(p.pushing(), true)
	key, err := p.k.Pushes(p.stands())
	p.must(err)
	inside, goes, ended := make(chan struct{}), make(chan struct{}), make(chan error, 2)
	go func() {
		ended <- p.k.Sends(key, func(Service, func() error) { close(inside); <-goes })
	}()
	<-inside
	after := make(chan struct{})
	go func() {
		ended <- p.k.PushesNoMore(p.stands())
		close(after)
	}()
	select {
	case <-after:
		t.Error("it is taken away while one call is at work")
	case <-time.After(50 * time.Millisecond):
	}
	close(goes)
	p.must(<-ended)
	p.must(<-ended)
	if err := p.sends(key, "u-ada"); err != ErrKey {
		t.Errorf("%v", err)
	}
}

// Somebody signs in with one ID and is sent with another one: the file says where a sign-in names it.
func TestTheIDUnderWhichSomebodyIsSent(t *testing.T) {
	p := begin(t)
	p.there.Has(signintest.User{ID: "pairwise-1", Name: "Eve", Also: map[string]any{"oid": "u-eve"}})
	p.usesAgain(p.pushing(), false)
	key, err := p.k.Pushes(p.stands())
	p.must(err)
	p.must(p.sends(key, "u-eve"))
	if how, _, person := p.signsIn("pairwise-1"); how != Came || person != p.people.AllSent()[0].ID {
		t.Errorf("%s as %s", how, person)
	}
}
