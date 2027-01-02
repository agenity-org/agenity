package runtimehttp

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/forge/forgetest"
	"github.com/agenity-org/agenity/internal/forge/gitapp/gitapptest"
	"github.com/agenity-org/agenity/internal/runtime"
)

// asks presses "Connect GitHub" and returns what the browser would post to GitHub.
func (b browser) asks(t *testing.T, s *Server, here, body string) (action, manifest, state string) {
	t.Helper()
	rec := b.goes(t, s, http.MethodPost, "/api/v1/git-apps", body, "Origin", here, "Sec-Fetch-Site", "same-origin")
	var said struct{ Action, Manifest string }
	if err := json.Unmarshal(rec.Body.Bytes(), &said); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	action, state, _ = strings.Cut(said.Action, "?state=")
	return action, said.Manifest, state
}

func theApps(t *testing.T, s *Server) []runtime.AppSeen {
	t.Helper()
	rec := call(t, s, http.MethodPost, "/api/v1/git-apps/look", `{"wanted":true}`)
	var said struct{ Apps []runtime.AppSeen }
	if err := json.Unmarshal(rec.Body.Bytes(), &said); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return said.Apps
}

const onLocalhost = "http://localhost:8080"

// A person connects an organization, as they do it: two pages of GitHub, and no key.
func TestAPersonConnectsGitHub(t *testing.T) {
	s, state := setupServer(t, "")
	h := gitapptest.New(t)
	h.Make("acme/shop")
	h.Make("acme/bank")
	ada := browser{}
	body := `{"server":"` + h.URL + `","organization":"acme","from":"setup"}`

	s.AuthToken = "made-up"
	if rec := (browser{}).goes(t, s, http.MethodPost, "/api/v1/git-apps", body, "Origin", onLocalhost, "Sec-Fetch-Site", "same-origin"); rec.Code != http.StatusUnauthorized {
		t.Errorf("a stranger begins: %d %s", rec.Code, rec.Body)
	}
	s.AuthToken = ""
	if rec := ada.goes(t, s, http.MethodPost, "/api/v1/git-apps", body, "Origin", "https://evil.example", "Sec-Fetch-Site", "cross-site"); rec.Code != http.StatusForbidden {
		t.Errorf("another page begins, and GitHub would send the code there: %d %s", rec.Code, rec.Body)
	}
	if rec := ada.goes(t, s, http.MethodPost, "/api/v1/git-apps", body); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a program that has no address begins: %d %s", rec.Code, rec.Body)
	}
	action, manifest, word := ada.asks(t, s, onLocalhost, body)
	if c := ada["agenity-git-app"]; c == nil || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 3600 || strings.Contains(manifest+word, c.Value) {
		t.Errorf("the cookie is %+v", c)
	}
	back, err := h.Create(action, manifest, word)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(back, onLocalhost+gitAppMade+"?") {
		t.Errorf("GitHub sends back to %s", back)
	}
	path := strings.TrimPrefix(back, onLocalhost)

	// Somebody else gives their code to a person, to have the work of the person in their account.
	for what, b := range map[string]browser{"another browser": {}, "a browser that began nothing": {"agenity-git-app": {Name: "agenity-git-app", Value: "x"}}} {
		for _, at := range []string{path, strings.Replace(path, "state="+word, "state=", 1), gitAppMade + "?code=x"} {
			if to := b.comesBack(t, s, at); !strings.HasSuffix(to, "&git=again") {
				t.Errorf("%s at %s goes on to %s", what, at, to)
			}
		}
	}
	if to := ada.comesBack(t, s, strings.Replace(path, "state=", "state=x", 1)); !strings.HasSuffix(to, "&git=again") {
		t.Errorf("with a wrong word: %s", to)
	}
	if n := len(accountsNow(t, state)); n != 0 {
		t.Fatalf("there are %d accounts", n)
	}

	s.AuthToken = "made-up" // the browser that comes from GitHub does not send it
	choose := ada.comesBack(t, s, path)
	if !strings.HasPrefix(choose, h.URL+"/github-apps/agenity-acme-") || !strings.HasSuffix(choose, "/installations/new") {
		t.Fatalf("the person chooses the repositories at %s", choose)
	}
	if again := ada.comesBack(t, s, path); again != choose {
		t.Errorf("the same address once more leads to %s", again)
	}
	s.AuthToken = ""
	slug := strings.TrimSuffix(strings.TrimPrefix(choose, h.URL+"/github-apps/"), "/installations/new")
	if apps := theApps(t, s); len(apps) != 1 || len(apps[0].Trouble) != 1 || apps[0].Trouble[0].Kind != "away" {
		t.Errorf("made and not installed: %+v", apps)
	}
	if to := ada.comesBack(t, s, strings.TrimPrefix(h.Install(slug, "acme/shop"), onLocalhost)); to != "/app/?setup=git&git=app" {
		t.Errorf("after the choice the browser goes on to %s", to)
	}
	if to := (browser{}).comesBack(t, s, gitAppSeen+"?installation_id=666&setup_action=update"); to != "/app/?settings=accounts&git=app" {
		t.Errorf("a week later the browser goes on to %s", to)
	}
	apps := theApps(t, s)
	if len(apps) != 1 || apps[0].Owner != "acme" || len(apps[0].Trouble) != 0 || len(apps[0].Repositories) != 1 || apps[0].Repositories[0].Path != "acme/shop" {
		t.Fatalf("the page shows %+v", apps)
	}
	if a := theSetup(t, s).Git; len(a.Accounts) != 1 || !a.Accounts[0].App || !a.Done || a.Default != apps[0].ID {
		t.Errorf("the setup shows %+v", a)
	}

	// The choice of a project has what the App reaches, and a new one is made at GitHub.
	list := call(t, s, http.MethodGet, "/api/v1/repositories", "").Body.String()
	at := call(t, s, http.MethodGet, "/api/v1/discovery/?action=repos&token-id="+url.QueryEscape(apps[0].ID), "")
	if !strings.Contains(list+at.Body.String(), "acme/shop") || strings.Contains(list+at.Body.String(), "acme/bank") {
		t.Errorf("one can choose from %s and %d %s", list, at.Code, at.Body)
	}
	if rec := call(t, s, http.MethodPost, "/api/v1/repositories", `{"account":"`+apps[0].ID+`","name":"new-one"}`); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), h.URL+"/new?name=new-one") {
		t.Errorf("a new project: %d %s", rec.Code, rec.Body)
	}

	// Neither the key nor a code is in an answer.
	key := strings.Split(h.Key(slug), "\n")[1]
	for _, path := range []string{"/api/v1/setup", "/api/v1/git-providers", "/api/v1/git-apps", "/api/v1/repositories"} {
		if body := call(t, s, http.MethodGet, path, "").Body.String(); strings.Contains(body, key) || strings.Contains(body, "cipher") || strings.Contains(body, "BEGIN") {
			t.Errorf("%s answers %s", path, body)
		}
	}
	if rec := call(t, s, http.MethodPatch, "/api/v1/git-apps", `{"id":"`+apps[0].ID+`","workflows":true}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"workflows":true`) {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if rec := call(t, s, http.MethodDelete, "/api/v1/git-providers/?id="+url.QueryEscape(apps[0].ID), ""); rec.Code != http.StatusOK || len(accountsNow(t, state)) != 0 {
		t.Errorf("taken out: %d %s", rec.Code, rec.Body)
	}
}

