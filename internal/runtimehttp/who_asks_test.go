package runtimehttp

import (
	"bufio"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/auth/issuertest"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/signedin"
	"github.com/agenity-org/agenity/internal/signin"
)

const firstToken = "the-sign-in-token-of-the-first-person"

// onAPC is an Agenity with a list of people: whom its sign-in token belongs to, and whoever came in by a link.
func onAPC(t *testing.T, s *Server) (comesIn func(name string) (token, id string)) {
	t.Helper()
	known, err := people.Open(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	s.People, s.AuthToken = known, firstToken
	s.rt.KnowPeople(known)
	withBook(t, s)
	return func(name string) (token, id string) {
		t.Helper()
		var link struct{ Code string }
		answer(t, s, firstToken, "POST", "/api/v1/people/links", `{}`, 201, &link)
		var in struct{ Token, ID string }
		answer(t, s, "", "POST", "/api/v1/people/come-in", `{"code":"`+link.Code+`","name":"`+name+`"}`, 201, &in)
		return in.Token, in.ID
	}
}

// withBook gives the server the book of who is in which project, as every daemon has it.
func withBook(t *testing.T, s *Server) {
	t.Helper()
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "rights.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	book, err := rights.Open(t.Context(), store.ProjectPeople())
	if err != nil {
		t.Fatal(err)
	}
	book.Before = func(string) bool { return false }
	if s.People != nil {
		book.KnowsPeople(s.People.IsHere)
		book.Awaits(s.People.Awaits)
		book.Strangers(s.People.ByOpenDoor, s.rt.AgentsBeside)
	}
	book.Tells(s.HasLess)
	s.rt.KnowRights(book)
}

// answer is what somebody with a token gets. code 0 is any.
func answer(t *testing.T, s *Server, token, method, path, body string, code int, into any) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Header.Set("X-Agenity-Page", "1")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if code != 0 && w.Code != code {
		t.Fatalf("%s %s: %d %s, want %d", method, path, w.Code, w.Body, code)
	}
	if into != nil {
		if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
		}
	}
	return w
}

var inBraces = regexp.MustCompile(`\{[^}]*\}`)

// asIn is a request that goes to a route.
func asIn(route string) *http.Request {
	method, path, has := strings.Cut(route, " ")
	if !has {
		method, path = http.MethodGet, route
	}
	path = inBraces.ReplaceAllString(path, "x")
	if strings.HasSuffix(path, "/") && path != "/" {
		path += "x"
	}
	return httptest.NewRequest(method, path, nil)
}

