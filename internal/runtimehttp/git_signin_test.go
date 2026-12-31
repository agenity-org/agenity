package runtimehttp

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/discovery/signintest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

const publicHere = "https://agents.example.com"

// signInServer is a daemon whose installation brings a Git server with a client.
func signInServer(t *testing.T) (*Server, string, *signintest.Host) {
	t.Helper()
	h := signintest.New(t)
	h.Back, h.Secret = publicHere+gitSignInBack, "made-up"
	secret := filepath.Join(t.TempDir(), "secret")
	writeFile(t, secret, h.Secret+"\n")
	s, state := setupServer(t, h.Entry("company", secret))
	s.PublicURL = publicHere
	return s, state, h
}

// browser is one that a person has: it keeps the cookies of Agenity.
type browser map[string]*http.Cookie

func (b browser) goes(t *testing.T, s *Server, method, path, body string, more ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for _, c := range b {
		r.AddCookie(c)
	}
	for i := 0; i < len(more); i += 2 {
		r.Header.Set(more[i], more[i+1])
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, r)
	for _, c := range rec.Result().Cookies() {
		if b[c.Name] = c; c.MaxAge < 0 {
			delete(b, c.Name)
		}
	}
	return rec
}

// begins presses Connect and returns the page of the Git server.
func (b browser) begins(t *testing.T, s *Server, from string) string {
	t.Helper()
	rec := b.goes(t, s, http.MethodPost, "/api/v1/git-accounts/sign-in", `{"server":"company","from":"`+from+`"}`, "Origin", publicHere, "Sec-Fetch-Site", "same-origin")
	var said struct{ Address, Error string }
	if err := json.Unmarshal(rec.Body.Bytes(), &said); err != nil || rec.Code != http.StatusOK || said.Address == "" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return said.Address
}

// comesBack is the Git server that sends the browser to an address of Agenity, and returns
// where that sends it on to.
func (b browser) comesBack(t *testing.T, s *Server, to string) string {
	t.Helper()
	rec := b.goes(t, s, http.MethodGet, strings.TrimPrefix(to, publicHere), "", "Sec-Fetch-Site", "cross-site", "Sec-Fetch-Mode", "navigate")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return rec.Header().Get("Location")
}

