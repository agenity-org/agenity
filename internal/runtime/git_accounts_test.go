package runtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// twoPeople is a git server at which each token is another person's.
func twoPeople(t *testing.T, logins map[string]string) (address string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		login, ok := logins[strings.TrimPrefix(r.Header.Get("Authorization"), "token ")]
		if !ok {
			http.Error(w, `{"message":"no"}`, http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 7, "login": login, "full_name": strings.ToUpper(login)})
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func connect(t *testing.T, state, address, token string) *GitProvider {
	t.Helper()
	p := &GitProvider{Kind: GitProviderGitea, RepoURL: address, Token: token}
	if err := ConnectGitProvider(t.Context(), state, p); err != nil {
		t.Fatal(err)
	}
	return p
}

func accountsOf(t *testing.T, state string) map[string]string {
	t.Helper()
	providers, err := LoadGitProviders(state)
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]string{}
	for _, p := range providers {
		all[p.ID] = p.Login + ":" + p.Token
	}
	return all
}

func areThese(t *testing.T, what string, got, want map[string]string) {
	t.Helper()
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	if string(g) != string(w) {
		t.Errorf("%s: %s, want %s", what, g, w)
	}
}

func TestTwoAccountsOfOneServerAreKept(t *testing.T) {
	_, state := bareRuntime(t)
	address := twoPeople(t, map[string]string{"a1": "ada", "a2": "ada", "b1": "bob"})
	server := "gitea:" + address
	// One of an earlier version, which does not say whose it is.
	if err := SaveGitProviders(state, []*GitProvider{{ID: server, Kind: GitProviderGitea, RepoURL: address, Token: "a1", DisplayName: address}}); err != nil {
		t.Fatal(err)
	}
	bob := connect(t, state, address+"/", "b1")
	areThese(t, "another person", accountsOf(t, state), map[string]string{server: "ada:a1", server + "#bob": "bob:b1"})
	if host := strings.TrimPrefix(address, "http://"); bob.Name() != "bob at "+host {
		t.Errorf("a person reads %q", bob.Name())
	}
	connect(t, state, address, "a2")
	areThese(t, "a new token of the same person", accountsOf(t, state), map[string]string{server: "ada:a2", server + "#bob": "bob:b1"})
}

// The token of the only account has ended: the new one is for that account, whose
// projects go on with it.
func TestANewTokenTakesThePlaceOfOneThatHasEnded(t *testing.T) {
	_, state := bareRuntime(t)
	address := twoPeople(t, map[string]string{"new": "ada"})
	if err := SaveGitProviders(state, []*GitProvider{{ID: "gitea:" + address, Kind: GitProviderGitea, RepoURL: address, Token: "ended"}}); err != nil {
		t.Fatal(err)
	}
	connect(t, state, address, "new")
	areThese(t, "the accounts", accountsOf(t, state), map[string]string{"gitea:" + address: "ada:new"})
}

