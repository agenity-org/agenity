package runtime

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

// gitOf are people with their Git accounts: "account": "person".
type gitOf struct {
	theyAre
	owns map[string]string
}

func (g gitOf) WhoseAccount(id string) string { return g.owns[id] }

// The App of an organization commits as nobody. In one clone work the agents of three people, and each commit has the name
// of the person whose work it is: not of who connected something last, and not of who started the last agent.
func TestACommitHasTheNameOfThePersonWhoseWorkItIs(t *testing.T) {
	noPerson(t)
	r, state := withContainers(t), ""
	state = r.stateDir
	h := aGitHub(t, "acme/shop")
	address := h.Address("acme/shop")
	token := func(login, name string, at time.Time) *GitProvider {
		return &GitProvider{ID: "github:" + h.URL + "#" + login, Kind: GitProviderGitHub, RepoURL: h.URL, Token: "ghp_" + login, Login: login, CommitName: name, CommitEmail: login + "@users.noreply.example.org", RegisteredAt: at}
	}
	ada, bob := token("ada", "Ada L.", time.Now().Add(-time.Hour)), token("bob", "Bob B.", time.Now())
	if err := SaveGitProviders(state, []*GitProvider{ada, bob}); err != nil {
		t.Fatal(err)
	}
	id, slug := connects(t, state, h, "acme")
	h.Install(slug, "acme/shop")
	looksAgain(t, state)
	r.KnowPeople(gitOf{theyAre{"": "Ada", "p-bob": "Bob", "p-carol": "Carol"}, map[string]string{bob.ID: "p-bob", id: "p-bob"}})

	dir := WorkspaceDir(state, address)
	put(t, filepath.Join(dir, ".git", "config"), origin(address))
	put(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	put(t, filepath.Join(dir, ".git", "objects", "KEEP"), "")
	put(t, filepath.Join(dir, ".git", "refs", "KEEP"), "")
	must1(prepareClone(state, dir, theApp(t, state, id).login()))(t)
	r.useProject(dir, address)
	homes := map[string]string{"": t.TempDir(), "p-bob": t.TempDir(), "p-carol": t.TempDir(), NoPerson: t.TempDir()}
	want := map[string]string{"": "Ada L. <ada@users.noreply.example.org>", "p-bob": "Bob B. <bob@users.noreply.example.org>",
		"p-carol": "Carol <agenity@localhost>", NoPerson: "Agenity <agenity@localhost>"}
	look := func(when string) {
		t.Helper()
		for person, home := range homes {
			r.prepareIdentity(dir, home, person)
		}
		for person, home := range homes { // all of them run now
			if who := commit(t, dir, home); who != want[person] {
				t.Errorf("%s: an agent of %q commits as %s, want %s", when, person, who, want[person])
			}
		}
	}
	look("with their tokens")
	for _, one := range []*GitProvider{ada, bob} {
		if err := r.DisconnectGit(one.ID); err != nil {
			t.Fatal(err)
		}
	}
	look("when the tokens are ended")
	if err := ForgetCommitName(state, "p-bob"); err != nil {
		t.Fatal(err)
	}
	want["p-bob"] = "Bob <agenity@localhost>"
	look("when Bob was taken out")
}

// An agent ends its login at GitHub, or a tool that tidies up does. The next one who asks gets another one.
func TestALoginThatWasEndedIsNotHandedOut(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop")
	id, slug := connects(t, state, h, "acme")
	h.Install(slug, "acme/shop")
	looksAgain(t, state)
	ada, _ := opens(t, r, h, "ada", "acme/shop", theApp(t, state, id))
	_, token, err := r.GitLoginFor(ada, h.URL)
	if err != nil {
		t.Fatal(err)
	}
	later := func() { // what GitHub said last is old
		appsMu.Lock()
		clear(knownOf(state, id).good)
		appsMu.Unlock()
	}
	later()
	if _, again, err := r.GitLoginFor(ada, h.URL); err != nil || again != token {
		t.Errorf("a good login is changed: %v", err)
	}
	h.Forget()
	if _, _, err := r.GitLoginFor(ada, h.URL); err != nil || len(h.Seen()) != 0 {
		t.Errorf("a moment later GitHub is asked again: %v, %v", h.Seen(), err)
	}

	req, _ := http.NewRequest(http.MethodDelete, h.URL+"/api/v3/installation/token", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatal(resp, err)
	}
	later()
	_, again, err := r.GitLoginFor(ada, h.URL)
	if at, _ := h.May(again); err != nil || at == nil {
		t.Errorf("the agent gets a dead login (the same: %v), %v", again == token, err)
	}
	h.Silent(true)
	later()
	if _, silent, err := r.GitLoginFor(ada, h.URL); err != nil || silent != again {
		t.Errorf("GitHub is silent, and the agent has no login: %v", err)
	}
	h.Silent(false)
}

// An App goes, and another one comes for the same organization. In between the repository was renamed, and another one has
// its name now: the project is where it was.
func TestANewAppKnowsWhichRepositoryIsMeant(t *testing.T) {
	for name, goes := range map[string]func(t *testing.T, state, id string, atGitHub func()){
		"deleted at GitHub":       func(_ *testing.T, _, _ string, atGitHub func()) { atGitHub() },
		"taken out by the person": func(t *testing.T, state, id string, _ func()) { must(t, DeleteGitProvider(state, id)) },
	} {
		t.Run(name, func(t *testing.T) {
			noPerson(t)
			r, state := bareRuntime(t)
			h := aGitHub(t, "acme/shop", "acme/other")
			id, slug := connects(t, state, h, "acme")
			h.Install(slug, "acme/shop", "acme/other")
			looksAgain(t, state)
			ada, _ := opens(t, r, h, "ada", "acme/shop", theApp(t, state, id))
			must(t, LetAgentsChangeWorkflows(state, id, true))
			h.Rename("acme/shop", "acme/store")
			h.Rename("acme/other", "acme/shop")
			goes(t, state, id, func() { h.Delete(slug) })
			id, slug = connects(t, state, h, "acme")
			h.Install(slug, "acme/shop", "acme/store")
			looksAgain(t, state)
			_, token, err := r.GitLoginFor(ada, h.URL)
			if at, _ := h.May(token); len(at) != 1 || at[0] != "acme/store" {
				t.Errorf("the project was acme/store, and its agent has a login for %v now, %v", at, err)
			}
			if may := appOf(t, state, id).Workflows; may != (name == "deleted at GitHub") {
				t.Errorf("agents may change workflows: %v", may)
			}
		})
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