// GitHub does not answer just when the person comes back. The App is there already, and nobody has to
// make another one.
func TestGitHubIsSilentWhenThePersonComesBack(t *testing.T) {
	s, state := setupServer(t, "")
	h := gitapptest.New(t)
	ada := browser{}
	action, manifest, word := ada.asks(t, s, onLocalhost, `{"server":"`+h.URL+`"}`)
	back, err := h.Create(action, manifest, word)
	if err != nil {
		t.Fatal(err)
	}
	h.Silent(true)
	if to := ada.comesBack(t, s, strings.TrimPrefix(back, onLocalhost)); to != "/app/?settings=accounts&git=silent" {
		t.Errorf("the browser goes on to %s", to)
	}
	h.Silent(false)
	if to := (browser{}).comesBack(t, s, gitAppMade); !strings.HasSuffix(to, "git=again") {
		t.Errorf("another browser tries again: %s", to)
	}
	if to := ada.comesBack(t, s, gitAppMade); !strings.HasSuffix(to, "/installations/new") || len(accountsNow(t, state)) != 1 {
		t.Errorf("tried again, the browser goes on to %s", to)
	}
}

func TestWhatGitHubCannotBeAskedFor(t *testing.T) {
	forgetest.Needs(t, "github")
	s, _ := setupServer(t, "")
	for body, words := range map[string]string{
		`{"server":"http://git.example.com"}`: "over https://", `{"organization":"acme/x"}`: "not the name of an organization", `{"server":"ftp://x"}`: "not the address",
	} {
		if rec := (browser{}).goes(t, s, http.MethodPost, "/api/v1/git-apps", body, "Origin", onLocalhost, "Sec-Fetch-Site", "same-origin"); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), words) {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	action, _, _ := browser{}.asks(t, s, onLocalhost, `{"organization":" @acme "}`)
	if action != "https://github.com/organizations/acme/settings/apps/new" {
		t.Errorf("it is made at %s", action)
	}
}

