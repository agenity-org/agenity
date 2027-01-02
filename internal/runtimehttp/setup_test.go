package runtimehttp

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/forge/forgetest"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/vault"
)

// ofTheInstallation gives the installation a register with these entries.
func ofTheInstallation(t *testing.T, entries string) {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "here.yaml"), entries)
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	register.Changed()
	t.Cleanup(register.Changed)
}

// setupServer is a daemon on which nothing is set up yet, with a program that takes any
// source of models.
func setupServer(t *testing.T, entries string) (s *Server, state string) {
	t.Helper()
	s, _, state = bareServer(t)
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "opencode"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(bin, "opencode"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	ofTheInstallation(t, entries)
	v, err := vault.Open(filepath.Join(state, "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	s.Vault = v
	s.rt.SetVault(theVault{v})
	return s, state
}

// theVault is the vault as the runtime sees it (cmd/run.go).
type theVault struct{ *vault.Vault }

func (v theVault) ListByProvider(provider string) (all []runtime.VaultCredMeta) {
	for _, c := range v.ForUse(provider) {
		all = append(all, runtime.VaultCredMeta{ID: c.ID, Provider: c.Provider, Label: c.Label, EnvVar: c.EnvVar})
	}
	return all
}

// peopleHost is a Gitea on which several people may write into ada/demo.
type peopleHost struct {
	*gitHost
	pushes sync.Map // the name of a branch: who pushed it
}

func newPeopleHost(t *testing.T, people map[string]string) *peopleHost {
	t.Helper()
	h := &peopleHost{gitHost: newGitHost(t, "ada", "nobody has it")}
	backend := &cgi.Handler{
		Path: filepath.Join(gitIn(t, h.repo, "--exec-path"), "git-http-backend"),
		Env:  []string{"GIT_PROJECT_ROOT=" + filepath.Dir(filepath.Dir(h.repo)), "GIT_HTTP_EXPORT_ALL=1"},
	}
	ref := regexp.MustCompile(`refs/heads/([a-z-]+)`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.look()
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "token ")
		if _, password, ok := r.BasicAuth(); ok {
			token = password
		}
		who, known := people[token]
		switch {
		case !known:
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "sign in", http.StatusUnauthorized)
		case r.URL.Path == "/api/v1/user":
			_, _ = w.Write([]byte(`{"id":7,"login":"` + who + `"}`))
		case r.URL.Path == "/api/v1/user/orgs":
			_, _ = w.Write([]byte(`[]`))
		case r.URL.Path == "/api/v1/repos/search":
			_, _ = w.Write([]byte(`{"data":[{"name":"demo","full_name":"` + who + `/demo","owner":{"login":"` + who + `"}}]}`))
		default:
			if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git-receive-pack") {
				body, _ := io.ReadAll(r.Body)
				if m := ref.FindSubmatch(body); m != nil {
					h.pushes.Store(string(m[1]), who)
				}
				r.Body = io.NopCloser(bytes.NewReader(body))
			}
			backend.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	h.url = srv.URL
	return h
}

func theSetup(t *testing.T, s *Server) (v setupView) {
	t.Helper()
	rec := call(t, s, http.MethodGet, "/api/v1/setup", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return v
}

func missing(t *testing.T, s *Server, want ...string) setupView {
	t.Helper()
	v := theSetup(t, s)
	if !slices.Equal(v.Missing, want) || v.Done != (len(want) == 0) {
		t.Errorf("missing are %q, done %v, want %q", v.Missing, v.Done, want)
	}
	return v
}

func TestTheSetupOfANewInstallation(t *testing.T) {
	s, _ := setupServer(t, "")
	v := missing(t, s, "subscriptions", "git")
	if v.Finished || v.Voice.Listen.Voice != "browser" || !v.Places.Done || len(v.Git.Accounts) != 0 {
		t.Errorf("a new installation has %+v", v)
	}
	if i := slices.IndexFunc(v.Places.All, func(p setupPlace) bool { return p.Chosen }); i < 0 || v.Places.All[i].ID != "here" {
		t.Errorf("chosen is none of %+v", v.Places.All)
	}

	if rec := call(t, s, http.MethodPost, "/api/v1/vault", `{"provider":"deepseek-api","label":"mine","value":"made-up"}`); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	v = missing(t, s, "git")
	if len(v.Subscriptions.Accounts) != 1 || v.Subscriptions.Accounts[0].Label != "mine" || v.Subscriptions.Accounts[0].Installation {
		t.Errorf("the accounts are %+v", v.Subscriptions.Accounts)
	}
	h := boardtest.New(t, "github")
	h.Token = "x"
	if rec := saveAccount(t, s, "github", h.URL, "x"); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	v = missing(t, s)
	if len(v.Git.Accounts) != 1 || v.Git.Default != v.Git.Accounts[0].ID || v.Git.Accounts[0].Login == "" {
		t.Errorf("the Git accounts are %+v, the first one is %q", v.Git.Accounts, v.Git.Default)
	}
}

func TestWhatAPersonChoosesInTheSetup(t *testing.T) {
	const kubernetes = "version: agenity.org/v1\nkind: place\nid: cluster\nname: Our cluster\ntrust: checked\nready: true\n---\nversion: agenity.org/v1\nkind: place\nid: later\nname: The new cluster\ntrust: own\n"
	s, state := setupServer(t, kubernetes)
	wayTo(t, s, "cluster")
	if can := s.rt.Choices(runtime.Order{}).ForAgents().Places; len(can) != 1 || can[0].ID != "here" {
		t.Errorf("before a person chose, a lead can choose from %+v", can)
	}
	for body, words := range map[string]string{
		`{"places":[]}`:            "One place has to stay ticked",
		`{"places":["nowhere"]}`:   "no place",
		`{"places":["later"]}`:     "No agent runs at The new cluster yet",
		`{"places":["iogrid"]}`:    "no place", // its people come with an Agenity of their own
		`{"git_account":"x"}`:      "not connected",
		`{"places":["cluster",1]}`: "",
	} {
		if rec := call(t, s, http.MethodPut, "/api/v1/setup", body); rec.Code < 400 || !strings.Contains(rec.Body.String(), words) {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	if rec := call(t, s, http.MethodPut, "/api/v1/setup", `{"places":["cluster","cluster"]}`); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if can := s.rt.Choices(runtime.Order{}).ForAgents().Places; len(can) != 1 || can[0].ID != "cluster" {
		t.Errorf("a lead can choose from %+v", can)
	}
	if rec := call(t, s, http.MethodPut, "/api/v1/setup", `{"finished":true}`); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if got := s.rt.Setup(); !got.Finished || !slices.Equal(got.Places, []string{"cluster"}) {
		t.Errorf("kept is %+v", got)
	}
	if text, err := os.ReadFile(filepath.Join(state, "setup.json")); err != nil || !strings.Contains(string(text), "cluster") {
		t.Errorf("the file has %s, %v", text, err)
	}
}

// Models, Git server and place come with the installation: nobody has to say anything.
func TestAnInstallationThatBringsEverything(t *testing.T) {
	forgetest.Needs(t, "gitlab")
	h := newGitHost(t, "ada", leak)
	h.anyName = true
	keys := t.TempDir()
	writeFile(t, filepath.Join(keys, "git"), leak+"\n")
	writeFile(t, filepath.Join(keys, "models"), "made-up\n")
	s, state := setupServer(t, `version: agenity.org/v1
kind: git
id: company
name: Our Gitea
server: gitea
address: `+h.url+`
key_file: `+filepath.Join(keys, "git")+`
---
version: agenity.org/v1
kind: git
id: other
name: Our GitLab
server: gitlab
address: https://gitlab.example.com
client_id: agenity
---
version: agenity.org/v1
kind: provider
id: house
name: Our models
account: house-api
offers: {openai-chat: "https://models.example.com/v1"}
key_file: `+filepath.Join(keys, "models")+`
models: [{id: big, leads: true}]
---
version: agenity.org/v1
kind: place
id: cluster
name: Our cluster
trust: own
ready: true
`)
	wayTo(t, s, "cluster")
	s.PublicURL = publicHere
	v := missing(t, s)
	if a := v.Subscriptions.Accounts; len(a) != 1 || !a[0].Installation || a[0].Name != "Our models" {
		t.Errorf("the models: %+v", a)
	}
	if a := v.Git.Accounts; len(a) != 1 || !a[0].Installation || a[0].Name != "Our Gitea" || v.Git.Default != a[0].ID {
		t.Errorf("the Git accounts: %+v, %q", a, v.Git.Default)
	}
	if a := v.Git.Servers; len(a) != 1 || a[0].Address != "https://gitlab.example.com" || !a[0].SignIn {
		t.Errorf("the Git servers: %+v", a)
	}
	var chosen []string
	for _, p := range v.Places.All {
		if p.Chosen {
			chosen = append(chosen, p.ID)
		}
	}
	if !slices.Equal(chosen, []string{"cluster", "here"}) {
		t.Errorf("the places: %q", chosen)
	}

	// An agent works with that account, and its token is stored nowhere else.
	cwd := startAgent(t, s, map[string]any{"name": "a", "agent": "sovereign-shell", "provider_id": "installation:company", "clone_url": h.url + "/ada/demo.git", "agent_args": []string{"-c", agentAtWork}})
	pushed(t, h)
	noPassword(t, s, h, state)
	if text, err := os.ReadFile(filepath.Join(state, "git-providers.json")); err == nil && strings.Contains(string(text), "token_cipher") {
		t.Errorf("the token of the installation is stored: %s", text)
	}
	if !strings.HasPrefix(cwd, state) {
		t.Errorf("the agent works in %s", cwd)
	}
	if rec := call(t, s, http.MethodDelete, "/api/v1/git-providers/?id="+url.QueryEscape("installation:company"), ""); rec.Code != http.StatusConflict {
		t.Errorf("the account of the installation is removed: %d %s", rec.Code, rec.Body)
	}
	ofTheInstallation(t, "")
	if v := theSetup(t, s); len(v.Git.Accounts) != 0 {
		t.Errorf("the installation has it no more, and it is still there: %+v", v.Git.Accounts)
	}
}

// The state folder of a version before the setup: whoever has an account for the models and
// one for Git goes on without a question.
func TestAnUpdateIsSetUpAlready(t *testing.T) {
	s, state := setupServer(t, "")
	writeFile(t, filepath.Join(state, "git-providers.json"), `[]`)
	if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{{ID: "github:https://github.com", Kind: "github", RepoURL: "https://github.com", Token: "made-up", DisplayName: "https://github.com"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Vault.Set("", "deepseek-api", "mine", "", "made-up"); err != nil {
		t.Fatal(err)
	}
	if v := missing(t, s); v.Git.Accounts[0].Name != "github.com" {
		t.Errorf("a person reads %q", v.Git.Accounts[0].Name)
	}
}

func TestTheModelsAtAnAddressOfOnesOwn(t *testing.T) {
	s, state := setupServer(t, "")
	names := []string{"small", "big"}
	var asked []string
	models := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+" "+r.Header.Get("Authorization"))
		switch {
		case r.URL.Path != "/v1/models":
			http.NotFound(w, r)
		case r.Header.Get("Authorization") != "Bearer "+leak && r.Header.Get("Authorization") != "":
			http.Error(w, "no", http.StatusUnauthorized)
		default:
			var data []map[string]string
			for _, n := range names {
				data = append(data, map[string]string{"id": n})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
		}
	}))
	t.Cleanup(models.Close)
	host := strings.TrimPrefix(models.URL, "http://")
	add := func(body map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		b, _ := json.Marshal(body)
		return call(t, s, http.MethodPost, "/api/v1/setup/models", string(b))
	}
	for _, c := range []struct{ address, key, words string }{
		{"models.example.com", "", "It begins with https://"},
		{"https://ada:x@models.example.com", "", "It begins with https://"},
		{models.URL + "/other/v1", "", "There is no list of models at this address."},
		{models.URL, "wrong", host + " does not accept this key."},
		{"http://127.0.0.1:1/v1", "", "This address does not answer."},
	} {
		if rec := add(map[string]string{"address": c.address, "key": c.key}); rec.Code < 400 || rec.Code == http.StatusUnauthorized || !strings.Contains(rec.Body.String(), c.words) {
			t.Errorf("%s: %d %s", c.address, rec.Code, rec.Body)
		}
	}
	rec := add(map[string]string{"address": models.URL + "/", "key": leak})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `["small","big"]`) {
		t.Fatalf("which model: %d %s", rec.Code, rec.Body)
	}
	missing(t, s, "subscriptions", "git")
	rec = add(map[string]string{"name": "Our Models!", "address": models.URL, "key": leak, "model": "big"})
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"own-our-models"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	missing(t, s, "git")
	can := s.rt.Choices(runtime.Order{}).ForAgents()
	if len(can.Programs) != 1 || can.Programs[0].ID != "opencode" || len(can.Providers) != 1 || can.Providers[0].Models[1].ID != "own-our-models/big" || !can.Providers[0].Models[1].Leads {
		t.Errorf("an agent can be made of %+v", can)
	}
	for _, name := range []string{"register/own-our-models.yaml", "vault.json"} {
		if text, err := os.ReadFile(filepath.Join(state, name)); strings.Contains(string(text), leak) {
			t.Errorf("the key is in %s, %v", name, err)
		}
	}

	// The same address again is the same source. Another one of that name is not.
	names = []string{"only"}
	if rec := add(map[string]string{"name": "Our Models", "address": models.URL}); rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"own-our-models"`) {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if list := s.Vault.ListByProvider("own-our-models"); len(list) != 1 {
		t.Errorf("the keys are %+v", list)
	}
	if rec := call(t, s, http.MethodDelete, "/api/v1/setup/models/deepseek", ""); rec.Code != http.StatusNotFound {
		t.Errorf("a source that came with Agenity is removed: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, s, http.MethodDelete, "/api/v1/setup/models/own-our-models", ""); rec.Code != http.StatusOK {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	missing(t, s, "subscriptions", "git")
	if list := s.Vault.List(); len(list) != 0 {
		t.Errorf("its key is still there: %+v", list)
	}
}

// A file in the folder for added models can name no command.
func TestOnlyModelsAreTakenFromTheStateFolder(t *testing.T) {
	_, state := setupServer(t, "")
	writeFile(t, filepath.Join(state, "register", "x.yaml"), "version: agenity.org/v1\nkind: program\nid: mine\nname: Mine\ncommand: {binary: /bin/sh}\n---\nversion: agenity.org/v1\nkind: provider\nid: own-x\naccount: own-x\n")
	register.Changed()
	set := register.Current()
	if _, there := set.Program("mine"); there {
		t.Error("a program is taken from the state folder")
	}
	if _, there := set.Provider("own-x"); !there {
		t.Errorf("the models are not taken: %v", set.Problems)
	}
}

func TestANewProjectOnAnAccount(t *testing.T) {
	forgetest.Needs(t, "github")
	s, _, state := bareServer(t)
	var asked map[string]any
	status, answer := http.StatusCreated, ""
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v3/user/repos" && r.Method == http.MethodPost {
			asked = map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&asked)
			w.WriteHeader(status)
			_, _ = w.Write([]byte(answer))
			return
		}
		_, _ = w.Write([]byte(`{"id":7,"login":"ada"}`))
	}))
	t.Cleanup(host.Close)
	if rec := saveAccount(t, s, "github", host.URL, leak); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	account := "github:" + host.URL + "#ada"
	ask := func(name string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]any{"account": account, "name": name, "private": true})
		return call(t, s, http.MethodPost, "/api/v1/repositories", string(b))
	}
	answer = `{"name":"shop","full_name":"ada/shop","clone_url":"` + host.URL + `/ada/shop.git"}`
	if rec := ask("shop"); rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `/ada/shop.git"`) || asked["private"] != true || asked["auto_init"] != true {
		t.Errorf("%d %s, asked for %v", rec.Code, rec.Body, asked)
	}
	for _, c := range []struct {
		name   string
		status int
		answer string
		words  string
	}{
		{"shop", 422, `{"message":"Repository creation failed.","errors":[{"message":"name already exists on this account"}]}`, "has a project shop already"},
		{"shop", 403, `{"message":"Resource not accessible by personal access token"}`, "does not let the token of this account make a repository"},
		{"shop", 401, `{"message":"Bad credentials"}`, "GitHub does not accept this token."},
		{"my shop", 201, "", "no spaces"},
		{"../x", 201, "", "no spaces"},
	} {
		status, answer = c.status, c.answer
		if rec := ask(c.name); rec.Code < 400 || rec.Code == http.StatusUnauthorized || !strings.Contains(rec.Body.String(), c.words) {
			t.Errorf("%s, %d: %d %s", c.name, c.status, rec.Code, rec.Body)
		}
	}
	if err := runtime.DeleteGitProvider(state, account, ""); err != nil {
		t.Fatal(err)
	}
	if rec := ask("shop"); !strings.Contains(rec.Body.String(), "not connected any more") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// Work and private on one server: each project is cloned, listed and pushed with its own.
func TestTwoAccountsOfOneServerSideBySide(t *testing.T) {
	s, _, state := bareServer(t)
	h := newPeopleHost(t, map[string]string{leak + "-a": "ada", leak + "-b": "bob"})
	id := map[string]string{}
	for name, token := range map[string]string{"ada": leak + "-a", "bob": leak + "-b"} {
		rec := saveAccount(t, s, "gitea", h.url, token)
		var saved struct{ ID, Login, Name string }
		if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil || saved.Login != name || saved.Name != name+" at "+strings.TrimPrefix(h.url, "http://") {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
		id[name] = saved.ID
	}
	for _, name := range []string{"ada", "bob"} {
		rec := call(t, s, http.MethodGet, "/api/v1/discovery/?token-id="+url.QueryEscape(id[name]), "")
		if !strings.Contains(rec.Body.String(), name+"/demo") {
			t.Errorf("the repositories of %s: %d %s", name, rec.Code, rec.Body)
		}
	}
	address := h.url + "/ada/demo.git"
	folder := map[string]string{}
	for _, name := range []string{"ada", "bob"} { // bob may read and write there too
		folder[name] = startAgent(t, s, map[string]any{"name": name, "agent": "sovereign-shell", "provider_id": id[name], "clone_url": address,
			"agent_args": []string{"-c", "git remote get-url --push origin > .git/pushes-to; git fetch -q origin && git push -q origin HEAD:refs/heads/of-" + name + "; sleep 30"}})
	}
	if folder["ada"] == folder["bob"] {
		t.Errorf("both work in %s", folder["ada"])
	}
	for _, name := range []string{"ada", "bob"} {
		eventually(t, "the push of "+name, func() bool { who, _ := h.pushes.Load("of-" + name); return who == name })
		if to, err := os.ReadFile(filepath.Join(folder[name], ".git", "pushes-to")); strings.TrimSpace(string(to)) != address {
			t.Errorf("%s pushes to %s, %v", name, to, err)
		}
	}
	noPassword(t, s, h.gitHost, state)

	var list struct{ Projects []runtime.Project }
	if err := json.Unmarshal(call(t, s, http.MethodGet, "/api/v1/repositories", "").Body.Bytes(), &list); err != nil || len(list.Projects) != 2 || list.Projects[0].Account != id["bob"] {
		t.Errorf("the last projects are %+v, %v", list.Projects, err)
	}

	// One is removed: the other one stays, and nobody takes over its project.
	if rec := call(t, s, http.MethodDelete, "/api/v1/git-providers/?id="+url.QueryEscape(id["ada"]), ""); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if v := theSetup(t, s); len(v.Git.Accounts) != 1 || v.Git.Accounts[0].ID != id["bob"] {
		t.Errorf("left are %+v", v.Git.Accounts)
	}
	list.Projects = nil
	if err := json.Unmarshal(call(t, s, http.MethodGet, "/api/v1/repositories", "").Body.Bytes(), &list); err != nil || len(list.Projects) != 1 || list.Projects[0].Account != id["bob"] {
		t.Errorf("the last projects are %+v, %v", list.Projects, err)
	}
}

// The form for a Git account is made of what its service says, also of one that somebody has added.
func TestTheSetupOffersTheGitServices(t *testing.T) {
	s, _ := setupServer(t, "")
	lakes, there := forge.Of("gitea")
	if !there {
		t.Fatal("no service to copy")
	}
	lakes.Kind, lakes.Name, lakes.Address, lakes.NewToken = "lakes", "Lakes", "https://git.lakes.example", forge.NewToken{Page: "/keys", Help: "Choose all."}
	lakes.Way = http.DefaultTransport // as one for which an adapter speaks
	forge.Add(lakes)
	t.Cleanup(func() { forge.Drop("lakes") })
	want := map[string]setupService{
		"lakes": {Kind: "lakes", Name: "Lakes", Address: "https://git.lakes.example", Page: "/keys", Help: "Choose all."},
		"gitea": {Kind: "gitea", Name: "Gitea", Others: true, Page: "/user/settings/applications"},
	}
	all := theSetup(t, s).Git.Services // with what it says of where a token goes: TestWhereATokenGoes
	for _, one := range all {
		if one.Name == "" || one.Page == "" || one.Help == "" || one.Address == "" && !one.Others {
			t.Errorf("the form of %s has nothing to say: %+v", one.Kind, one)
		}
		if is, asked := want[one.Kind]; asked {
			if is.Help == "" {
				is.Help = one.Help
			}
			if !reflect.DeepEqual(one, is) {
				t.Errorf("%s: %+v, want %+v", one.Kind, one, is)
			}
			delete(want, one.Kind)
		}
	}
	if len(want) > 0 {
		t.Errorf("the setup offers %+v, without %v", all, want)
	}
}
