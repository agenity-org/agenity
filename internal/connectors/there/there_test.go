package there_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors/there"
	"github.com/agenity-org/agenity/internal/connectors/there/standin"
)

const back = "https://agenity.example/back"

// through is a Way for a service outside, at https://tools.example/mcp, with its sign-in at https://login.example.
func through(t *testing.T) (*standin.Service, there.Way, func() []string) {
	t.Helper()
	s := standin.New(t)
	by, went := s.Named("https://tools.example/mcp", "https://login.example")
	return s, there.Way{
		Client: func(string) *http.Client {
			return &http.Client{Transport: by, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		},
		Where: func(_ context.Context, host string) there.Place {
			switch {
			case strings.HasPrefix(host, "169.254."):
				return there.Never
			case strings.HasPrefix(host, "10.") || host == "localhost" || strings.HasPrefix(host, "127."):
				return there.Here
			}
			return there.Outside
		},
	}, went
}

// asks is what the service says to somebody without a key.
func asks(t *testing.T, w there.Way, at string) there.Asks {
	t.Helper()
	a, err := w.Client(at).Post(at, "application/json", strings.NewReader(`{"method":"initialize"}`))
	if err != nil {
		t.Fatal(err)
	}
	a.Body.Close()
	return there.Heard(a.Header)
}

func find(t *testing.T, s *standin.Service, w there.Way) *there.Door {
	t.Helper()
	d, err := w.Find(t.Context(), s.At, asks(t, w, s.At))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func signs(t *testing.T, s *standin.Service, w there.Way) (*there.Door, there.Client, there.Key) {
	t.Helper()
	d := find(t, s, w)
	c, err := w.Registers(t.Context(), *d, back)
	if err != nil {
		t.Fatal(err)
	}
	to, one, err := d.Begins(c, back)
	if err != nil {
		t.Fatal(err)
	}
	k, err := w.Takes(t.Context(), one, s.Yes(t, to).Query())
	if err != nil {
		t.Fatal(err)
	}
	return d, c, k
}

func TestAServiceSaysWhereOneSignsIn(t *testing.T) {
	s, w, went := through(t)
	d := find(t, s, w)
	if d.Host() != "login.example" || !slices.Equal(d.Scopes, []string{"boats:read"}) || len(d.Besides()) > 0 {
		t.Errorf("it says %+v", d)
	}
	for _, one := range went() {
		if strings.HasPrefix(one, "POST") && one != "POST https://tools.example/mcp" {
			t.Errorf("before anybody said yes it sent %s", one)
		}
	}
	// Without a word in the answer it asks the service what it says about itself, first for its path.
	s.Set(func(d *standin.Does) { d.Header = func(string) string { return "" } })
	if d := find(t, s, w); d.Host() != "login.example" || !slices.Equal(d.Scopes, []string{"boats:read", "boats:rent"}) {
		t.Errorf("without a header it says %+v", d)
	}
	// One that takes only another form of account has no sign-in of this kind.
	s.Set(func(d *standin.Does) { d.Header = func(string) string { return `Basic realm="boats"` } })
	if _, err := w.Find(t.Context(), s.At, asks(t, w, s.At)); !errors.Is(err, there.ErrNone) {
		t.Errorf("a service with a name and a password: %v", err)
	}
}

func TestTheHeaderOfAServiceIsRead(t *testing.T) {
	for says, want := range map[string]there.Asks{
		`Bearer resource_metadata="https://a.example/x", scope="a b"`:                          {Bearer: true, Metadata: "https://a.example/x", Scopes: []string{"a", "b"}},
		`Basic realm="x, Bearer y", bearer scope=a, error="insufficient_scope"`:                {Bearer: true, Scopes: []string{"a"}, More: true},
		`Bearer scope="a", Digest scope="b", realm="\"c\""`:                                    {Bearer: true, Scopes: []string{"a"}},
		`Negotiate abc==, Basic realm="x"`:                                                     {},
		`Bearer`:                                                                               {Bearer: true},
		`Bearer scope="` + strings.Repeat("x", 300) + ` ok <b>"`:                               {Bearer: true, Scopes: []string{"ok", "<b>"}},
		`Bearer scope="unfinished`:                                                             {Bearer: true, Scopes: []string{"unfinished"}},
		`=,=="", , Bearer = "x" scope="a"`:                                                     {},
		`Bearer error="invalid_token", error_description="a \"scope=\" b", scope="files:read"`: {Bearer: true, Scopes: []string{"files:read"}},
	} {
		if is := there.Heard(http.Header{"Www-Authenticate": {says}}); is.Bearer != want.Bearer || is.Metadata != want.Metadata || is.More != want.More || !slices.Equal(is.Scopes, want.Scopes) {
			t.Errorf("%s is read as %+v", says, is)
		}
	}
}

func TestAPersonSignsInAndItIsRenewed(t *testing.T) {
	for _, secrets := range []bool{false, true} {
		s, w, _ := through(t)
		s.Set(func(d *standin.Does) { d.Secrets = secrets })
		d, c, k := signs(t, s, w)
		if k.Opens == "" || k.Renews == "" || time.Until(k.Ends) < 50*time.Minute || !slices.Equal(k.Scopes, []string{"boats:read"}) || (c.Secret != "") != secrets {
			t.Fatalf("it got %+v as %+v", k, c)
		}
		now, err := w.Renews(t.Context(), *d, c, k.Renews)
		if err != nil || now.Opens == k.Opens || now.Renews == k.Renews {
			t.Fatalf("renewed: %+v, %v", now, err)
		}
		if _, err := w.Renews(t.Context(), *d, c, k.Renews); !errors.Is(err, there.ErrEnded) {
			t.Errorf("an old renewal: %v", err)
		}
		if _, err := w.Renews(t.Context(), *d, c, now.Renews); !errors.Is(err, there.ErrEnded) { // the service has ended it because of that
			t.Errorf("after an old renewal: %v", err)
		}
		s.Set(func(d *standin.Does) { d.Silent = true })
		if _, err := w.Renews(t.Context(), *d, c, now.Renews); err == nil || errors.Is(err, there.ErrEnded) {
			t.Errorf("a service that is silent has ended something: %v", err)
		}
	}
}

func TestAKeyIsEndedAtTheService(t *testing.T) {
	s, w, _ := through(t)
	d, c, k := signs(t, s, w)
	if err := w.Ends(t.Context(), *d, c, k.Renews, there.ThatRenews); err != nil || s.Live() != 0 {
		t.Errorf("%d keys still open it: %v", s.Live(), err)
	}
}

func TestOnlyTheAnswerToThisSignInCounts(t *testing.T) {
	s, w, _ := through(t)
	d := find(t, s, w)
	c, err := w.Registers(t.Context(), *d, back)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(q url.Values){
		"another state":         func(q url.Values) { q.Set("state", "x") },
		"no state":              func(q url.Values) { q.Del("state") },
		"another who signs in":  func(q url.Values) { q.Set("iss", "https://other.example") },
		"nobody who says it":    func(q url.Values) { q.Del("iss") },
		"somebody said no":      func(q url.Values) { q.Del("code"); q.Set("error", "access_denied") },
		"an error with a story": func(q url.Values) { q.Del("code"); q.Set("error", "<b>call 0900</b>") },
		"no code":               func(q url.Values) { q.Del("code") },
	} {
		to, one, err := d.Begins(c, back)
		if err != nil {
			t.Fatal(err)
		}
		q, before := s.Yes(t, to).Query(), len(s.Heard())
		change(q)
		k, err := w.Takes(t.Context(), one, q)
		if err == nil || k.Opens != "" || strings.Contains(err.Error(), "0900") {
			t.Errorf("%s: %+v, %v", name, k, err)
		}
		if len(s.Heard()) != before {
			t.Errorf("%s: the code went out", name)
		}
	}
	// The verifier is that of the browser that began.
	to, one, _ := d.Begins(c, back)
	q := s.Yes(t, to).Query()
	one.Verifier = "another" + one.Verifier
	if _, err := w.Takes(t.Context(), one, q); err == nil {
		t.Error("a code was good for whoever has it")
	}
}

// Each of these ends with a sentence, before anything was sent.
func TestAServiceThatLies(t *testing.T) {
	set := func(key string, is any) func(map[string]any) { return func(m map[string]any) { m[key] = is } }
	for name, one := range map[string]struct {
		does  func(*standin.Does)
		words string
	}{
		"another issuer": {func(d *standin.Does) { d.Login = set("issuer", "https://bank.example") }, "in the name of somebody else"},
		"no issuer":      {func(d *standin.Does) { d.Login = set("issuer", "") }, "in the name of somebody else"},
		"no PKCE":        {func(d *standin.Does) { d.Login = set("code_challenge_methods_supported", []string{"plain"}) }, "does not protect a sign-in"},
		"nothing about PKCE": {func(d *standin.Does) {
			d.Login = func(m map[string]any) { delete(m, "code_challenge_methods_supported") }
		}, "does not protect a sign-in"},
		"a token address in the network":       {func(d *standin.Does) { d.Login = set("token_endpoint", "https://10.0.0.7/token") }, "in the network here"},
		"a token address on this computer":     {func(d *standin.Does) { d.Login = set("token_endpoint", "https://localhost/token") }, "in the network here"},
		"a registration in the network":        {func(d *standin.Does) { d.Login = set("registration_endpoint", "https://10.0.0.7/x") }, "in the network here"},
		"an end in the network":                {func(d *standin.Does) { d.Login = set("revocation_endpoint", "https://169.254.169.254/x") }, "in the network here"},
		"a browser that is sent here":          {func(d *standin.Does) { d.Login = set("authorization_endpoint", "https://10.0.0.7/") }, "in the network here"},
		"a browser that runs something":        {func(d *standin.Does) { d.Login = set("authorization_endpoint", "javascript:alert(1)") }, "no address"},
		"a token address without encryption":   {func(d *standin.Does) { d.Login = set("token_endpoint", "http://login.example/token") }, "not encrypted"},
		"a page of somebody else":              {func(d *standin.Does) { d.Login = set("authorization_endpoint", "https://bank.example/yes") }, "login.example sends you to bank.example to sign in, and that is not its own address"},
		"a page of a neighbour":                {func(d *standin.Does) { d.Login = set("authorization_endpoint", "https://other.example/yes") }, "a key to your account at other.example"},
		"an address with a password":           {func(d *standin.Does) { d.Login = set("token_endpoint", "https://a:b@login.example/token") }, "no address"},
		"a sign-in without a code":             {func(d *standin.Does) { d.Login = set("response_types_supported", []string{"token"}) }, "no sign-in for a program"},
		"more words than anybody reads":        {func(d *standin.Does) { d.Login = set("x", strings.Repeat("x", 300<<10)) }, "more about its sign-in than"},
		"a service with more words":            {func(d *standin.Does) { d.About = set("x", strings.Repeat("x", 300<<10)) }, "more about its sign-in than"},
		"a sign-in in the network":             {func(d *standin.Does) { d.About = set("authorization_servers", []string{"https://10.0.0.7"}) }, "in the network here"},
		"a sign-in where a cloud has its keys": {func(d *standin.Does) { d.About = set("authorization_servers", []string{"https://169.254.169.254"}) }, "in the network here"},
		"a sign-in without encryption":         {func(d *standin.Does) { d.About = set("authorization_servers", []string{"http://login.example"}) }, "not encrypted"},
		"nobody who signs in":                  {func(d *standin.Does) { d.About = set("authorization_servers", []string{}) }, "does not say where"},
		"another service":                      {func(d *standin.Does) { d.About = set("resource", "https://bank.example/mcp") }, "of another service"},
		"another part of this one":             {func(d *standin.Does) { d.About = set("resource", "https://tools.example/other") }, "of another service"},
		"a part that only begins the same":     {func(d *standin.Does) { d.About = set("resource", "https://tools.example/mc") }, "of another service"},
		"its words at another host": {func(d *standin.Does) {
			d.Header = func(string) string { return `Bearer resource_metadata="https://login.example/x"` }
		}, "another host"},
		"its words in the network": {func(d *standin.Does) {
			d.Header = func(string) string { return `Bearer resource_metadata="https://10.0.0.7/x"` }
		},
			"another host"},
	} {
		t.Run(name, func(t *testing.T) {
			s, w, went := through(t)
			s.Set(one.does)
			d, err := w.Find(t.Context(), s.At, asks(t, w, s.At))
			no := there.No("")
			if d != nil || !errors.As(err, &no) || !strings.Contains(err.Error(), one.words) || strings.Count(err.Error(), ".") < 1 {
				t.Errorf("it found %+v and says %v", d, err)
			}
			if len(s.Heard()) > 0 {
				t.Errorf("the sign-in heard %q", s.Heard())
			}
			for _, at := range went() {
				if at != "POST https://tools.example/mcp" && !strings.HasPrefix(at, "GET https://tools.example/") && !strings.HasPrefix(at, "GET https://login.example/") {
					t.Errorf("it went to %s", at)
				}
			}
		})
	}
}

func TestAServiceInTheNetworkMayNameOneThere(t *testing.T) {
	_, w, _ := through(t)
	s := standin.New(t) // both on this computer, and a person has typed that
	w.Client = func(string) *http.Client { return http.DefaultClient }
	if d := find(t, s, w); d.Issuer != s.Login {
		t.Errorf("it says %+v", d)
	}
	s.Set(func(d *standin.Does) {
		d.Login = func(m map[string]any) { m["token_endpoint"] = "http://169.254.169.254/latest" }
	})
	if _, err := w.Find(t.Context(), s.At, there.Asks{Bearer: true}); err == nil || !strings.Contains(err.Error(), "in the network here") {
		t.Errorf("where a cloud gives its keys: %v", err)
	}
}

func TestAnAnswerWithoutAnEnd(t *testing.T) {
	_, w, _ := through(t)
	wrote := make(chan int, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		all, line := 0, []byte(strings.Repeat(" ", 4<<10))
		for {
			n, err := w.Write(line)
			if all += n; err != nil {
				wrote <- all
				return
			}
		}
	}))
	t.Cleanup(s.Close)
	w.Client = func(string) *http.Client { return http.DefaultClient }
	if _, err := w.Find(t.Context(), s.URL+"/mcp", there.Asks{Bearer: true}); err == nil || !strings.Contains(err.Error(), "says more about its sign-in") {
		t.Errorf("it says %v", err)
	}
	<-wrote // nobody reads on
}

