package runtimehttp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/auth/signintest"
	"github.com/agenity-org/agenity/internal/signin"
	"github.com/agenity-org/agenity/mobile/core"
)

// hasAPhone is a real phone of whoever has this token, over its own line. It answers with the status, and with what stands there.
func (b *byService) hasAPhone(token, id string) (asks func() (int, string)) {
	b.t.Helper()
	if b.s.Phones == nil {
		b.s.Phones = phonesOf(b.t, aHub(b.t))
		go b.s.Phones.Serve(b.s.ForPhones())
	}
	b.letsIn(id) // before that nobody makes one
	var invited struct{ Link string }
	answer(b.t, b.s, token, "POST", "/api/v1/phones", "{}", 0, &invited)
	connection, err := core.Connect(invited.Link, "a phone")
	if err != nil {
		b.t.Fatal(err)
	}
	phone, err := core.Open(connection, quiet{})
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { phone.Close() })
	return func() (status int, says string) {
		b.t.Helper()
		eventually(b.t, "the phone hears something", func() bool {
			a, err := phone.Ask("GET", "/api/v1/phone", "")
			if err == nil {
				status, says = a.Status, a.Text()
			}
			return err == nil
		})
		return status, says
	}
}

// anotherService is one elsewhere, with people of its own. One of them is in a group that is called the same as one of the first service.
func (b *byService) anotherService() *signintest.Service {
	b.t.Helper()
	var other *signintest.Service
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { other.ServeHTTP(w, r) }))
	b.t.Cleanup(srv.Close)
	other = signintest.New(srv.URL)
	other.Has(signintest.User{ID: "x-grace", Name: "Grace", Mail: "grace@example.org"})
	other.Has(signintest.User{ID: "x-mallory", Name: "Mallory", Mail: "mallory@example.net", Groups: []string{"makers"}})
	return other
}

// connectsAs puts the service that is there now into use, by the first person who signs in there as who.
func (b *byService) connectsAs(who string) {
	b.t.Helper()
	w := b.browser()
	if signed := w.back(w.goes(firstToken, "/try", b.typed()), who); signed != signin.Tried {
		b.t.Fatal(signed)
	}
	w.asks(firstToken, "POST", signInAt+"/use", fmt.Sprintf(`{"trial":%q,"anybody":true}`, w.about(firstToken).Trial.ID), 200, nil)
}

// Whoever comes in by the service alone has no way in by a phone either, when the service is not there any more.
func TestAPhoneEndsWithTheService(t *testing.T) {
	for what, goes := range map[string]func(b *byService){
		"taken away": func(b *byService) { b.browser().says("DELETE", "", "", 200, nil) },
		"another one in use": func(b *byService) {
			b.there = b.anotherService()
			b.connectsAs("x-grace")
		},
	} {
		t.Run(what, func(t *testing.T) {
			b := withAService(t)
			b.connects(true)
			_, token, id := b.browser().signsIn("u-ada")
			asks := b.hasAPhone(token, id)
			if got, says := asks(); got != 200 {
				t.Fatalf("her phone has never worked: %d %s", got, says)
			}
			v, err := b.s.People.Visit(id) // what her phone has open
			if err != nil {
				t.Fatal(err)
			}
			goes(b)
			select {
			case <-v.Over.Done():
			default:
				t.Error("what her phone has open goes on")
			}
			if got, says := asks(); got != 403 || !strings.Contains(says, "not connected here any more") {
				t.Errorf("her phone is answered with %d %s", got, says)
			}
			if until, ends := b.s.phonesUntil(id); !ends || !until.IsZero() {
				t.Errorf("it would still ring, until %v", until)
			}
			// The same service again, and the same phone goes on.
			if what == "taken away" {
				b.connects(true)
				b.browser().signsIn("u-ada")
				if got, says := asks(); got != 200 {
					t.Errorf("after she has signed in again: %d %s", got, says)
				}
			}
		})
	}
}

// When the service cannot be opened at the start, nobody says who has left there, so a phone counts no longer than it does then.
func TestAPhoneWaitsWhenTheServiceCannotBeOpened(t *testing.T) {
	b := withAService(t)
	b.connects(true)
	b.s.PhoneLasts = 3 * time.Second
	_, token, id := b.browser().signsIn("u-ada")
	asks := b.hasAPhone(token, id)
	if got, says := asks(); got != 200 {
		t.Fatalf("her phone has never worked: %d %s", got, says)
	}
	b.s.SignIn = nil
	eventually(t, "her phone waits", func() bool { got, _ := asks(); return got == 403 })
}

// The service says no to somebody: with their browsers their phones are out too, also when another browser of theirs is closed. They wait
// for the next sign-in.
func TestAPhoneWaitsWhenTheServiceSaysNo(t *testing.T) {
	b := withAService(t)
	b.connects(true)
	b.there.Set(func(s *signintest.Service) { s.Lasts = 3 * time.Second })
	var about struct{ Asked, Phone int }
	answer(t, b.s, firstToken, "GET", "/api/v1/sign-in/about", "", 200, &about)
	if about.Asked != 15 || about.Phone != 72 {
		t.Errorf("the page says another time than the limits: %+v", about)
	}
	_, closed, _ := b.browser().signsIn("u-ada")
	_, token, id := b.browser().signsIn("u-ada")
	asks := b.hasAPhone(token, id)
	if got, says := asks(); got != 200 {
		t.Fatalf("before: %d %s", got, says)
	}
	visit, err := b.s.People.Visit(id)
	if err != nil {
		t.Fatal(err)
	}
	b.there.Loses("u-ada")
	eventually(t, "her session ends", func() bool {
		return answer(t, b.s, token, "GET", "/api/v1/people", "", 0, nil).Code == 401
	})
	eventually(t, "her phone waits", func() bool {
		got, says := asks()
		return got == 403 && strings.Contains(says, "has ended your last sign-in")
	})
	if visit.Over.Err() == nil {
		t.Error("what the phone has open goes on")
	}
	if got := answer(t, b.s, closed, "GET", "/api/v1/people", "", 0, nil).Code; got != 401 {
		t.Errorf("her other browser: %d", got)
	}
	b.there.Has(signintest.User{ID: "u-ada", Name: "Ada", Mail: "ada@example.org"})
	if signed, _, _ := b.browser().signsIn("u-ada"); signed != signin.Came {
		t.Fatal(signed)
	}
	if got, says := asks(); got != 200 {
		t.Errorf("after the next sign-in: %d %s", got, says)
	}
}

// Whoever was given a link since has a way in of their own, and their phone goes with that.
func TestAPhoneGoesOnWithALink(t *testing.T) {
	b := withAService(t)
	b.connects(true)
	_, token, id := b.browser().signsIn("u-ada")
	asks := b.hasAPhone(token, id)
	b.browser().says("DELETE", "", "", 200, nil)
	if got, _ := asks(); got != 403 {
		t.Fatalf("with no way in: %d", got)
	}
	code, _, err := b.s.People.Invite(id, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := asks(); got != 403 {
		t.Errorf("with a link that she has not taken: %d", got)
	}
	linked, _, err := b.s.People.ComeIn(code, "", "a browser")
	if err != nil {
		t.Fatal(err)
	}
	if got, says := asks(); got != 200 {
		t.Errorf("with a link: %d %s", got, says)
	}
	v, is := b.s.People.BySession(linked)
	if !is {
		t.Fatal("the link lets nobody in")
	}
	if err := b.s.People.SignOut(v.Session); err != nil {
		t.Fatal(err)
	}
	if got, _ := asks(); got != 403 {
		t.Errorf("after she has signed out of her own way in: %d", got)
	}
}