// This walks the whole list. It is red for a route of which nobody has written down who may call it.
func TestEveryRouteSaysWhoMayCallIt(t *testing.T) {
	s, _, _ := bareServer(t)
	onAPC(t, s)
	s.Dashboard, s.JWKSBody = fstest.MapFS{"app/index.html": {Data: []byte("page")}}, []byte(`{"keys":[]}`)
	routes := s.routes()
	if len(routes.all) < 120 {
		t.Fatalf("only %d routes", len(routes.all))
	}
	for _, route := range routes.all {
		if whoMay[route] == 0 {
			t.Errorf("nobody has said who may call %q: write it into whoMay (who_asks.go)", route)
		}
	}
	for route := range whoMay {
		if !slices.Contains(routes.all, route) {
			t.Errorf("whoMay has a line for %q, and there is no such route", route)
		}
	}
	// Once more, so that nobody opens a route to everybody by one word in the table.
	open := []string{"/", "/healthz", "/v0.9.2/", "/a2a/", "/jsonrpc", a2a.AgentCardPath, a2a.AgentCardAliasPath, a2a.JWKSPath, "GET " + gitSignInBack, "GET " + gitAppMade, "GET " + gitAppSeen, "GET " + sourcesBack, "POST /api/v1/people/come-in",
		"GET " + BuildingPath, "GET " + BuildingPath + "/{file}",
		"GET " + signedin.Back, "GET " + signedin.Document, // TestWhoComesBackFromAService
		"GET " + signInAt, "GET " + signin.Back, "POST " + signInAt + "/begin", "POST " + signInAt + "/session", // TestNobodyComesInBesideTheService
		"/scim/", // TestOnlyTheServiceSendsUsers
		// These ask for the secret of the one automation: TestAnAutomationIsCalledFromOutside.
		"POST /api/v1/automations/{id}/call", "GET /a2a/automations/{id}/.well-known/agent-card.json", "POST /a2a/automations/{id}"}
	first := []string{"GET /api/v1/people/{id}/git", "/api/v1/peers/register", "/api/v1/peers/",
		"POST /api/v1/clusters", "POST /api/v1/clusters/{id}/again", "DELETE /api/v1/clusters/{id}",
		"PUT /api/v1/sources/registration", "POST " + signInAt + "/try", "POST " + signInAt + "/use", "PUT " + signInAt, "DELETE " + signInAt, "POST " + signInAt + "/push", "DELETE " + signInAt + "/push",
		"/api/v1/jwt/mint", "/api/v1/federation/jwt", "/api/v1/runners/register", "/webrtc/offer", "/webrtc/ice"}
	for route, may := range whoMay {
		want := aPerson
		if slices.Contains(open, route) {
			want = anybody
		} else if slices.Contains(first, route) {
			want = theFirst
		}
		if may != want {
			t.Errorf("%q is for %d, want %d", route, may, want)
		}
	}
	// And that the table is asked: without a sign-in nobody gets past it, whatever they send instead.
	h := s.Handler()
	for _, route := range routes.all {
		for what, change := range map[string]func(*http.Request){
			"nothing":                  func(*http.Request) {},
			"a wrong token":            func(r *http.Request) { r.Header.Set("Authorization", "Bearer x") },
			"an empty token":           func(r *http.Request) { r.Header.Set("Authorization", "Bearer ") },
			"the old address":          func(r *http.Request) { r.URL.Path = strings.Replace(r.URL.Path, "/api/", "/api-v08/", 1) },
			"the names of the gate":    func(r *http.Request) { maps.Copy(r.Header, ofAGate) },
			"another cookie":           func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "chepherd_token", Value: "x"}) },
			"somebody in the address":  func(r *http.Request) { r.URL.RawQuery = "token=x&user=" + s.People.First() },
			"the ID of the first":      func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+s.People.First()) },
			"the old header, as wrong": func(r *http.Request) { r.Header.Set("X-Chepherd-Token", "x") },
		} {
			if whoMay[route] == anybody {
				continue
			}
			r := asIn(route)
			change(r)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusUnauthorized {
				t.Errorf("%s with %s: %d %.200s, want 401", route, what, w.Code, w.Body)
			}
		}
	}
}

// ofAGate are the headers with which gates say who is there. Anybody can write them.
var ofAGate = http.Header{
	"X-Forwarded-User": {"ada"}, "X-Forwarded-Email": {"ada@example.org"}, "X-Auth-Request-User": {"ada"}, "X-Auth-Request-Email": {"ada@example.org"},
	"X-Forwarded-Preferred-Username": {"ada"}, "Remote-User": {"ada"}, "X-Forwarded-Access-Token": {"x"}, "X-Agenity-Person": {"p-1"},
}

func TestARouteWithoutALineAnswersNobody(t *testing.T) {
	s, _, _ := bareServer(t)
	onAPC(t, s)
	mux := http.NewServeMux()
	reached := false
	mux.HandleFunc("GET /api/v1/new", func(http.ResponseWriter, *http.Request) { reached = true })
	mux.HandleFunc("GET /somewhere", func(http.ResponseWriter, *http.Request) { reached = true })
	for _, path := range []string{"/api/v1/new", "/somewhere"} {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Authorization", "Bearer "+firstToken)
		w := httptest.NewRecorder()
		if s.authMiddleware(mux).ServeHTTP(w, r); w.Code != http.StatusForbidden || reached {
			t.Errorf("%s: %d, reached %v", path, w.Code, reached)
		}
	}
}

// An address that does not exist does not say so to a stranger.
func TestAStrangerLearnsNothing(t *testing.T) {
	s, _, _ := bareServer(t)
	onAPC(t, s)
	s.Dashboard = fstest.MapFS{"app/index.html": {Data: []byte("page")}}
	for path, code := range map[string]int{
		"/api": 401, "/api/": 401, "/api/v1/nothing": 401, "/api/v2/sessions": 401, "/api-v08/v1/nothing": 401, "/API/v1/sessions": 302, "/%61pi/v1/sessions": 401,
		"/api//v1/sessions": 401, "//api/v1/sessions": 0, "/x/../api/v1/sessions": 0, "/healthz": 200, "/app/": 200,
	} {
		w := answer(t, s, "", "GET", path, "", 0, nil)
		if w.Code == http.StatusOK && code != 200 || code != 0 && w.Code != code {
			t.Errorf("%s: %d %s, want %d", path, w.Code, w.Body, code)
		}
	}
}