func TestAProjectKeepsItsAccount(t *testing.T) {
	r, state := bareRuntime(t)
	server := twoPeople(t, map[string]string{"a1": "ada", "a2": "ada", "b1": "bob"})
	ada, bob := connect(t, state, server, "a1"), connect(t, state, server, "b1")
	address := server + "/o/r.git"
	dir := oldClone(t, state, SanitizeID(address), "[remote \"origin\"]\n\turl = "+address+"\n")
	first := func(want string) {
		t.Helper()
		env, value := r.prepareWorkspace(dir), ""
		if len(env) > 0 {
			_, value, _ = strings.Cut(env[0], "=")
		}
		if len(env) > 1 || value != want {
			t.Errorf("an agent in the project gets %q, want %q", env, want)
		}
	}
	if err := r.CloneRepository("", dir, address, "", "b1", true); err != nil {
		t.Fatal(err)
	}
	first("oauth2:b1")

	// An agent names the other account in the settings of its clone.
	config := filepath.Join(dir, ".git", "config")
	its := got(t, config)
	put(t, config, its+"[credential \""+server+"\"]\n\thelper = \""+ada.login().helper()+"\"\n")
	first("oauth2:b1")
	put(t, config, its)

	if accounts, err := r.Accounts(strings.TrimSuffix(address, ".git"), ""); err != nil || len(accounts) != 1 || accounts[0].ID != bob.ID {
		t.Errorf("the account that is asked is %+v, %v", accounts, err)
	}
	if list, err := r.Projects(); err != nil || len(list) != 1 || list[0].Address != address || list[0].Account != bob.ID {
		t.Errorf("the projects are %+v, %v", list, err)
	}

	asked := func(want ...string) {
		t.Helper()
		accounts, err := GitAccounts(state, address)
		var tokens []string
		for _, a := range accounts {
			tokens = append(tokens, a.Token)
		}
		if err != nil || !slices.Equal(tokens, want) {
			t.Errorf("the Board and the agents ask with %q, %v, want %q", tokens, err, want)
		}
	}
	asked("b1")

	// The same repository with the other account: beside it, not in its place.
	beside := r.ProjectDir(dir, ada)
	if beside != dir+"-ada" || r.ProjectDir(dir, bob) != dir {
		t.Errorf("the folders are %s and %s", beside, r.ProjectDir(dir, bob))
	}

	// Without its account the project gets nothing, and not the login of the other one.
	if err := DeleteGitProvider(state, bob.ID, ""); err != nil {
		t.Fatal(err)
	}
	asked()
	first("")
	if list, err := r.Projects(); err != nil || len(list) != 0 {
		t.Errorf("a project that cannot be opened is shown: %+v, %v", list, err)
	}
	if r.ProjectDir(dir, ada) != dir {
		t.Errorf("a project without an account gets a second folder")
	}

	// Connected again it has it back.
	connect(t, state, server, "b1")
	first("oauth2:b1")
	connect(t, state, server, "a2")
	first("oauth2:b1")
}

// Until 0.18.0 the settings of a clone said which account it has. At the first start
// after the update that is kept, and an agent changes nothing about it any more.
func TestACloneOfAnEarlierVersionKeepsItsAccount(t *testing.T) {
	r, state := bareRuntime(t)
	const server = "https://git.example.org"
	ada := &GitProvider{ID: "gitea:" + server, Kind: GitProviderGitea, RepoURL: server, Token: "a1"}
	bob := &GitProvider{ID: "gitea:" + server + "#2", Kind: GitProviderGitea, RepoURL: server, User: "bob", Token: "b1"}
	if err := SaveGitProviders(state, []*GitProvider{ada, bob}); err != nil {
		t.Fatal(err)
	}
	settings := func(p *GitProvider) string {
		return "[remote \"origin\"]\n\turl = " + server + "/o/r.git\n[credential \"" + server + "\"]\n\thelper =\n\thelper = \"" + p.login().helper() + "\"\n"
	}
	dir := oldClone(t, state, "clone", settings(bob))
	if err := CleanState(state); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, ".git", "config"), settings(ada))
	if env := r.prepareWorkspace(dir); len(env) != 1 || !strings.HasSuffix(env[0], "=bob:b1") {
		t.Errorf("an agent in the clone gets %q", env)
	}
	if list, err := r.Projects(); err != nil || len(list) != 0 {
		t.Errorf("an address that only the clone names is offered: %+v, %v", list, err)
	}

	// The server said meanwhile who bob is; then the account is removed.
	bob.Login = "bob"
	if err := SaveGitProviders(state, []*GitProvider{ada, bob}); err != nil {
		t.Fatal(err)
	}
	if err := DeleteGitProvider(state, bob.ID, ""); err != nil {
		t.Fatal(err)
	}
	if env := r.prepareWorkspace(dir); len(env) != 0 {
		t.Errorf("without its account an agent gets %q", env)
	}
}

// The commits in a project are made by the person of its account.
func TestTheCommitsAreThoseOfTheAccountOfTheProject(t *testing.T) {
	home := noPerson(t)
	r, state := bareRuntime(t)
	server := twoPeople(t, map[string]string{"a1": "ada", "b1": "bob"})
	connect(t, state, server, "a1")
	connect(t, state, server, "b1")
	address := server + "/o/r.git"
	dir := oldClone(t, state, "o-r", "[remote \"origin\"]\n\turl = "+address+"\n")
	if err := r.CloneRepository("", dir, address, "", "b1", true); err != nil {
		t.Fatal(err)
	}
	r.prepareIdentity(dir, home, "")
	if text := got(t, filepath.Join(dir, identityFile)); !strings.Contains(text, `name = "BOB"`) {
		t.Errorf("the commits are made by\n%s", text)
	}
}