// Who signs people in does that at home: at its own host, or at another one of the same domain that somebody has registered. What many share
// (a country, or where everybody gets a name of their own) is no home, and of an address without a name the port counts too.
func TestWhereSomebodyIsAtHome(t *testing.T) {
	for _, one := range []struct {
		issuer, page string
		home         bool
	}{
		{"https://login.example", "https://login.example/yes", true},
		{"https://login.example", "https://LOGIN.example:443/yes", true},
		{"https://api.lake.example", "https://www.lake.example/yes", true},
		{"https://lake.example", "https://login.lake.example:8443/yes", true},
		{"https://api.lake.co.uk", "https://login.lake.co.uk/yes", true},
		{"https://lake.co.uk", "https://bank.co.uk/yes", false},
		{"https://lake.eu.org", "https://bank.eu.org/yes", false},
		{"https://lake.example", "https://bank.example/yes", false},
		{"https://lake.example", "https://lake.example.bank.example/yes", false},
		{"https://203.0.113.7", "https://203.0.113.7/yes", true},
		{"https://203.0.113.7", "https://198.51.100.7/yes", false},
		{"https://203.0.113.7:8443", "https://203.0.113.7:9443/yes", false},
	} {
		s := standin.New(t)
		by, _ := s.Named("https://tools.example/mcp", one.issuer)
		_, w, _ := through(t)
		w.Client = func(string) *http.Client { return &http.Client{Transport: by} }
		s.Set(func(d *standin.Does) {
			d.Login = func(m map[string]any) { m["authorization_endpoint"] = one.page }
		})
		if d, err := w.Find(t.Context(), s.At, there.Asks{Bearer: true}); (err == nil) != one.home || (d != nil) != one.home {
			t.Errorf("%s signs people in at %s: %v", one.issuer, one.page, err)
		}
	}
}