// A project with an App: an agent has its clone, the Board reads as an agent, a person and Agenity write
// as Agenity, and no other token of this computer is used.
func TestAProjectWithAnApp(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "leakme")
	s, state := setupServer(t, "")
	h := gitapptest.New(t)
	h.Git = t.TempDir()
	h.Make("acme/shop")
	bare := filepath.Join(h.Git, "acme", "shop.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", "-b", "main", bare).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	ada := browser{}
	action, manifest, word := ada.asks(t, s, onLocalhost, `{"server":"`+h.URL+`","organization":"acme"}`)
	back, err := h.Create(action, manifest, word)
	if err != nil {
		t.Fatal(err)
	}
	slug := strings.Split(ada.comesBack(t, s, strings.TrimPrefix(back, onLocalhost)), "/")[4]
	h.Install(slug)
	id := theApps(t, s)[0].ID

	dir, err := s.resolveProviderCwd(t.Context(), id, "", h.Address("acme/shop"))
	if err != nil || !strings.HasPrefix(dir, state) {
		t.Fatalf("%s, %v", dir, err)
	}
	h.Forget()
	b, err := board.Open(state, h.Address("acme/shop"))
	if err != nil {
		t.Fatal(err)
	}
	if err := (board.Rounds{StateDir: state}).Say(t.Context(), h.Address("acme/shop"), strings.Repeat("a", 40), "success", "All is well."); err != nil {
		t.Errorf("Agenity cannot say how a commit is: %v", err)
	}
	seen := h.Seen()
	if !slices.ContainsFunc(seen, func(r string) bool { return strings.Contains(r, slug+" POST /api/v3/repos/acme/shop/statuses/") }) {
		t.Errorf("GitHub was asked for %q", seen)
	}
	if h.Asked()["nobody"]+h.Asked()["other"] != 0 {
		t.Errorf("somebody asked with something else: %q", seen)
	}
	// Agenity has a login of its own there, and all the same GitHub is not its server: agents merge
	// themselves, and no main branch gets a rule.
	before := len(h.Seen())
	if err := (board.Rounds{StateDir: state}).Guard(t.Context(), h.Address("acme/shop"), "main", true); err != nil || b.Merges() || len(h.Seen()) != before {
		t.Errorf("Agenity merges there for agents: %v, %v, GitHub was asked for %q", b.Merges(), err, h.Seen()[before:])
	}
	h.Limit(slug, time.Now().Add(time.Minute))
	if _, _, err := b.List(t.Context(), "open"); err == nil || strings.Contains(err.Error(), "token") {
		t.Errorf("at its limit the Board says %v", err)
	}
}
