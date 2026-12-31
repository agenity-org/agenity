package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// What 0.36.0 does with the files in the state folder, as it stands there (git show v0.36.0:internal/runtime/git_accounts.go,
// git_login.go, git_elsewhere.go): it knows no Apps, and writes a file again without what it does not know.
type project0360 struct {
	Address  string         `json:"address,omitempty"`
	Used     time.Time      `json:"used,omitzero"`
	Accounts []boundAccount `json:"accounts"`
}

type farRun0360 struct {
	Repo      string       `json:"repo,omitempty"`
	Account   boundAccount `json:"account,omitzero"`
	NoAccount bool         `json:"no_account,omitempty"`
}

func projects0360(t *testing.T, state string) map[string]*project0360 {
	t.Helper()
	b, err := os.ReadFile(projectsPath(state))
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]*project0360{}
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	return all
}

func tokens0360(state string) []gitLogin {
	return slices.DeleteFunc(gitLogins(state), func(l gitLogin) bool { return l.password == "" })
}

func (p *project0360) loginOf(logins []gitLogin, address string) (gitLogin, bool) {
	if p != nil {
		server := GitServer(address)
		if i := slices.IndexFunc(p.Accounts, func(b boundAccount) bool { return b.Server == server }); i >= 0 {
			b := p.Accounts[i]
			j := slices.IndexFunc(logins, func(l gitLogin) bool { return l.id == b.ID && b.is(l) })
			if j < 0 {
				j = slices.IndexFunc(logins, b.is)
			}
			if j >= 0 {
				return logins[j], true
			}
			if b.Login != "" {
				return gitLogin{}, false
			}
		}
	}
	return chooseLogin(logins, address, "")
}

func (run farRun0360) login(logins []gitLogin) (gitLogin, bool) {
	login, has := (&project0360{Accounts: []boundAccount{run.Account}}).loginOf(logins, run.Repo)
	return login, has && !run.NoAccount && run.Account.is(login)
}

// A person goes back to the version before: every project works with their token again, also one that they opened with
// the App, and so does an agent on another computer. When they come back, the App has them all as before.
func TestTheWayBackFromAnApp(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/moved", "acme/begun", "acme/bank")
	moved, begun := h.Address("acme/moved"), h.Address("acme/begun")
	token := workWithAToken(t, r, h.URL, moved)
	id, slug := connects(t, state, h, "acme")
	h.Install(slug, "acme/moved", "acme/begun", "acme/bank")
	looksAgain(t, state)
	account := theApp(t, state, id)
	if err := r.CloneSignedIn("", WorkspaceDir(state, begun), begun, account); err != nil {
		t.Fatal(err)
	}
	runs := map[string]*farRun{}
	for _, address := range []string{moved, begun, h.Address("acme/bank")} {
		run := &farRun{Repo: WithoutUser(address)}
		run.Account, run.App = r.farAccounts(SpawnSpec{RepoURL: address, GitProvider: id})
		runs[address] = run
	}
	withTheApp := func(when string) {
		t.Helper()
		if list := must1(r.Projects())(t); len(list) != 2 || list[0].Account != id || list[1].Account != id {
			t.Errorf("%s: the projects are %+v", when, list)
		}
		for address, run := range runs {
			if l, has := r.farLogin(run); !has || l.id != id {
				t.Errorf("%s: an agent elsewhere at %s has %q", when, address, l.id)
			}
		}
		if givesTheToken(r, WorkspaceDir(state, moved)) || givesTheToken(r, WorkspaceDir(state, begun)) {
			t.Errorf("%s: an agent has the token", when)
		}
	}
	withTheApp("at first")

	before := projects0360(t, state)
	for _, address := range []string{moved, begun} {
		p := before[filepath.Base(WorkspaceDir(state, address))]
		if l, has := p.loginOf(tokens0360(state), address); !has || l.password != wideToken {
			t.Errorf("the version before has no login for %s: %+v", address, p)
		}
	}
	for address, run := range runs {
		var was farRun0360
		if err := json.Unmarshal(must1(json.Marshal(run))(t), &was); err != nil {
			t.Fatal(err)
		}
		if l, has := was.login(tokens0360(state)); !has || l.id != token.ID {
			t.Errorf("the version before has no login for an agent elsewhere at %s: %+v", address, was)
		}
	}

	// It writes the list again, with the token that it took.
	for _, p := range before {
		if len(p.Accounts) == 0 {
			p.Accounts = []boundAccount{{GitServer(p.Address), token.ID, token.Login, ""}}
		}
	}
	if err := os.WriteFile(projectsPath(state), must1(json.Marshal(before))(t), 0o600); err != nil {
		t.Fatal(err)
	}
	looksAgain(t, state)
	withTheApp("after the way back and forth")
	if err := DeleteGitProvider(state, id, ""); err != nil {
		t.Fatal(err)
	}
	if !givesTheToken(r, WorkspaceDir(state, moved)) || !givesTheToken(r, WorkspaceDir(state, begun)) {
		t.Error("the App was taken out, and a project does not go on with its token")
	}
}

// Without a token there is nothing to go back to, and the version before says of the project that it has no account.
func TestTheWayBackWithoutAToken(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop")
	address := h.Address("acme/shop")
	id, slug := connects(t, state, h, "acme")
	h.Install(slug, "acme/shop")
	looksAgain(t, state)
	if err := r.CloneSignedIn("", WorkspaceDir(state, address), address, theApp(t, state, id)); err != nil {
		t.Fatal(err)
	}
	for _, p := range projects0360(t, state) {
		if l, has := p.loginOf(tokens0360(state), address); has {
			t.Errorf("it has %s", l.id)
		}
	}
	if app, _ := r.farAccounts(SpawnSpec{RepoURL: address}); app.Server != "" {
		t.Errorf("an agent elsewhere would go on with %+v", app)
	}
	if list := must1(r.Projects())(t); len(list) != 1 || list[0].Account != id {
		t.Errorf("here the projects are %+v", list)
	}
}