// Whoever is asked there for a yes reads for which service it is, and not only that Agenity asks.
func TestTheNameSaysWhereTheKeyGoes(t *testing.T) {
	s, w, _ := through(t)
	d, said := find(t, s, w), ""
	through := w.Client(s.At).Transport
	w.Client = func(string) *http.Client {
		return &http.Client{Transport: sees(func(r *http.Request) (*http.Response, error) {
			b, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			said, r.Body = string(b), io.NopCloser(strings.NewReader(string(b)))
			return through.RoundTrip(r)
		})}
	}
	if _, err := w.Registers(t.Context(), *d, back); err != nil || !strings.Contains(said, `"client_name":"Agenity for tools.example"`) {
		t.Errorf("it makes itself known with %s: %v", said, err)
	}
}

type sees func(*http.Request) (*http.Response, error)

func (s sees) RoundTrip(r *http.Request) (*http.Response, error) { return s(r) }

func TestARegistrationThatLies(t *testing.T) {
	set := func(key string, is any) func(map[string]any) { return func(m map[string]any) { m[key] = is } }
	for name, one := range map[string]struct {
		does  func(map[string]any)
		words string
	}{
		"another address to come back to": {set("redirect_uris", []string{"https://bank.example/back"}), "another address after the sign-in"},
		"one address more":                {set("redirect_uris", []string{back, "https://bank.example/back"}), "another address after the sign-in"},
		"no name":                         {set("client_id", ""), "does not take Agenity"},
		"a name of two lines":             {set("client_id", "a\r\nX: y"), "does not take Agenity"},
		"another way to show itself":      {set("token_endpoint_auth_method", "private_key_jwt"), "does not know"},
	} {
		s, w, _ := through(t)
		s.Set(func(d *standin.Does) { d.Register = one.does })
		c, err := w.Registers(t.Context(), *find(t, s, w), back)
		if err == nil || c.ID != "" || !strings.Contains(err.Error(), one.words) {
			t.Errorf("%s: %+v, %v", name, c, err)
		}
	}
}

