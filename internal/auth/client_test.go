package auth_test

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/auth/signintest"
)

const back = "https://agenity.example/api/v1/sign-in/callback"

func service(t *testing.T) *signintest.Service {
	t.Helper()
	s := signintest.New("")
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	s.Set(func(s *signintest.Service) { s.URL = server.URL })
	s.Has(signintest.User{ID: "ada", Name: "Ada", Mail: "ada@example.org", Groups: []string{"design"}})
	s.Has(signintest.User{ID: "ben", Name: "Ben", Mail: "ben@example.org"})
	return s
}

// kept is something secret that is given for every address.
func kept(what string) auth.Kept {
	return func(string) (string, error) { return what, nil }
}

func client(t *testing.T, s *signintest.Service, change func(*auth.Registration)) *auth.Client {
	t.Helper()
	as := auth.Registration{Issuer: s.URL, Client: signintest.Client, Secret: kept(signintest.Secret), Back: back}
	if change != nil {
		change(&as)
	}
	c, err := auth.NewClient(as)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// goes sends somebody there and returns what their browser brings back.
func goes(t *testing.T, s *signintest.Service, c *auth.Client, who string) (auth.Begun, url.Values) {
	t.Helper()
	address, one, err := c.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	return one, url.Values{"state": {u.Query().Get("state")}, "code": {s.Code(who, u.Query())}}
}

func TestSomebodySignsInAtTheService(t *testing.T) {
	s := service(t)
	c := client(t, s, func(as *auth.Registration) {
		as.Scopes, as.With = []string{"offline_access"}, map[string]string{"access_type": "offline"}
	})
	address, one, err := c.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(address)
	q := u.Query()
	for name, want := range map[string]string{"response_type": "code", "client_id": signintest.Client, "redirect_uri": back, "scope": "openid profile email offline_access",
		"state": one.State, "nonce": one.Nonce, "code_challenge_method": "S256", "access_type": "offline"} {
		if q.Get(name) != want {
			t.Errorf("%s is %q, not %q", name, q.Get(name), want)
		}
	}
	if strings.Contains(address, one.Verifier) || strings.Contains(address, signintest.Secret) || q.Get("code_challenge") == "" {
		t.Error("the address says something that only Agenity knows, or has no challenge")
	}
	_, again, _ := c.Begin(t.Context())
	if again.State == one.State || again.Nonce == one.Nonce || again.Verifier == one.Verifier || len(one.State) < 43 {
		t.Error("two sign-ins have something in common")
	}
	for what, change := range map[string]func(*signintest.Service){
		"with a secret": func(*signintest.Service) {}, "without one": func(s *signintest.Service) { s.Public = true },
	} {
		s.Set(change)
		c := client(t, s, func(as *auth.Registration) {
			if s.Public {
				as.Secret = nil
			}
		})
		one, brought := goes(t, s, c, "ada")
		is, err := c.Finish(t.Context(), one, brought)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if is.Who.Subject != "ada" || is.Who.Issuer != s.URL || is.Who.Extra["mail_is_theirs"] == "" || len(is.Who.Groups) != 1 || is.Refresh == "" || !is.Until.Equal(is.Who.Expiry) {
			t.Errorf("%s: %+v", what, is)
		}
		if _, err := c.Finish(t.Context(), one, brought); !errors.Is(err, auth.ErrRefused) {
			t.Errorf("%s: a code is good twice: %v", what, err)
		}
	}
}

func TestWhatAnotherBrowserBringsIsNoSignIn(t *testing.T) {
	s := service(t)
	c := client(t, s, nil)
	mine, brought := goes(t, s, c, "ada")
	theirs, others := goes(t, s, c, "ben")
	asked := func() (n int) { s.Set(func(s *signintest.Service) { n = s.Asked["authorization_code"] }); return n }
	with := func(name, value string) url.Values {
		v := url.Values{"state": brought["state"], "code": brought["code"]}
		v.Set(name, value)
		return v
	}
	for what, c2 := range map[string]struct {
		one  auth.Begun
		back url.Values
	}{
		"the whole way back of somebody else": {mine, others},
		"no state":                            {mine, with("state", "")},
		"nothing that began":                  {auth.Begun{}, brought},
		"nothing that began, and no state":    {auth.Begun{}, with("state", "")},
		"another service has sent it":         {mine, with("iss", "https://another.example")},
	} {
		if _, err := c.Finish(t.Context(), c2.one, c2.back); !errors.Is(err, auth.ErrNotBegun) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if n := asked(); n != 0 {
		t.Errorf("the service was asked %d times about what did not begin here", n)
	}
	// The code of somebody else, put into the way back of this browser: the service knows by the verifier, and if it does not, the nonce says it.
	if _, err := c.Finish(t.Context(), mine, with("code", others.Get("code"))); !errors.Is(err, auth.ErrRefused) {
		t.Errorf("the code of another browser: %v", err)
	}
	_ = theirs
	// Said no, or nothing.
	for _, v := range []url.Values{with("error", "access_denied"), with("code", "")} {
		if _, err := c.Finish(t.Context(), mine, v); !errors.Is(err, auth.ErrRefused) {
			t.Errorf("%v: %v", v, err)
		}
	}
	// What a browser brings as an error is no text of ours.
	if _, err := c.Finish(t.Context(), mine, with("error", "Call 555 now")); err == nil || strings.Contains(err.Error(), "555") {
		t.Errorf("the error says what somebody has written into the address: %v", err)
	}
}

func TestATokenForSomebodyElseSignsNobodyIn(t *testing.T) {
	for what, changes := range map[string]map[string]any{
		"another issuer":      {"iss": "https://another.example"},
		"another client":      {"aud": "another"},
		"asked by another":    {"azp": "another"},
		"another sign-in":     {"nonce": "another"},
		"no sign-in":          {"nonce": nil},
		"an empty sign-in":    {"nonce": ""},
		"over":                {"exp": time.Now().Add(-time.Hour).Unix()},
		"about nobody":        {"sub": nil},
		"not made for people": {"typ": "Bearer"},
	} {
		s := service(t)
		s.Set(func(s *signintest.Service) { s.Changes = changes })
		c := client(t, s, nil)
		one, brought := goes(t, s, c, "ada")
		if is, err := c.Finish(t.Context(), one, brought); !errors.Is(err, auth.ErrInvalidToken) || is != nil {
			t.Errorf("%s: %+v, %v", what, is, err)
		}
	}
}

func TestASignInGoesOnAsLongAsTheServiceSaysSo(t *testing.T) {
	s := service(t)
	c := client(t, s, nil)
	in := func() *auth.Signed {
		t.Helper()
		one, brought := goes(t, s, c, "ada")
		is, err := c.Finish(t.Context(), one, brought)
		if err != nil {
			t.Fatal(err)
		}
		return is
	}
	is := in()
	s.Has(signintest.User{ID: "ada", Name: "Ada", Groups: []string{"design", "leads"}})
	next, err := c.Renew(t.Context(), kept(is.Refresh), s.URL, "ada")
	if err != nil || len(next.Who.Groups) != 2 || next.Refresh == "" || next.Refresh == is.Refresh {
		t.Fatalf("renewed: %+v, %v", next, err)
	}
	// Without an ID token it goes on too, and what is known of them stays.
	s.Set(func(s *signintest.Service) { s.NoIDToken, s.Lasts = true, time.Hour })
	next, err = c.Renew(t.Context(), kept(next.Refresh), s.URL, "ada")
	if err != nil || next.Who != nil || time.Until(next.Until) > auth.RenewAtLatest || time.Until(next.Until) < time.Minute {
		t.Fatalf("renewed without a token: %+v, %v", next, err)
	}
	s.Set(func(s *signintest.Service) { s.NoIDToken, s.Lasts = false, 0 })

	// Away is not no.
	s.Set(func(s *signintest.Service) { s.Away = true })
	if _, err := c.Renew(t.Context(), kept(next.Refresh), s.URL, "ada"); !errors.Is(err, auth.ErrIssuerAway) || errors.Is(err, auth.ErrRefused) {
		t.Errorf("away: %v", err)
	}
	s.Set(func(s *signintest.Service) { s.Away = false })

	for what, try := range map[string]func() (*auth.Signed, error){
		"nothing to renew with": func() (*auth.Signed, error) { return c.Renew(t.Context(), nil, s.URL, "ada") },
		"nothing kept":          func() (*auth.Signed, error) { return c.Renew(t.Context(), kept(""), s.URL, "ada") },
		"not for this address": func() (*auth.Signed, error) {
			return c.Renew(t.Context(), func(string) (string, error) { return "", errors.New("it goes elsewhere") }, s.URL, "ada")
		},
		"of another service": func() (*auth.Signed, error) {
			return c.Renew(t.Context(), kept(in().Refresh), "https://another.example", "ada")
		},
		"somebody else":     func() (*auth.Signed, error) { return c.Renew(t.Context(), kept(in().Refresh), s.URL, "ben") },
		"one that was used": func() (*auth.Signed, error) { return c.Renew(t.Context(), kept(is.Refresh), s.URL, "ada") },
	} {
		if is, err := try(); !errors.Is(err, auth.ErrRefused) || is != nil {
			t.Errorf("%s: %+v, %v", what, is, err)
		}
	}
	// It has renewed, and then its keys cannot be had: nobody can be checked, and the next question needs the new token.
	is = in()
	s.Set(func(s *signintest.Service) { s.NoKeys = true })
	next, err = client(t, s, nil).Renew(t.Context(), kept(is.Refresh), s.URL, "ada")
	if !errors.Is(err, auth.ErrIssuerAway) || next == nil || next.Who != nil || next.Refresh == "" || next.Refresh == is.Refresh {
		t.Fatalf("without keys: %+v, %v", next, err)
	}
	s.Set(func(s *signintest.Service) { s.NoKeys = false })
	if _, err = c.Renew(t.Context(), kept(next.Refresh), s.URL, "ada"); err != nil {
		t.Errorf("after that: %v", err)
	}
	// What it says at a renewal is checked as at the sign-in.
	is = in()
	s.Set(func(s *signintest.Service) { s.Changes = map[string]any{"aud": "another"} })
	if is, err := c.Renew(t.Context(), kept(is.Refresh), s.URL, "ada"); !errors.Is(err, auth.ErrInvalidToken) || is != nil {
		t.Errorf("a token for another client at a renewal: %+v, %v", is, err)
	}
	s.Set(func(s *signintest.Service) { s.Changes = nil })
	is = in()
	s.Loses("ada")
	if is, err := c.Renew(t.Context(), kept(is.Refresh), s.URL, "ada"); !errors.Is(err, auth.ErrRefused) || is != nil {
		t.Errorf("gone there: %+v, %v", is, err)
	}
}

func TestAServiceThatSaysNothingGood(t *testing.T) {
	s := service(t)
	for what, as := range map[string]auth.Registration{
		"no client":                  {Issuer: s.URL, Back: back},
		"no way back":                {Issuer: s.URL, Client: "a"},
		"plain http":                 {Issuer: "http://service.example", Client: "a", Back: back},
		"a way back in plain http":   {Issuer: s.URL, Client: "a", Back: "http://agenity.example/back"},
		"a file that says our state": {Issuer: s.URL, Client: "a", Back: back, With: map[string]string{"state": "mine"}},
		"a file that says where to":  {Issuer: s.URL, Client: "a", Back: back, With: map[string]string{"redirect_uri": "https://another.example"}},
	} {
		if _, err := auth.NewClient(as); err == nil {
			t.Errorf("%s: this is a client", what)
		}
	}
	// It calls itself something else: then whoever it speaks of is not of this service.
	s.Set(func(s *signintest.Service) { s.URL += "/" })
	c, err := auth.NewClient(auth.Registration{Issuer: strings.TrimSuffix(s.URL, "/"), Client: "a", Back: back})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Begin(t.Context()); !errors.Is(err, auth.ErrIssuerAway) || strings.Contains(err.Error(), "AGENITY_") {
		t.Errorf("another name: %v", err)
	}
}

func TestASecretOrACodeStandsInNoError(t *testing.T) {
	s := service(t)
	c := client(t, s, func(as *auth.Registration) { as.Secret = kept("a wrong one") })
	one, brought := goes(t, s, c, "ada")
	_, err := c.Finish(t.Context(), one, brought)
	if !errors.Is(err, auth.ErrRefused) {
		t.Fatalf("a wrong secret: %v", err)
	}
	for _, hidden := range []string{"a wrong one", brought.Get("code"), one.State, one.Nonce, one.Verifier} {
		if strings.Contains(err.Error(), hidden) {
			t.Errorf("the error says %q", hidden)
		}
	}
}