func accountsNow(t *testing.T, state string) []*runtime.GitProvider {
	t.Helper()
	all, err := runtime.LoadGitProviders(state)
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestAPersonSignsInAtTheirGitServer(t *testing.T) {
	s, state, h := signInServer(t)
	s.AuthToken = "made-up" // of the page; the Git server does not send it
	if rec := (browser{}).goes(t, s, http.MethodPost, "/api/v1/git-accounts/sign-in", `{"server":"company"}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("a stranger begins: %d %s", rec.Code, rec.Body)
	}
	s.AuthToken = ""
	if servers := theSetup(t, s).Git.Servers; len(servers) != 1 || !servers[0].SignIn {
		t.Fatalf("the setup offers %+v", servers)
	}
	ada := browser{}
	page := ada.begins(t, s, "setup")
	if c := ada["__Host-agenity-git-sign-in"]; c == nil || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 600 || c.Path != "/" || strings.Contains(page, c.Value) {
		t.Errorf("the cookie is %+v", c)
	}
	back, wrong := h.Agree(t, page)
	if wrong != "" {
		t.Fatal(wrong)
	}
	if got := h.Asked().Get("scope"); got != "read:organization write:issue write:repository write:user" {
		t.Errorf("it asks for %q", got)
	}
	if !strings.HasPrefix(back, publicHere+"/api/v1/git-accounts/callback?") {
		t.Errorf("the Git server sends back to %s", back)
	}
	s.AuthToken = "made-up"
	kept := maps.Clone(ada)
	if to := ada.comesBack(t, s, back); to != "/app/?setup=git&git=connected" {
		t.Errorf("the browser goes on to %s", to)
	}
	s.AuthToken = ""
	if len(ada) != 0 {
		t.Errorf("the browser keeps %v", ada)
	}
	if a := accountsNow(t, state); len(a) != 1 || a[0].Login != "ada" || !a[0].SignedIn() {
		t.Fatalf("the accounts are %+v", a)
	}
	if a := theSetup(t, s).Git.Accounts; len(a) != 1 || a[0].Login != "ada" || !a[0].SignIn || a[0].Ended {
		t.Errorf("the setup shows %+v", a)
	}
	for _, path := range []string{"/api/v1/setup", "/api/v1/git-providers"} {
		if body := call(t, s, http.MethodGet, path, "").Body.String(); strings.Contains(body, "leakme") || strings.Contains(body, "made-up") || strings.Contains(body, "cipher") {
			t.Errorf("%s answers %s", path, body)
		}
	}
	// The same address again: in this browser, in another one, and in one that keeps the cookie.
	for what, b := range map[string]browser{"the same browser": ada, "another one": {}, "one with the cookie": kept} {
		if to := b.comesBack(t, s, back); !strings.HasSuffix(to, "&git=again") {
			t.Errorf("a second time in %s: %s", what, to)
		}
	}

	// What the page does with the account goes through the same token, also when it has ended.
	a := accountsNow(t, state)[0]
	a.SignIn.Ends = time.Now()
	if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{a}); err != nil {
		t.Fatal(err)
	}
	if rec := call(t, s, http.MethodGet, "/api/v1/discovery/?token-id="+url.QueryEscape(a.ID), ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ada/demo") {
		t.Errorf("the repositories: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, s, http.MethodPost, "/api/v1/repositories", `{"account":"`+a.ID+`","name":"new"}`); rec.Code != http.StatusCreated {
		t.Errorf("a new repository: %d %s", rec.Code, rec.Body)
	}
	s.Scribe = board.NewScribe(state, someLog(t), func(string) map[int]ledger.By { return nil })
	if rec := call(t, s, http.MethodGet, "/api/v1/kanban?repo="+url.QueryEscape(h.Repository()), ""); rec.Code != http.StatusOK || h.Renewals() != 1 {
		t.Errorf("the Board: %d %s after %d renewals", rec.Code, rec.Body, h.Renewals())
	}
	if env := strings.Join(s.gitAccess(a.ID, nil), " "); strings.Contains(env, "leakme") {
		t.Errorf("an agent gets %s", env)
	}

	// She takes it back at the Git server.
	h.TakeBack()
	a = accountsNow(t, state)[0]
	a.SignIn.Ends = time.Now()
	if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{a}); err != nil {
		t.Fatal(err)
	}
	s.Scribe = board.NewScribe(state, someLog(t), func(string) map[int]ledger.By { return nil }) // one that knows nothing yet
	for _, path := range []string{"/api/v1/kanban?repo=" + url.QueryEscape(h.Repository()), "/api/v1/discovery/?token-id=" + url.QueryEscape(a.ID)} {
		if rec := call(t, s, http.MethodGet, path, ""); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Sign in there again") {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	if a := theSetup(t, s).Git.Accounts; len(a) != 1 || !a[0].Ended {
		t.Errorf("the setup shows %+v", a)
	}
	// And signs in again, from the settings.
	back, _ = h.Agree(t, ada.begins(t, s, "settings"))
	if to := ada.comesBack(t, s, back); to != "/app/?settings=accounts&git=connected" || len(accountsNow(t, state)) != 1 || accountsNow(t, state)[0].SignIn.Ended {
		t.Errorf("after a new sign-in: %s, %+v", to, accountsNow(t, state))
	}
}

func TestASignInThatIsNotTheOneThatBegan(t *testing.T) {
	s, state, h := signInServer(t)
	good := func(b browser) (back *url.URL) {
		t.Helper()
		address, wrong := h.Agree(t, b.begins(t, s, "setup"))
		back, err := url.Parse(address)
		if err != nil || wrong != "" {
			t.Fatal(wrong, err)
		}
		return back
	}
	with := func(back *url.URL, name, value string) string {
		q := back.Query()
		q.Set(name, value)
		return back.Path + "?" + q.Encode()
	}
	ada, eve := browser{}, browser{}
	hers, other := good(ada), good(eve)
	late := good(browser{})
	for what, to := range map[string]string{
		"no cookie":                 (browser{}).comesBack(t, s, hers.String()),
		"the sign-in of eve":        ada.comesBack(t, s, other.String()),
		"another state":             ada.comesBack(t, s, with(hers, "state", "x")),
		"no state":                  ada.comesBack(t, s, with(hers, "state", "")),
		"a page that eve sends her": ada.comesBack(t, s, with(hers, "state", other.Query().Get("state"))),
	} {
		if !strings.HasSuffix(to, "&git=again") {
			t.Errorf("%s: %s", what, to)
		}
	}
	// A sign-in of eve with a code of ada: the verifier does not fit.
	if to := eve.comesBack(t, s, with(other, "code", hers.Query().Get("code"))); !strings.HasSuffix(to, "&git=failed") {
		t.Errorf("a code from another sign-in: %s", to)
	}
	if to := eve.comesBack(t, s, other.String()); !strings.HasSuffix(to, "&git=again") {
		t.Errorf("and then her own: %s", to)
	}
	// Eleven minutes later.
	s.gitSignInsMu.Lock()
	for id, one := range s.gitSignIns {
		if one.state == late.Query().Get("state") {
			one.ends = time.Now().Add(-time.Minute)
			s.gitSignIns[id] = one
			ada["late"] = s.gitSignInCookie(id, 1)
		}
	}
	s.gitSignInsMu.Unlock()
	if to := (browser{"late": ada["late"]}).comesBack(t, s, late.String()); !strings.HasSuffix(to, "&git=again") {
		t.Errorf("a late one: %s", to)
	}
	delete(ada, "late")
	if a := accountsNow(t, state); len(a) != 0 {
		t.Errorf("connected is %+v", a)
	}
	// Nothing of that has cost ada her own.
	if to := ada.comesBack(t, s, hers.String()); !strings.HasSuffix(to, "&git=connected") {
		t.Errorf("her own at last: %s", to)
	}
}

func TestASignInThatDoesNotCome(t *testing.T) {
	s, state, h := signInServer(t)
	for what, how := range map[string]struct{ query, want string }{
		"she says no":                       {"error=access_denied&error_description=x&state=", "refused"},
		"the server cannot":                 {"error=server_error&state=", "failed"},
		"it sends an address for elsewhere": {"error=https://evil.example.com&git=connected&settings=//evil.example.com&state=", "failed"},
	} {
		ada := browser{}
		address, err := url.Parse(ada.begins(t, s, "//evil.example.com"))
		if err != nil {
			t.Fatal(err)
		}
		if to := ada.comesBack(t, s, gitSignInBack+"?"+how.query+address.Query().Get("state")); to != "/app/?settings=accounts&git="+how.want {
			t.Errorf("%s: %s", what, to)
		}
	}
	// A Gitea up to 1.22 sends somebody who says no back without a word.
	ada := browser{}
	ada.begins(t, s, "setup")
	if to := ada.comesBack(t, s, gitSignInBack); to != "/app/?setup=git&git=refused" {
		t.Errorf("without a word: %s", to)
	}
	// The host says yes, and then does not answer.
	back, _ := h.Agree(t, ada.begins(t, s, "setup"))
	h.Silent(true)
	if to := ada.comesBack(t, s, back); to != "/app/?setup=git&git=failed" {
		t.Errorf("without an answer: %s", to)
	}
	if a := accountsNow(t, state); len(a) != 0 {
		t.Errorf("connected is %+v", a)
	}
}

// The person closes the page when the server has given the pair already.
func TestABrowserThatGoesAwayInTheMiddle(t *testing.T) {
	s, state, h := signInServer(t)
	ada := browser{}
	back, _ := h.Agree(t, ada.begins(t, s, "setup"))
	ctx, gone := context.WithCancel(t.Context())
	h.First = func(string) { gone() }
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, strings.TrimPrefix(back, publicHere), nil)
	for _, c := range ada {
		r.AddCookie(c)
	}
	s.Handler().ServeHTTP(httptest.NewRecorder(), r)
	if a := accountsNow(t, state); len(a) != 1 {
		t.Errorf("connected is %+v", a)
	}
}

func TestWhereNobodyCanSignIn(t *testing.T) {
	s, _, _ := signInServer(t)
	refused := func(what, status, words string, header ...string) {
		t.Helper()
		rec := (browser{}).goes(t, s, http.MethodPost, "/api/v1/git-accounts/sign-in", `{"server":"company"}`, header...)
		if rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), words) || len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s: %d %s", what, rec.Code, rec.Body)
		}
	}
	refused("at another address", "", "Open Agenity there", "Origin", "http://10.0.0.7:8080", "X-Forwarded-Host", "10.0.0.7:8080")
	s.PublicURL = ""
	refused("without the public address", "", "with a token", "X-Forwarded-Host", "agents.example.com", "X-Forwarded-Proto", "https")
	if servers := theSetup(t, s).Git.Servers; len(servers) != 1 || servers[0].SignIn {
		t.Errorf("without the public address the setup offers %+v", servers)
	}
	s.PublicURL = publicHere
	const entry = "version: agenity.org/v1\nkind: git\nid: company\nserver: gitea\naddress: https://git.example.com\n"
	ofTheInstallation(t, entry+"client_id: agenity\nclient_secret_file: /nowhere/secret\n")
	refused("without the secret", "", "not set up right")
	ofTheInstallation(t, entry)
	refused("without a client", "", "with a token")
	ofTheInstallation(t, entry+"client_id_file: /nowhere/id\n")
	refused("before the installation has its ID", "", "with a token")
	ofTheInstallation(t, strings.Replace(entry, "gitea", "github", 1)+"client_id: agenity\n")
	refused("at GitHub", "", "with a token")
}

func TestThePublicAddress(t *testing.T) {
	for text, want := range map[string]string{
		"": "", "https://agents.example.com": "https://agents.example.com", " https://Agents.example.com:443/ ": "https://agents.example.com",
		"http://localhost:8080": "http://localhost:8080", "http://10.0.0.7:80": "http://10.0.0.7",
	} {
		if got, err := PublicAddress(text); err != nil || got != want {
			t.Errorf("%q is %q, %v", text, got, err)
		}
	}
	for _, text := range []string{"agents.example.com", "ftp://agents.example.com", "https://", "https://agents.example.com/app", "https://a:b@agents.example.com", "https://agents.example.com?x=1", "https://agents.example.com#x"} {
		if got, err := PublicAddress(text); err == nil {
			t.Errorf("%q is %q", text, got)
		}
	}
	// Over plain http, as on a machine of one's own, a browser takes no cookie that is Secure.
	s := &Server{PublicURL: "http://localhost:8080"}
	if c := s.gitSignInCookie("x", 1); c.Secure || strings.HasPrefix(c.Name, "__Host-") || !c.HttpOnly {
		t.Errorf("the cookie is %+v", c)
	}
	_ = os.Unsetenv("CHEPHERD_PUBLIC_URL")
}