func TestTwoPeopleOnOnePC(t *testing.T) {
	s, _, _ := bareServer(t)
	comesIn := onAPC(t, s)
	token, id := comesIn("Grace")
	type list struct {
		How    string
		Me     struct{ ID, Name, Shown string }
		People []struct {
			ID, Shown      string
			First, Me, Out bool
		}
		Links []struct{ ID string }
	}
	var hers, his list
	answer(t, s, token, "GET", "/api/v1/people", "", 200, &hers)
	answer(t, s, firstToken, "GET", "/api/v1/people", "", 200, &his)
	if hers.How != "link" || hers.Me.ID != id || hers.Me.Shown != "Grace" || his.Me.ID == id || len(hers.People) != 2 || !hers.People[0].First || !hers.People[1].Me {
		t.Errorf("she sees %+v, the first person %+v", hers, his)
	}
	for _, way := range []func(*http.Request){
		func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) },
		func(r *http.Request) { r.URL.RawQuery = "token=" + token }, // a stream
		func(r *http.Request) { r.Header.Set("X-Chepherd-Token", token) },
	} {
		r, w := httptest.NewRequest("GET", "/api/v1/sessions", nil), httptest.NewRecorder()
		way(r)
		if s.Handler().ServeHTTP(w, r); w.Code != 200 {
			t.Errorf("%v %s: %d", r.Header, r.URL, w.Code)
		}
	}
	// Only the first person lets somebody in and takes somebody out. For herself she may.
	answer(t, s, token, "POST", "/api/v1/people/links", `{}`, 403, nil)
	answer(t, s, token, "POST", "/api/v1/people/links", `{"for":"`+his.Me.ID+`"}`, 403, nil)
	answer(t, s, token, "DELETE", "/api/v1/people/"+his.Me.ID, "", 403, nil)
	answer(t, s, token, "DELETE", "/api/v1/people/"+id, "", 403, nil)
	answer(t, s, token, "POST", "/api/v1/people/"+id+"/back", "", 403, nil)
	var link, forNew struct{ Code, ID string }
	answer(t, s, token, "POST", "/api/v1/people/links", `{"for":"me"}`, 201, &link)
	answer(t, s, firstToken, "POST", "/api/v1/people/links", `{}`, 201, &forNew)
	answer(t, s, token, "GET", "/api/v1/people", "", 200, &hers)
	if len(hers.Links) != 1 || hers.Links[0].ID != link.ID {
		t.Errorf("she sees the links %+v", hers.Links)
	}
	answer(t, s, token, "DELETE", "/api/v1/people/links/"+forNew.ID, "", 404, nil)
	var again struct{ Token, ID string }
	answer(t, s, "", "POST", "/api/v1/people/come-in", `{"code":"`+link.Code+`"}`, 201, &again)
	if again.ID != id || again.Token == token {
		t.Errorf("her other browser: %+v", again)
	}
	answer(t, s, "", "POST", "/api/v1/people/come-in", `{"code":"`+link.Code+`","name":"Eve"}`, 410, nil)

	answer(t, s, again.Token, "POST", "/api/v1/people/sign-out", "", 200, nil)
	answer(t, s, again.Token, "GET", "/api/v1/people", "", 401, nil)
	answer(t, s, token, "PATCH", "/api/v1/people/me", `{"name":"Grace H."}`, 200, nil)
	answer(t, s, firstToken, "GET", "/api/v1/people", "", 200, &his)
	if his.People[1].Shown != "Grace H." {
		t.Errorf("%+v", his.People)
	}
	// Signing out does nothing to the token of the first person: it is in a file, and nowhere else.
	answer(t, s, firstToken, "POST", "/api/v1/people/sign-out", "", 200, nil)
	answer(t, s, firstToken, "DELETE", "/api/v1/people/"+his.Me.ID, "", 409, nil)
	answer(t, s, firstToken, "DELETE", "/api/v1/people/"+id, "", 200, nil)
	answer(t, s, token, "GET", "/api/v1/people", "", 401, nil)
}

