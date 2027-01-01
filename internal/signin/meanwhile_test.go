package signin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/auth/signintest"
)

// In one tab the first person takes the service away, and in another one they have just changed who may come in. Whatever comes first, it
// is away afterwards, and it does not come back with the next start.
func TestTakenAwayWhileTheDoorChanges(t *testing.T) {
	p := begin(t)
	p.there.Set(func(s *signintest.Service) { s.Public = true })
	address, carries, err := p.k.Tries(t.Context(), p.service(), "")
	p.must(err)
	if how, _ := p.k.Returns(t.Context(), carries, p.back(address, "u-grace")); how != Tried {
		t.Fatal(how)
	}
	is, _ := p.k.Trial()
	_, err = p.k.Uses(is.ID, false)
	p.must(err)
	s, _ := p.k.Now()
	for n := range 200 {
		p.must(p.k.writes(&s))
		p.k.mu.Lock()
		p.k.service = &s
		p.k.mu.Unlock()
		var both sync.WaitGroup
		both.Go(func() { _ = p.k.Opens(p.stands(), true) })
		both.Go(func() {
			err := p.k.Ends(p.stands())
			if errors.Is(err, ErrChanged) { // the door was first: the page looks once more
				err = p.k.Ends(p.stands())
			}
			if err != nil {
				t.Error(err)
			}
		})
		both.Wait()
		if _, err := os.Stat(filepath.Join(p.dir, file)); err == nil {
			t.Fatalf("taken away, and it is still written down, the %d. time", n+1)
		}
		if _, connected := p.k.Now(); connected {
			t.Fatalf("taken away, and it is in use, the %d. time", n+1)
		}
	}
}

// The service names another address for its tokens than the one for which the secret was typed. Neither the secret nor what a session is
// renewed with goes there.
func TestTheSecretStaysWithTheAddress(t *testing.T) {
	p := begin(t)
	p.connects(true)
	_, token, _ := p.signsIn("u-ada")
	var heard atomic.Int32
	another := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		heard.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(another.Close)
	p.there.Set(func(s *signintest.Service) { s.Gives = another.URL + "/token" })
	p.k.Close()
	p.starts()

	address, carries, err := p.k.Begin(t.Context())
	p.must(err)
	if how, waits := p.k.Returns(t.Context(), carries, p.back(address, "u-ada")); how == Came || waits != "" {
		t.Errorf("somebody came: %q", how)
	}
	p.k.now = func() time.Time { return time.Now().Add(auth.RenewAtLatest + time.Second) }
	_ = p.k.GoesOn(token)
	if n := heard.Load(); n != 0 {
		t.Errorf("the other address was asked %d times", n)
	}
}

// What a browser was asked for one thing does not count for another one: a try gives no session, and a sign-in tries nothing.
func TestOneThingIsNotAnother(t *testing.T) {
	p := begin(t)
	p.connects(true)
	address, carries, err := p.k.Tries(t.Context(), p.service(), signintest.Secret)
	p.must(err)
	how, waits := p.k.Returns(t.Context(), carries, p.back(address, "u-ada"))
	if waits != "" || len(p.people.List()) != 1 {
		t.Errorf("a try has let somebody in: %q %q", how, waits)
	}
	before, _ := p.k.Trial()
	begins := func() (carries string, q url.Values) {
		address, carries, err := p.k.Begin(t.Context())
		p.must(err)
		return carries, p.back(address, "u-ada")
	}
	carries, q := begins()
	p.k.Returns(t.Context(), carries, q)
	if now, _ := p.k.Trial(); now.ID != before.ID || now.Name != before.Name {
		t.Errorf("a sign-in has changed the try: %+v", now)
	}

	// The same code twice.
	carries, q = begins()
	if how, _ := p.k.Returns(t.Context(), carries, q); how != Came {
		t.Fatal(how)
	}
	if how, waits := p.k.Returns(t.Context(), carries, q); how == Came || waits != "" {
		t.Errorf("the same code again: %q", how)
	}

	// Another service has sent the browser.
	carries, q = begins()
	q["iss"] = []string{"https://another.example"}
	if how, waits := p.k.Returns(t.Context(), carries, q); how == Came || waits != "" {
		t.Errorf("of another service: %q", how)
	}
}

// Somebody who was taken out between going to the service and coming back does not come in, and joins nothing.
func TestTakenOutOnTheWay(t *testing.T) {
	p := begin(t)
	p.connects(true)
	_, token, ada := p.signsIn("u-ada")
	address, carries, err := p.k.Begin(t.Context())
	p.must(err)
	joins, carriesJoin, err := p.k.Joins(t.Context(), ada)
	p.must(err)
	comes, joined := p.back(address, "u-ada"), p.back(joins, "u-ada")
	again, carriesAgain, err := p.k.Begin(t.Context())
	p.must(err)
	_, waits := p.k.Returns(t.Context(), carriesAgain, p.back(again, "u-ada"))
	p.must(p.people.TakeOut(ada))
	if token, _, err := p.k.Takes(waits, ""); err == nil {
		t.Errorf("what waited for the page is a session: %v", token != "")
	}
	for what, one := range map[string]struct {
		carries string
		q       url.Values
	}{"comes": {carries, comes}, "joins": {carriesJoin, joined}} {
		if how, waits := p.k.Returns(t.Context(), one.carries, one.q); waits != "" {
			t.Errorf("%s: %q", what, how)
		}
	}
	if _, in := p.people.BySession(token); in {
		t.Error("the session from before counts")
	}
}
