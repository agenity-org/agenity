package runtimehttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/auth/signintest"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/signin"
	"github.com/agenity-org/agenity/internal/vault"
)

const atHome = "https://agents.example"

// aService is a made-up connector of a sign-in service whose address one types.
const aService = `version: agenity.org/v1
kind: connector
id: dale
name: Dale
about: People sign in here.
gives:
  - {kind: sign-in, address: "{address}", client_id: "{client}", people: {push: true, hint: "Let it send them with its own ID."}}
asks:
  - id: dale
    name: Dale
    fields:
      - {id: address, name: Address}
      - {id: client, name: Client ID}
      - {id: secret, name: Client secret, secret: true, optional: true}
`

// byService is an Agenity on a machine, with a sign-in service beside it that nobody has connected yet.
type byService struct {
	t       *testing.T
	s       *Server
	there   *signintest.Service
	comesIn func(name string) (token, id string) // by a link
}

func withAService(t *testing.T) *byService {
	t.Helper()
	s, _, _ := bareServer(t)
	return aServiceBeside(t, s, onAPC(t, s))
}

func aServiceBeside(t *testing.T, s *Server, comesIn func(name string) (token, id string)) *byService {
	t.Helper()
	connectorstest.Brings(t, aService)
	b := &byService{t: t, s: s, comesIn: comesIn}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { b.there.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	b.there = signintest.New(srv.URL)
	b.there.Has(signintest.User{ID: "u-grace", Name: "Grace", Mail: "grace@example.org"})
	b.there.Has(signintest.User{ID: "u-ada", Name: "Ada", Mail: "ada@example.org", Groups: []string{"makers"}})
	dir := t.TempDir()
	keys, err := vault.Open(filepath.Join(dir, "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	s.TokenAt = filepath.Join(dir, "auth.printed")
	s.SignIn, err = signin.Open(signin.Options{Dir: dir, Home: atHome, People: s.People, Vault: keys, Heard: s.HeardOf, Notes: s.DidSignIn, Quiet: s.SendsNoMore, Turns: s.Turns})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.SignIn.Close)
	return b
}

// tab is a browser of somebody, with its cookies and no others.
type tab struct {
	b       *byService
	cookies map[string]string
	origin  string
}

func (b *byService) browser() *tab {
	return &tab{b: b, cookies: map[string]string{}, origin: atHome}
}

func (w *tab) asks(token, method, path, body string, code int, into any) *httptest.ResponseRecorder {
	w.b.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Host = strings.TrimPrefix(w.origin, "https://")
	if method != "GET" {
		r.Header.Set("Origin", w.origin)
	}
	for name, value := range w.cookies {
		r.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	rec := httptest.NewRecorder()
	w.b.s.Handler().ServeHTTP(rec, r)
	if rec.Code != code {
		w.b.t.Fatalf("%s %s: %d %s, want %d", method, strings.SplitN(path, "?", 2)[0], rec.Code, rec.Body, code)
	}
	for _, c := range cookiesOfASignIn(rec) {
		if !c.HttpOnly || !c.Secure || !strings.HasPrefix(c.Name, "__Host-") {
			w.b.t.Errorf("a page or another address can read the cookie %s", c.Name)
		}
		if w.cookies[c.Name] = c.Value; c.MaxAge < 0 {
			delete(w.cookies, c.Name)
		}
	}
	if into != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			w.b.t.Fatalf("%s %s: %v: %s", method, path, err, rec.Body)
		}
	}
	return rec
}

func cookiesOfASignIn(rec *httptest.ResponseRecorder) []*http.Cookie {
	return slices.DeleteFunc(rec.Result().Cookies(), func(c *http.Cookie) bool { return !strings.Contains(c.Name, "sign-in") })
}

// goes begins on one of the routes and answers with what the service asks this browser.
func (w *tab) goes(token, path, body string) url.Values {
	w.b.t.Helper()
	var to struct{ Address string }
	w.asks(token, "POST", signInAt+path, body, 200, &to)
	u, err := url.Parse(to.Address)
	if err != nil || !strings.HasPrefix(to.Address, w.b.there.URL) {
		w.b.t.Fatalf("it leads to %q", to.Address)
	}
	return u.Query()
}

// back is the way back from the service, as somebody there.
func (w *tab) back(asked url.Values, who string) (signed string) {
	w.b.t.Helper()
	with := url.Values{"state": {asked.Get("state")}, "code": {w.b.there.Code(who, asked)}}
	rec := w.asks("", "GET", signin.Back+"?"+with.Encode(), "", 303, nil)
	to, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || to.Path != "/app/" || to.Host != "" || len(to.Query()) != 1 {
		w.b.t.Fatalf("back on the page at %q", rec.Header().Get("Location"))
	}
	return to.Query().Get("signed")
}

func (w *tab) signsIn(who string) (signed, token, id string) {
	w.b.t.Helper()
	if signed = w.back(w.goes("", "/begin", "{}"), who); signed != signin.Came {
		return signed, "", ""
	}
	var in struct{ Token, ID string }
	w.asks("", "POST", signInAt+"/session", "{}", 201, &in)
	return signed, in.Token, in.ID
}

func (b *byService) typed() string {
	return fmt.Sprintf(`{"connector":"dale","values":{"address":%q,"client":%q,"secret":%q}}`, b.there.URL, signintest.Client, signintest.Secret)
}

type aboutSignIn struct {
	Service, Gate, Why_not, Token_at, Back, Connector, Issuer, Client, Stands string //nolint:revive // as in the answer
	Mine, May_change, Renews, Anybody, Beside                                 bool   //nolint:revive // as in the answer
	Trial                                                                     *signin.Trial
	Values                                                                    map[string]string
	Out                                                                       []string
}

// A service whose connector somebody else has brought goes before its connector does.
func TestTheConnectorOfASignInStaysWhileItIsInUse(t *testing.T) {
	h := theTwo(t, "link")
	b := aServiceBeside(t, h.person, nil)
	addsConnector(t, h, firstToken, strings.NewReplacer("id: dale", "id: own-door", "name: Dale", "name: Own door").Replace(aService), "")
	const at = "/api/v1/connectors/own-door"
	w := b.browser()
	if signed := w.back(w.goes(firstToken, "/try", strings.Replace(b.typed(), `"dale"`, `"own-door"`, 1)), "u-grace"); signed != signin.Tried {
		t.Fatal(signed)
	}
	w.asks(firstToken, "POST", signInAt+"/use", fmt.Sprintf(`{"trial":%q,"anybody":false}`, w.about(firstToken).Trial.ID), 200, nil)
	if rec := w.asks(firstToken, "DELETE", at, "", 409, nil); !strings.Contains(rec.Body.String(), "sign in") {
		t.Errorf("why it stays: %s", rec.Body)
	}
	w.says("DELETE", "", "", 200, nil)
	w.asks(firstToken, "DELETE", at, "", 200, nil)
}

func (w *tab) about(token string) (is aboutSignIn) {
	w.b.t.Helper()
	w.asks(token, "GET", signInAt+"/about", "", 200, &is)
	return is
}

// connects is the whole way of the first person: try, look, use.
func (b *byService) connects(anybody bool) {
	b.t.Helper()
	w := b.browser()
	if signed := w.back(w.goes(firstToken, "/try", b.typed()), "u-grace"); signed != signin.Tried {
		b.t.Fatal(signed)
	}
	w.asks(firstToken, "POST", signInAt+"/use", fmt.Sprintf(`{"trial":%q,"anybody":%v}`, w.about(firstToken).Trial.ID, anybody), 200, nil)
}

// What is open to everybody lets nobody in by itself.
func TestNobodyComesInBesideTheService(t *testing.T) {
	b := withAService(t)
	stranger := b.browser()
	var is struct{ Service string }
	stranger.asks("", "GET", signInAt, "", 200, &is)
	if is.Service != "" {
		t.Errorf("a stranger sees %q", is.Service)
	}
	stranger.asks("", "POST", signInAt+"/begin", "{}", 409, nil)
	b.connects(true)
	stranger.asks("", "GET", signInAt, "", 200, &is)
	if is.Service != "Dale" {
		t.Errorf("the button says %q", is.Service)
	}
	stranger.asks("", "POST", signInAt+"/session", "{}", 410, nil)
	for what, q := range map[string]string{"nothing": "", "a code of nobody": "?code=x&state=y", "an error": "?error=access_denied&state=y"} {
		rec := stranger.asks("", "GET", signin.Back+q, "", 303, nil)
		if to := rec.Header().Get("Location"); to == "/app/?signed="+signin.Came || len(stranger.cookies) > 0 {
			t.Errorf("%s: %s, %v", what, to, stranger.cookies)
		}
	}

	// Somebody else brings what began here, and what began here is brought to somebody else.
	began, other := b.browser(), b.browser()
	asked := began.goes("", "/begin", "{}")
	if signed := other.back(asked, "u-ada"); signed == signin.Came || len(other.cookies) > 0 {
		t.Errorf("another browser: %s, %v", signed, other.cookies)
	}
	other.goes("", "/begin", "{}")
	if signed := other.back(asked, "u-ada"); signed == signin.Came {
		t.Errorf("another browser that has begun too: %s", signed)
	}
	if signed := began.back(asked, "u-ada"); signed != signin.Came {
		t.Errorf("the browser that began: %s", signed)
	}
	waits := began.cookies
	other.asks("", "POST", signInAt+"/session", "{}", 410, nil)
	began.cookies = waits
	began.asks("", "POST", signInAt+"/session", "{}", 201, nil)
	began.asks("", "POST", signInAt+"/session", "{}", 410, nil)

	// At another address, which the service would not come back to, nothing begins.
	elsewhere := b.browser()
	elsewhere.origin = "https://other.example"
	elsewhere.asks("", "POST", signInAt+"/begin", "{}", 409, nil)
	if len(elsewhere.cookies) > 0 {
		t.Error("another address has a cookie")
	}
}

// How people sign in is the affair of the first person and of nobody else, whatever they have been given.
func TestOnlyTheFirstPersonConnectsASignIn(t *testing.T) {
	b := withAService(t)
	grace, graceID := b.comesIn("Grace")
	var role struct{ ID string }
	answer(t, b.s, firstToken, "POST", accessAt+"/roles", `{"name":"Runs it","can":["installation.change","users.change"]}`, 201, &role)
	answer(t, b.s, firstToken, "POST", accessAt+"/grants", `{"kind":"person","who":"`+graceID+`","role":"`+role.ID+`","scope":"all"}`, 200, nil)
	w := b.browser()
	refused := func() {
		t.Helper()
		for _, one := range [][3]string{{"POST", "/try", b.typed()}, {"POST", "/use", `{"trial":"x","anybody":true}`}, {"PUT", "", `{"anybody":true}`}, {"DELETE", "", ""}} {
			w.asks(grace, one[0], signInAt+one[1], one[2], 403, nil)
			w.asks("", one[0], signInAt+one[1], one[2], 401, nil)
		}
	}
	refused()
	b.connects(false)
	refused()
	is := w.about(grace)
	if is.Service != "Dale" || is.May_change || is.Mine || is.Issuer+is.Client+is.Token_at+is.Back+is.Connector != "" || is.Trial != nil || is.Out != nil || is.Values != nil {
		t.Errorf("Grace sees %+v", is)
	}
	is = w.about(firstToken)
	if !is.May_change || is.Issuer != b.there.URL || is.Client != signintest.Client || is.Connector != "dale" || is.Back != atHome+signin.Back || is.Token_at != b.s.TokenAt || !is.Renews || is.Anybody || is.Trial != nil {
		t.Errorf("the first person sees %+v", is)
	}
	if said := w.asks(firstToken, "GET", signInAt+"/about", "", 200, nil).Body.String(); strings.Contains(said, signintest.Secret) {
		t.Error("the page gets the secret")
	}
}

// A sign-in that does not work, or that nobody has gone through, comes into no use.
func TestASignInIsUsedOnlyAfterATry(t *testing.T) {
	b := withAService(t)
	w := b.browser()
	w.asks(firstToken, "POST", signInAt+"/use", `{"trial":"","anybody":true}`, 410, nil)
	for what, body := range map[string]string{
		"no such connector": `{"connector":"none"}`,
		"no address":        `{"connector":"dale","values":{"client":"x"}}`,
		"another scheme":    `{"connector":"dale","values":{"client":"x","address":"http://sign-in.example.com"}}`,
	} {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest("POST", signInAt+"/try", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+firstToken)
		b.s.Handler().ServeHTTP(rec, r)
		if rec.Code/100 != 4 || len(cookiesOfASignIn(rec)) > 0 {
			t.Errorf("%s: %d %s", what, rec.Code, rec.Body)
		}
	}
	if signed := w.back(w.goes(firstToken, "/try", b.typed()), "u-grace"); signed != signin.Tried {
		t.Fatal(signed)
	}
	is := w.about(firstToken).Trial
	if is == nil || is.Name != "Grace" || is.Mail != "grace@example.org" {
		t.Fatalf("the try says %+v", is)
	}
	w.asks("", "POST", signInAt+"/begin", "{}", 409, nil) // tried is not used
	w.asks(firstToken, "POST", signInAt+"/use", `{"trial":"another","anybody":true}`, 410, nil)
	// Who may come in is never taken as said, and a yes without it uses nothing up.
	for _, said := range []string{"", `,"anybody":null`, `,"anybody":""`} {
		w.asks(firstToken, "POST", signInAt+"/use", `{"trial":"`+is.ID+`"`+said+`}`, 400, nil)
		if now, used := b.s.SignIn.Now(); used {
			t.Fatalf("with %q it is in use: %+v", said, now)
		}
	}
	w.asks(firstToken, "POST", signInAt+"/use", `{"trial":"`+is.ID+`","anybody":true}`, 200, nil)
	w.asks(firstToken, "POST", signInAt+"/use", `{"trial":"`+is.ID+`","anybody":true}`, 410, nil)

	// The connector goes only after the sign-in with it.
	w.asks(firstToken, "DELETE", "/api/v1/connectors/dale", "", 409, nil)
	w.asks(firstToken, "POST", "/api/v1/connectors/dale/account", `{"ask":"dale.dale","values":{"address":"https://other.example","client":"x"}}`, 409, nil)
}

// Nobody can read the secret of the service here, so nobody has to type it again. It goes to no other address, and with no other
// client.
func TestTheSecretOfASignInStaysWithItsService(t *testing.T) {
	b := withAService(t)
	connectorstest.Brings(t, strings.Replace(aService, "secret: true, optional: true", "secret: true", 1))
	w := b.browser()
	try := func(address, client, secret string, code int) url.Values {
		t.Helper()
		body := fmt.Sprintf(`{"connector":"dale","values":{"address":%q,"client":%q,"secret":%q}}`, address, client, secret)
		if code == 200 {
			return w.goes(firstToken, "/try", body)
		}
		w.asks(firstToken, "POST", signInAt+"/try", body, code, nil)
		return nil
	}
	try(b.there.URL, signintest.Client, "", 400)
	b.connects(true)
	var is struct{ Connectors []shownConnector }
	w.asks(firstToken, "GET", "/api/v1/connectors", "", 200, &is)
	at := slices.IndexFunc(is.Connectors, func(c shownConnector) bool { return c.ID == "dale" })
	if c := is.Connectors[at]; !c.Gives[0].InUse || !c.Asks[0].SignsIn {
		t.Errorf("the page does not know that it is in use: %+v", c)
	}
	try(b.there.URL, "another", "", 400)
	try("https://other.example", signintest.Client, "", 400)
	if signed := w.back(try(b.there.URL, signintest.Client, "", 200), "u-grace"); signed != signin.Tried {
		t.Error(signed)
	}
	if is := w.about(firstToken).Trial; is == nil || is.Name != "Grace" {
		t.Errorf("without typing the secret again: %+v", is)
	}
}

// A second person comes in, is in their groups, and is out when the service says so. The first person always has their token.
func TestASecondPersonComesInByTheService(t *testing.T) {
	b := withAService(t)
	b.connects(true)
	b.there.Set(func(s *signintest.Service) { s.Lasts = 3 * time.Second })
	w := b.browser()
	signed, token, id := w.signsIn("u-ada")
	if signed != signin.Came || id == "" {
		t.Fatal(signed)
	}
	var list struct {
		Me      seenPerson
		Service string
	}
	w.asks(token, "GET", "/api/v1/people", "", 200, &list)
	if list.Me.ID != id || list.Me.Shown != "Ada" || !list.Me.There || list.Service != "Dale" {
		t.Errorf("she is %+v at %q", list.Me, list.Service)
	}
	var given whatIsGiven
	w.asks(token, "GET", accessAt, "", 200, &given)
	if len(given.Groups) != 1 || given.Groups[0].Name != "makers" || given.Groups[0].Source != "sign-in" {
		t.Errorf("she is in %+v", given.Groups)
	}
	if out := w.about(firstToken).Out; !slices.Equal(out, []string{"Ada"}) {
		t.Errorf("without the service these are out: %v", out)
	}
	w.asks(firstToken, "PATCH", "/api/v1/people/"+id, `{"name":"The boss"}`, 409, nil) // who she is the service says

	b.there.Loses("u-ada")
	eventually(t, "the service has removed her, and she is out", func() bool {
		r := httptest.NewRequest("GET", "/api/v1/people", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		b.s.Handler().ServeHTTP(rec, r)
		return rec.Code == 401
	})
	if signed, _, _ := w.signsIn("u-eve"); signed == signin.Came {
		t.Error("somebody the service does not know comes in")
	}
	w.asks(firstToken, "GET", "/api/v1/people", "", 200, nil)
}

// Where the door is closed only those come in who are known here.
func TestWhoeverIsNotKnownHereStaysOut(t *testing.T) {
	b := withAService(t)
	b.connects(false)
	w := b.browser()
	if signed, _, _ := w.signsIn("u-ada"); signed != signin.Unknown {
		t.Errorf("a stranger: %s", signed)
	}
	// Ada came by a link before. She joins what she has here with the service, signed in by that.
	ada, id := b.comesIn("Ada")
	w.asks("", "POST", signInAt+"/join", "{}", 401, nil)
	if signed := w.back(w.goes(ada, "/join", "{}"), "u-ada"); signed != signin.Joined {
		t.Fatal(signed)
	}
	var in struct{ Token, ID string }
	w.asks("", "POST", signInAt+"/session", "{}", 201, &in)
	if in.ID != id || !w.about(in.Token).Mine {
		t.Errorf("she has joined as %s, want %s", in.ID, id)
	}
	w.asks(ada, "GET", "/api/v1/people", "", 401, nil) // from now on she comes by the service, and by no link
	if signed, _, is := b.browser().signsIn("u-ada"); signed != signin.Came || is != id {
		t.Errorf("%s as %s, want %s", signed, is, id)
	}
	// Whoever is one person at the service does not become another one there.
	b.there.Has(signintest.User{ID: "u-eve", Name: "Eve", Mail: "eve@example.org"})
	if signed := w.back(w.goes(in.Token, "/join", "{}"), "u-eve"); signed != signin.Other {
		t.Errorf("Ada is Eve: %s", signed)
	}
	w.says("PUT", "", `"anybody":true,`, 200, nil)
	if signed, _, _ := b.browser().signsIn("u-grace"); signed == signin.Unknown {
		t.Errorf("the door is open, and Grace hears %s", signed)
	}
}

// When it is taken away nobody comes in by it, and nobody stays in by it.
func TestASignInIsTakenAway(t *testing.T) {
	b := withAService(t)
	b.connects(true)
	w := b.browser()
	_, token, _ := w.signsIn("u-ada")
	w.says("DELETE", "", "", 200, nil)
	w.asks(token, "GET", "/api/v1/people", "", 401, nil)
	w.asks("", "POST", signInAt+"/begin", "{}", 409, nil)
	w.asks(firstToken, "GET", "/api/v1/people", "", 200, nil)
	w.asks(firstToken, "DELETE", "/api/v1/connectors/dale", "", 409, nil) // the installation brings it, as before
}

// A gate in front of Agenity stays the only way in. Nothing of a connected service is there.
func TestWithAGateNobodyConnectsASignIn(t *testing.T) {
	s, _, _ := bareServer(t)
	_, comes := atACompany(t, s, "")
	first := comes("ada")
	answer(t, s, first, "GET", "/api/v1/people", "", 200, nil) // whoever comes first is the first person
	for _, token := range []string{first, comes("grace")} {
		for _, one := range [][3]string{{"POST", "/begin", "{}"}, {"POST", "/session", "{}"}, {"POST", "/join", "{}"}} {
			answer(t, s, token, one[0], signInAt+one[1], one[2], 409, nil)
		}
		var is map[string]any
		answer(t, s, token, "GET", signInAt+"/about", "", 200, &is)
		if is["gate"] == "" || is["may_change"] != false || len(is) != 2 {
			t.Errorf("the page reads %v", is)
		}
	}
	for _, one := range [][3]string{{"POST", "/try", `{"connector":"any-openid-connect"}`}, {"POST", "/use", `{"trial":""}`}, {"PUT", "", `{"anybody":true}`}, {"DELETE", "", ""}} {
		answer(t, s, first, one[0], signInAt+one[1], one[2], 409, nil)
		answer(t, s, comes("grace"), one[0], signInAt+one[1], one[2], 403, nil)
	}
	var is struct{ Service string }
	answer(t, s, "", "GET", signInAt, "", 200, &is)
	back := answer(t, s, "", "GET", signin.Back+"?code=x&state=y", "", 303, nil)
	if is.Service != "" || back.Header().Get("Location") != "/app/?signed="+signin.Again || len(cookiesOfASignIn(back)) > 0 {
		t.Errorf("a stranger sees %q and gets %v", is.Service, back.Header())
	}
	if b := answer(t, s, first, "GET", "/api/v1/people", "", 200, nil).Body.String(); strings.Contains(b, `"service"`) || strings.Contains(b, `"there"`) {
		t.Errorf("the list of people has changed: %s", b)
	}
}