// What somebody has open ends when they are taken out, and at nobody else.
func TestWhatIsOpenEndsWithThePerson(t *testing.T) {
	s, _, _ := bareServer(t)
	comesIn := onAPC(t, s)
	server := httptest.NewServer(s.Handler())
	t.Cleanup(server.Close) // after what is open there is closed
	token, id := comesIn("Grace")
	stays, alan := comesIn("Alan")
	b, _ := json.Marshal(map[string]any{"name": "ann", "agent": "sovereign-shell", "team": "shop", "cwd": t.TempDir()})
	answer(t, s, firstToken, "POST", "/api/v1/sessions", string(b), 201, nil)
	t.Cleanup(func() { _ = s.rt.Stop("ann") })
	for _, who := range []string{id, alan} {
		if err := s.rt.Rights().Let("shop", rights.Who{Person: who, May: rights.Looks}); err != nil {
			t.Fatal(err)
		}
	}
	stream := func(token string) *bufio.Reader {
		resp, err := http.Get(server.URL + "/api/v1/events/stream?token=" + token)
		if err != nil || resp.StatusCode != 200 {
			t.Fatal(resp, err)
		}
		t.Cleanup(func() { _ = resp.Body.Close() })
		return bufio.NewReader(resp.Body)
	}
	socket := func(token string) *websocket.Conn {
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/api/v1/sessions/ann/attach?token="+token, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	ends := func(what string, read func() error, want bool) {
		t.Helper()
		over := make(chan error, 1)
		go func() {
			for {
				if err := read(); err != nil {
					over <- err
					return
				}
			}
		}()
		select {
		case <-over:
			if !want {
				t.Errorf("%s ended", what)
			}
		case <-time.After(map[bool]time.Duration{true: 10 * time.Second, false: 500 * time.Millisecond}[want]):
			if want {
				t.Errorf("%s goes on", what)
			}
		}
	}
	hers, herSocket, his, hisSocket := stream(token), socket(token), stream(stays), socket(stays)
	line := func(from *bufio.Reader) func() error {
		return func() error { _, err := from.ReadString('\n'); return err }
	}
	message := func(from *websocket.Conn) func() error {
		return func() error { _, _, err := from.ReadMessage(); return err }
	}
	answer(t, s, firstToken, "DELETE", "/api/v1/people/"+id, "", 200, nil)
	ends("her stream", line(hers), true)
	ends("her terminal", message(herSocket), true)
	ends("his stream", line(his), false)
	ends("his terminal", message(hisSocket), false)
}

// atACompany is an Agenity behind the gate of a company.
func atACompany(t *testing.T, s *Server, names string) (issuer *issuertest.Issuer, comes func(subject string) string) {
	t.Helper()
	issuer, key := issuertest.New(t)
	known, err := people.Open(t.TempDir(), names)
	if err != nil {
		t.Fatal(err)
	}
	company, err := auth.NewOIDCProvider(issuer.URL, issuertest.Client, "")
	if err != nil {
		t.Fatal(err)
	}
	s.People, s.Company = known, company
	s.rt.KnowPeople(known)
	withBook(t, s)
	return issuer, func(subject string) string { return key.Sign(t, nil, issuer.Says(subject, nil)) }
}

func TestTwoPeopleOfACompany(t *testing.T) {
	s, _, _ := bareServer(t)
	issuer, comes := atACompany(t, s, "")
	me := func(token string) (id string, first, found bool) {
		var is struct {
			How   string
			Me    struct{ ID string }
			Found bool
		}
		answer(t, s, token, "GET", "/api/v1/people", "", 200, &is)
		if is.How != "company" {
			t.Errorf("%+v", is)
		}
		return is.Me.ID, is.Me.ID == s.People.First(), is.Found
	}
	ada, first, found := me(comes("ada"))
	if !first || !found {
		t.Error("the first who signs in: first", first, "is told", found)
	}
	grace, first, found := me(comes("grace"))
	if grace == ada || first || found {
		t.Error("the second:", grace, first, found)
	}
	answer(t, s, comes("grace"), "PATCH", "/api/v1/people/me", `{"read":true}`, 200, nil)
	if _, _, found = me(comes("ada")); !found {
		t.Error("somebody else has read it for her")
	}
	answer(t, s, comes("ada"), "PATCH", "/api/v1/people/me", `{"read":true}`, 200, nil)
	if _, _, found = me(comes("ada")); found {
		t.Error("she is told again")
	}
	answer(t, s, comes("ada"), "POST", "/api/v1/people/links", `{}`, 409, nil)
	answer(t, s, "", "POST", "/api/v1/people/come-in", `{"code":"x","name":"Eve"}`, 410, nil)

	// Taken out, with a sign-in that is good.
	answer(t, s, comes("ada"), "DELETE", "/api/v1/people/"+grace, "", 200, nil)
	if w := answer(t, s, comes("grace"), "GET", "/api/v1/people", "", 403, nil); !strings.Contains(w.Body.String(), "taken out") {
		t.Error(w.Body)
	}
	answer(t, s, comes("ada"), "POST", "/api/v1/people/"+grace+"/back", "", 200, nil)
	if again, _, _ := me(comes("grace")); again != grace {
		t.Error("she is another person now")
	}

	issuer.Away(true)
	if _, _, _ = me(comes("ada")); t.Failed() {
		t.Error("with the keys that are known")
	}
}