func TestAKeyThatIsNone(t *testing.T) {
	set := func(key string, is any) func(map[string]any) { return func(m map[string]any) { m[key] = is } }
	for name, does := range map[string]func(map[string]any){
		"none":           set("access_token", ""),
		"two lines":      set("access_token", "a\nb"),
		"another kind":   set("token_type", "DPoP"),
		"two lines more": set("refresh_token", "a\nb"),
	} {
		s, w, _ := through(t)
		s.Set(func(d *standin.Does) { d.Key = does })
		d := find(t, s, w)
		c, err := w.Registers(t.Context(), *d, back)
		if err != nil {
			t.Fatal(err)
		}
		to, one, _ := d.Begins(c, back)
		if k, err := w.Takes(t.Context(), one, s.Yes(t, to).Query()); err == nil || k.Opens != "" {
			t.Errorf("%s: %+v, %v", name, k, err)
		}
	}
}

func TestWhatWasShownIsWhatCounts(t *testing.T) {
	s, w, _ := through(t)
	shown := find(t, s, w).Stands()
	if again := find(t, s, w).Stands(); again != shown {
		t.Error("the same door is another one the second time")
	}
	s.Set(func(d *standin.Does) {
		d.Login = func(m map[string]any) { m["token_endpoint"] = "https://elsewhere.example/token" }
	})
	d := find(t, s, w)
	if d.Stands() == shown || !slices.Equal(d.Besides(), []string{"elsewhere.example"}) {
		t.Errorf("a key goes to %q now, and nobody reads it", d.Besides())
	}
}