// Only the token in the one header says who somebody is.
func TestAForgedHeader(t *testing.T) {
	s, _, _ := bareServer(t)
	_, comes := atACompany(t, s, "ada")
	good := comes("ada")
	for what, header := range map[string]http.Header{
		"nothing":                      {},
		"the names of a gate":          ofAGate,
		"the sign-in token of a PC":    {"Authorization": {"Bearer " + firstToken}},
		"the old header":               {"X-Chepherd-Token": {good}},
		"a cookie":                     {"Cookie": {"chepherd_token=" + good}},
		"a token beside a good one":    {"Authorization": {"Bearer " + good, "Bearer x"}},
		"the access token of the gate": {"X-Forwarded-Access-Token": {good}},
		"another way to sign in":       {"Authorization": {"Basic " + good}},
	} {
		r, w := httptest.NewRequest("GET", "/api/v1/people?token="+good, nil), httptest.NewRecorder()
		r.Header = header.Clone()
		if s.Handler().ServeHTTP(w, r); w.Code != 401 {
			t.Errorf("%s: %d %s", what, w.Code, w.Body)
		}
	}
	// What the gate writes beside the token does not count either.
	r, w := httptest.NewRequest("GET", "/api/v1/people", nil), httptest.NewRecorder()
	r.Header = ofAGate.Clone()
	r.Header.Set("Authorization", "Bearer "+comes("grace"))
	if s.Handler().ServeHTTP(w, r); w.Code != 200 || !strings.Contains(w.Body.String(), `"shown":"Person grace"`) || strings.Contains(w.Body.String(), "Person ada") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if len(s.People.List()) != 2 {
		t.Errorf("%+v", s.People.List())
	}
}

// A browser behind the gate of a company is signed in by itself, whichever page asks. So another page is refused
// there as it is without any sign-in.
func TestAnotherPageBehindTheGateOfACompany(t *testing.T) {
	s, _, _ := bareServer(t)
	_, comes := atACompany(t, s, "")
	for what, header := range map[string]map[string]string{
		"another page":           {"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"},
		"a name over plain http": {"Origin": "http://agenity.example"},
	} {
		r, w := httptest.NewRequest("POST", "http://agenity.example/api/v1/people/links", strings.NewReader("{}")), httptest.NewRecorder()
		r.Header.Set("Authorization", "Bearer "+comes("ada"))
		for name, value := range header {
			r.Header.Set(name, value)
		}
		if s.Handler().ServeHTTP(w, r); w.Code != 403 {
			t.Errorf("%s: %d %s", what, w.Code, w.Body)
		}
	}
}

// Without a sign-in there is one person, as before, and nobody can be let in.
func TestOnePersonOnTheirOwnComputer(t *testing.T) {
	s, _, _ := bareServer(t)
	known, err := people.Open(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	s.People = known
	var is struct {
		How string
		Me  struct{ First bool }
	}
	answer(t, s, "", "GET", "/api/v1/people", "", 200, &is)
	answer(t, s, "whatever", "GET", "/api/v1/sessions", "", 200, nil)
	if is.How != "alone" || !is.Me.First {
		t.Errorf("%+v", is)
	}
	answer(t, s, "", "POST", "/api/v1/people/links", `{}`, 409, nil)
	answer(t, s, "", "POST", "/api/v1/people/come-in", `{"code":"x","name":"Eve"}`, 410, nil)
}

// A phone acts as the person whose it is, and as nobody else.
func TestAPhoneActsAsItsPerson(t *testing.T) {
	s, _, _ := bareServer(t)
	_, grace := onAPC(t, s)("Grace")
	s.Phones = phonesOf(t, "")
	var who string
	h := s.asPhone(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who = askedBy(r.Context()).Person
		_, _ = io.WriteString(w, "{}")
	}))
	w := httptest.NewRecorder()
	if h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil)); w.Code != 403 || who != "" {
		t.Errorf("a phone that nobody knows: %d, as %q", w.Code, who)
	}
	if s.ownerOf(people.Phone, "old") != s.People.First() {
		t.Error("a phone from before belongs to somebody else than the first person")
	}
	if err := s.People.Own(people.Phone, "new", grace); err != nil || s.ownerOf(people.Phone, "new") != grace {
		t.Error("not hers", err)
	}
}
