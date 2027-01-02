package runtime

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/forge/gitapp"
	"github.com/agenity-org/agenity/internal/forge/gitapp/gitapptest"
)

// aGitHub has these repositories with one commit each, and git over http.
func aGitHub(t *testing.T, paths ...string) *gitapptest.Host {
	t.Helper()
	h := gitapptest.New(t)
	h.Git = t.TempDir()
	first := t.TempDir()
	put(t, filepath.Join(first, "README.md"), "demo\n")
	gitAs(t, first, "init", "-q", "-b", "main")
	gitAs(t, first, "add", "README.md")
	gitAs(t, first, "commit", "-qm", "first")
	for _, p := range paths {
		h.Make(p)
		bare := filepath.Join(h.Git, p+".git")
		gitAs(t, first, "clone", "-q", "--bare", first, bare)
		gitAs(t, bare, "config", "http.receivepack", "true")
	}
	return h
}

// connects makes an App as a person does, for the organization, "" for ada herself.
func connects(t *testing.T, state string, h *gitapptest.Host, organization string) (id, slug string) {
	t.Helper()
	return connectsFor(t, state, h, "", organization)
}

func connectsFor(t *testing.T, state string, h *gitapptest.Host, person, organization string) (id, slug string) {
	t.Helper()
	action, manifest, err := gitapp.Of("github").Form(h.URL, organization, "http://localhost/back", "http://localhost/seen")
	if err != nil {
		t.Fatal(err)
	}
	back, err := h.Create(action, manifest, "s")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(back)
	if err != nil {
		t.Fatal(err)
	}
	if id, err = ConnectGitApp(t.Context(), state, person, "github", h.URL, u.Query().Get("code"), nil); err != nil {
		t.Fatal(err)
	}
	_, slug, _ = strings.Cut(id, "#")
	return id, slug
}

// looksAgain asks GitHub about the Apps of everybody.
func looksAgain(t *testing.T, state string) {
	t.Helper()
	if err := looksAt(t.Context(), state, func(*gitApp) bool { return true }, true); err != nil {
		t.Fatal(err)
	}
}

func theApp(t *testing.T, state, id string) *GitProvider {
	t.Helper()
	for _, p := range must1(LoadGitProviders(state))(t) {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("there is no account %s", id)
	return nil
}

// opens is a person who opens a repository with an account, and an agent there.
func opens(t *testing.T, r *Runtime, h *gitapptest.Host, name, path string, account *GitProvider) (Caller, string) {
	t.Helper()
	address := h.Address(path)
	dir := r.ProjectDir(must1(r.RepositoryDir(WorkspaceDir(r.stateDir, address), address))(t), account)
	if err := r.CloneSignedIn("", dir, address, account); err != nil {
		t.Fatal(err)
	}
	info, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "sovereign-shell", Cwd: dir, AgentArgs: []string{"-c", "sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop(name) })
	return Caller{Name: name, ID: info.AgentID}, dir
}

func appOf(t *testing.T, state, id string) AppSeen {
	t.Helper()
	all := must1(GitApps(state, ""))(t)
	i := slices.IndexFunc(all, func(a AppSeen) bool { return a.ID == id })
	if i < 0 {
		t.Fatalf("there is no App %s", id)
	}
	return all[i]
}

func troubles(a AppSeen) (all []string) {
	for _, t := range a.Trouble {
		all = append(all, t.Kind)
	}
	return all
}

// Two agents of two projects. Each gets a login for its own repository, with fewer rights than Agenity,
// whatever it writes into its clone, and the key is nowhere.
func TestAnAgentHasALoginForItsOwnRepository(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop", "acme/bank", "acme/tax")
	id, slug := connects(t, state, h, "acme")
	h.Install(slug, "acme/shop", "acme/bank")
	looksAgain(t, state)
	account := theApp(t, state, id)
	ada, shop := opens(t, r, h, "ada", "acme/shop", account)
	bob, bank := opens(t, r, h, "bob", "acme/bank", account)

	login := func(who Caller) string {
		t.Helper()
		user, token, err := r.GitLoginFor(who, h.URL)
		if err != nil || user != "x-access-token" {
			t.Fatalf("%s gets %q, %v", who.Name, user, err)
		}
		return token
	}
	hers, his := login(ada), login(bob)
	if at, may := h.May(hers); !slices.Equal(at, []string{"acme/shop"}) || may["statuses"] != "read" || may["workflows"] != "" || may["contents"] != "write" || may["issues"] != "write" {
		t.Errorf("ada may %v at %v", may, at)
	}
	if at, _ := h.May(his); !slices.Equal(at, []string{"acme/bank"}) {
		t.Errorf("bob is at %v", at)
	}
	if login(ada) != hers {
		t.Error("the login that is there is not used again")
	}

	// It does what it is for, and no more.
	push := func(dir, token, path string) error {
		at := strings.Replace(h.Address(path), "://", "://x-access-token:"+token+"@", 1)
		return exec.Command("git", "-C", dir, "push", "-q", at, "HEAD:refs/heads/a-branch").Run()
	}
	if err := push(shop, hers, "acme/shop"); err != nil {
		t.Errorf("ada cannot push to her own repository: %v", err)
	}
	if push(shop, hers, "acme/bank") == nil {
		t.Error("ada pushes to the repository of bob")
	}

	// She writes the repository of bob into her clone, and one that no project here has.
	config := got(t, filepath.Join(shop, ".git", "config"))
	if strings.Contains(config, hers) || !strings.Contains(config, GitLoginCommand) || !strings.Contains(config, AppVariable) {
		t.Errorf("the settings of the clone are %s", config)
	}
	for _, other := range []string{"acme/bank", "acme/tax"} {
		put(t, filepath.Join(shop, ".git", "config"), strings.ReplaceAll(config, h.Address("acme/shop"), h.Address(other)))
		r.prepareWorkspace(shop)
		if user, token, err := r.GitLoginFor(ada, h.URL); err == nil {
			if at, _ := h.May(token); !slices.Equal(at, []string{"acme/shop"}) {
				t.Errorf("%q with the address of %s gets a login for %v", user, other, at)
			}
		}
		if repo := r.TicketRepo(Standing{id: ada.ID}); repo != "" && !SameRepository(repo, h.Address("acme/shop")) {
			t.Errorf("her tickets are those of %s", repo)
		}
		if repo, _, _, _ := r.farRepositoryFor("ada"); repo != "" && !SameRepository(repo, h.Address("acme/shop")) {
			t.Errorf("whom she starts elsewhere works on %s", repo)
		}
	}
	put(t, filepath.Join(shop, ".git", "config"), config)
	if err := r.notOfAnother("ada", folder{at: shop, real: shop}, Standing{id: ada.ID}, folder{at: bank, real: bank}); err == nil {
		t.Error("ada starts an agent in the clone of bob")
	}
	if _, _, err := r.GitLoginFor(ada, "https://github.com"); err == nil {
		t.Error("she gets a login for another server")
	}

	// The key and the logins are in no environment, no answer and no file in the open.
	env := strings.Join(r.prepareWorkspace(shop), "\n")
	answer := string(must1(json.Marshal(must1(GitApps(state, ""))(t)))(t)) + string(must1(json.Marshal(must1(LoadGitProviders(state))(t)))(t))
	secrets := []string{hers, his, strings.Split(h.Key(slug), "\n")[1]}
	for _, secret := range secrets {
		if strings.Contains(env, secret) || strings.Contains(answer, secret) {
			t.Errorf("the environment or an answer has %.12s…", secret)
		}
	}
	if err := filepath.WalkDir(state, func(path string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		text, err := os.ReadFile(path)
		for _, secret := range secrets {
			if err == nil && strings.Contains(string(text), secret) {
				t.Errorf("%s has %.12s…", path, secret)
			}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(gitAppsPath(state)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("the file with the key is %v, %v", fi.Mode(), err)
	}
}

// What only Agenity says goes with a login of its own, and everybody who only reads has that of an agent.
func TestWhatOnlyAgenityMay(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop", "acme/bank")
	id, slug := connects(t, state, h, "acme")
	h.Install(slug)
	looksAgain(t, state)
	opens(t, r, h, "ada", "acme/shop", theApp(t, state, id))
	for what, c := range map[string]struct {
		get               func(string, string) ([]*GitProvider, error)
		status, workflows string
	}{"reads": {GitAccounts, "read", ""}, "writes": {GitAccountsToWrite, "write", "write"}} {
		accounts, err := c.get(state, h.Address("acme/shop"))
		if err != nil || len(accounts) != 1 {
			t.Fatalf("%s: %+v, %v", what, accounts, err)
		}
		if at, may := h.May(accounts[0].Token); !slices.Equal(at, []string{"acme/shop"}) || may["statuses"] != c.status || may["workflows"] != c.workflows {
			t.Errorf("who %s may %v at %v", what, may, at)
		}
	}
	// The person lets agents change workflows, and takes it back: then the logins end that may.
	workflows := func() string {
		t.Helper()
		accounts, err := GitAccounts(state, h.Address("acme/shop"))
		if err != nil {
			t.Fatal(err)
		}
		_, may := h.May(accounts[0].Token)
		return may["workflows"]
	}
	if AgentsMayChangeWorkflows(state, h.Address("acme/shop")) {
		t.Error("agents may change workflows, and nobody allowed it")
	}
	if err := LetAgentsChangeWorkflows(state, "", id, true); err != nil || workflows() != "write" || !AgentsMayChangeWorkflows(state, h.Address("acme/shop")) {
		t.Errorf("allowed, and it is %q, %v", workflows(), err)
	}
	had := must1(GitAccounts(state, h.Address("acme/shop")))(t)[0].Token
	if err := LetAgentsChangeWorkflows(state, "", id, false); err != nil || workflows() != "" {
		t.Errorf("not allowed any more, and it is %q, %v", workflows(), err)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if at, _ := h.May(had); at == nil {
			break
		} else if time.Now().After(end) {
			t.Fatal("the login that may change workflows goes on")
		}
	}
	// The rounds and the memory read the branches over git.
	if heads, main, err := r.BranchesOf(t.Context(), strings.TrimSuffix(h.Address("acme/shop"), ".git")); err != nil || main != "main" || len(heads) != 1 {
		t.Errorf("%v %q %v", heads, main, err)
	}
}

// Two organizations and a person have an App each, and no login goes from one to the other.
func TestAnAppForEachOrganization(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop", "ada/notes")
	company, one := connects(t, state, h, "acme")
	own, two := connects(t, state, h, "")
	h.Install(one)
	h.Install(two)
	looksAgain(t, state)
	if at := accountFor(t, r, h.Address("ada/notes")); at != own {
		t.Errorf("the notes are opened with %s", at)
	}
	if at := accountFor(t, r, h.Address("acme/shop")); at != company {
		t.Errorf("the shop is opened with %s", at)
	}
	if a := theApp(t, state, own); a.CommitName != "ada" || a.CommitEmail != "7+ada@users.noreply.127.0.0.1" || a.Name() != "ada at "+strings.TrimPrefix(h.URL, "http://") {
		t.Errorf("ada commits as %s <%s>, and her account is %s", a.CommitName, a.CommitEmail, a.Name())
	}
	if a := theApp(t, state, company); a.CommitName != "Agenity" {
		t.Errorf("without a person the commits are of %s", a.CommitName)
	}
	if _, err := r.RepositoryAccess(h.Address("acme/none"), ""); err == nil {
		t.Error("there is a repository that does not exist")
	}
}

func accountFor(t *testing.T, r *Runtime, address string) string {
	t.Helper()
	p, err := r.RepositoryAccess(address, "")
	if err != nil || p == nil {
		t.Fatalf("%s: %+v, %v", address, p, err)
	}
	return p.ID
}

// Projects that worked with a token go over to the App where it reaches them. Their folder, their name
// and whose commits they make stay, and so they go back when the App is taken out.
func TestProjectsMoveOver(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop", "acme/bank")
	token := &GitProvider{ID: "github:" + h.URL + "#ada", Kind: GitProviderGitHub, RepoURL: h.URL, Token: "ghp_leakme", Login: "ada", CommitName: "Ada L.", CommitEmail: "7+ada@users.noreply.example.org", RegisteredAt: time.Now()}
	if err := SaveGitProviders(state, []*GitProvider{token}); err != nil {
		t.Fatal(err)
	}
	clones := map[string]string{}
	for _, name := range []string{"shop", "bank"} {
		address := h.Address("acme/" + name)
		clones[name] = WorkspaceDir(state, address)
		put(t, filepath.Join(clones[name], ".git", "config"), origin(address))
		must1(prepareClone(state, clones[name], token.login()))(t)
		r.useProject(clones[name], address)
	}
	ada := func(name string) Caller {
		info, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "sovereign-shell", Cwd: clones[name], AgentArgs: []string{"-c", "sleep 60"}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = r.Stop(name) })
		return Caller{Name: name, ID: info.AgentID}
	}
	id, slug := connects(t, state, h, "acme")
	h.Install(slug, "acme/shop")
	looksAgain(t, state)

	byToken := func(name string) bool {
		return slices.ContainsFunc(r.prepareWorkspace(clones[name]), func(v string) bool { return strings.Contains(v, "ghp_leakme") })
	}
	if byToken("shop") || !byToken("bank") {
		t.Errorf("with the token work: shop %v, bank %v", byToken("shop"), byToken("bank"))
	}
	shop := ada("shop")
	_, login, err := r.GitLoginFor(shop, h.URL)
	if at, _ := h.May(login); err != nil || !slices.Equal(at, []string{"acme/shop"}) {
		t.Errorf("the shop is at %v, %v", at, err)
	}
	if text := got(t, filepath.Join(clones["shop"], identityFile)); !strings.Contains(text, "Ada L.") || !strings.Contains(text, "7+ada@users") {
		t.Errorf("the commits are of %s", text)
	}
	if seen := appOf(t, state, id); len(seen.Tokens) != 1 || !slices.Equal(seen.Tokens[0].Projects, []string{"acme/bank"}) {
		t.Errorf("the page says of the token %+v", seen.Tokens)
	}
	if dir := r.ProjectDir(clones["bank"], theApp(t, state, id)); dir != clones["bank"] {
		t.Errorf("opened with the App the bank gets another folder, %s", dir)
	}

	h.Install(slug, "acme/shop", "acme/bank")
	looksAgain(t, state)
	if byToken("bank") || len(appOf(t, state, id).Tokens[0].Projects) != 0 {
		t.Errorf("the token is needed for %v", appOf(t, state, id).Tokens)
	}
	if list := must1(r.Projects())(t); len(list) != 2 || list[0].Account != id || list[1].Account != id {
		t.Errorf("the projects are %+v", list)
	}

	if err := DeleteGitProvider(state, id, ""); err != nil {
		t.Fatal(err)
	}
	if !byToken("shop") || !byToken("bank") {
		t.Error("without the App a project has no login")
	}
	if all := must1(LoadGitProviders(state))(t); len(all) != 1 || all[0].Token != "ghp_leakme" {
		t.Errorf("the accounts are %+v", all)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if at, _ := h.May(login); at == nil {
			break
		} else if time.Now().After(end) {
			t.Fatal("the login of the App that is gone goes on")
		}
	}
	if text := got(t, gitAppsPath(state)); strings.Contains(text, "key") {
		t.Errorf("the key is still in %s", text)
	}
}

// A clone of which nobody noted the repository stays with the token.
func TestAnUnknownCloneStaysWithTheToken(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop")
	if err := SaveGitProviders(state, []*GitProvider{{ID: "t", Kind: GitProviderGitHub, RepoURL: h.URL, Token: "ghp_leakme", Login: "ada", CommitName: "Ada"}}); err != nil {
		t.Fatal(err)
	}
	_, slug := connects(t, state, h, "acme")
	h.Install(slug)
	looksAgain(t, state)
	ada, dir := inAProject(t, r, "ada", "old", origin(h.Address("acme/shop")))
	if env := strings.Join(r.prepareWorkspace(dir), " "); !strings.Contains(env, "ghp_leakme") {
		t.Errorf("it has %s", env)
	}
	if _, login, err := r.GitLoginFor(ada, h.URL); err == nil && strings.HasPrefix(login, "ghs_") {
		t.Error("a clone that nobody knows gets a login of the App")
	}
}

func TestTroubleOfAnApp(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop", "acme/bank")
	id, slug := connects(t, state, h, "acme")
	looksAgain(t, state)
	if got := troubles(appOf(t, state, id)); !slices.Equal(got, []string{"away"}) {
		t.Errorf("made and not installed: %v", got)
	}
	h.Install(slug, "acme/shop")
	looksAgain(t, state)
	ada, _ := opens(t, r, h, "ada", "acme/shop", theApp(t, state, id))

	forgets := func(left time.Duration) { // the logins are as old as if time had passed
		appsMu.Lock()
		defer appsMu.Unlock()
		k := knownOf(state, id)
		k.looked = time.Time{}
		for name, l := range k.logins {
			l.Ends = time.Now().Add(left)
			k.logins[name] = l
		}
	}
	says := func(what, words string, on ...string) {
		t.Helper()
		_, _, err := r.GitLoginFor(ada, h.URL)
		if words == "" && err != nil || words != "" && (err == nil || !strings.Contains(err.Error(), words)) {
			t.Errorf("%s: an agent hears %v", what, err)
		}
		if got := troubles(appOf(t, state, id)); !slices.Equal(got, on) {
			t.Errorf("%s: the page says %v", what, got)
		}
		forgets(0)
	}
	says("all is well", "")

	h.Suspend(slug, true)
	says("suspended", "is suspended for acme", "suspended")
	if seen := appOf(t, state, id); len(seen.Repositories) != 1 || seen.Repositories[0].Away || !seen.Repositories[0].Project {
		t.Errorf("suspended, and the page shows %+v", seen.Repositories)
	}
	h.Suspend(slug, false)
	says("switched on again", "")

	h.Install(slug, "acme/bank")
	says("taken away", "does not reach acme/shop")
	if seen := appOf(t, state, id); len(seen.Repositories) != 2 || !seen.Repositories[0].Away || seen.Repositories[0].Path != "acme/shop" {
		t.Errorf("taken away, and the page shows %+v", seen.Repositories)
	}
	h.Install(slug, "acme/shop")
	says("given back", "")

	// A right that waits for the person: the rest goes on.
	h.Rights(slug, "issues", "read")
	says("a right is missing", "", "waits")
	if _, login, err := r.GitLoginFor(ada, h.URL); err != nil {
		t.Error(err)
	} else if _, may := h.May(login); may["issues"] != "read" || may["contents"] != "write" {
		t.Errorf("it may %v", may)
	}
	forgets(0)
	h.Rights(slug, "contents", "")
	says("not even the code", "waits until the person agrees", "waits")
	h.Rights(slug, "issues", "write")
	h.Rights(slug, "contents", "write")
	looksAgain(t, state)
	says("agreed", "")

	// Silent, and at its limit: what is there goes on until its end.
	for _, what := range []string{"silent", "limit"} {
		if _, _, err := r.GitLoginFor(ada, h.URL); err != nil {
			t.Fatal(err)
		}
		if what == "silent" {
			h.Silent(true)
		} else {
			h.Limit("", time.Now().Add(time.Hour))
		}
		forgets(3 * time.Minute)
		if _, login, err := r.GitLoginFor(ada, h.URL); err != nil || login == "" {
			t.Errorf("%s, and a login that is good for three minutes is not used: %v", what, err)
		}
		forgets(0)
		if what == "silent" {
			says(what, "does not answer", "silent")
			h.Silent(false)
			says("it answers again", "")
		}
	}
	says("limit", "answers no more questions of Agenity until", "limit")
	h.Limit("", time.Time{})
}

// The App is deleted at GitHub. The person hears that first, and connects anew: the project goes on.
func TestADeletedApp(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop")
	id, slug := connects(t, state, h, "acme")
	h.Install(slug)
	looksAgain(t, state)
	ada, dir := opens(t, r, h, "ada", "acme/shop", theApp(t, state, id))
	h.Delete(slug)
	looksAgain(t, state)
	if got := troubles(appOf(t, state, id)); !slices.Equal(got, []string{"gone"}) {
		t.Errorf("deleted: %v", got)
	}
	if _, _, err := r.GitLoginFor(ada, h.URL); err == nil || !strings.Contains(err.Error(), "does not know Agenity's App of acme any more") {
		t.Errorf("an agent hears %v", err)
	}
	next, slug := connects(t, state, h, "acme") // it takes the place of the one that is gone, and nobody has to remove that
	h.Install(slug)
	looksAgain(t, state)
	if all := must1(GitApps(state, ""))(t); len(all) != 1 || all[0].ID != next {
		t.Errorf("connected again, and there are %+v", all)
	}
	if again, _ := connects(t, state, h, "acme"); len(must1(GitApps(state, ""))(t)) != 2 {
		t.Errorf("%s has taken the place of one that works", again)
	} else if err := DeleteGitProvider(state, again, ""); err != nil {
		t.Fatal(err)
	}
	r.prepareWorkspace(dir)
	if _, login, err := r.GitLoginFor(ada, h.URL); err != nil || login == "" || must1(r.Projects())(t)[0].Account != next {
		t.Errorf("connected again, and the project is with %+v, %v", must1(r.Projects())(t), err)
	}
}

// A repository goes by its number: it gets another name, and another one gets the old name.
func TestARepositoryGoesByItsNumber(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop", "acme/other")
	id, slug := connects(t, state, h, "acme")
	h.Install(slug, "acme/shop", "acme/other")
	looksAgain(t, state)
	ada, _ := opens(t, r, h, "ada", "acme/shop", theApp(t, state, id))
	at := func() []string {
		appsMu.Lock()
		clear(knownOf(state, id).logins)
		appsMu.Unlock()
		_, login, err := r.GitLoginFor(ada, h.URL)
		if err != nil {
			return []string{err.Error()}
		}
		all, _ := h.May(login)
		return all
	}
	h.Rename("acme/shop", "acme/store")
	h.Rename("acme/other", "acme/shop")
	looksAgain(t, state)
	if got := at(); !slices.Equal(got, []string{"acme/store"}) {
		t.Errorf("renamed, and the login is for %v", got)
	}
	h.Install(slug, "acme/shop")
	looksAgain(t, state)
	if got := at(); len(got) != 1 || !strings.Contains(got[0], "Another repository") {
		t.Errorf("another one has the name, and it hears %v", got)
	}
	theApp(t, state, id).Short.Opened(h.Address("acme/shop")) // the person means that one
	if got := at(); !slices.Equal(got, []string{"acme/shop"}) {
		t.Errorf("opened anew, and the login is for %v", got)
	}
}

// Agents who start together ask GitHub once.
func TestOneLoginForAllWhoAskTogether(t *testing.T) {
	noPerson(t)
	_, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop")
	id, slug := connects(t, state, h, "acme")
	h.Install(slug)
	looksAgain(t, state)
	account := theApp(t, state, id)
	h.Forget()
	var all sync.WaitGroup
	for range 20 {
		all.Go(func() {
			if _, _, err := account.Short.LoginAt(h.Address("acme/shop"), ByAgent); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if n := h.Asked()["app"]; n != 1 {
		t.Errorf("GitHub was asked %d times", n)
	}
}

// How often Agenity asks GitHub with 20 projects, for the record (docs/adr/0053).
func TestQuestionsWithTwentyProjects(t *testing.T) {
	noPerson(t)
	_, state := bareRuntime(t)
	h := gitapptest.New(t)
	for i := range 20 {
		h.Make(fmt.Sprintf("acme/p%d", i))
	}
	id, slug := connects(t, state, h, "acme")
	h.Install(slug)
	h.Forget()
	looksAgain(t, state)
	if n := h.Asked(); n["app"]+n["installation"] != 5 {
		t.Errorf("one look costs %v", n)
	}
	h.Forget()
	account := theApp(t, state, id)
	for range 3 { // whatever is asked meanwhile
		for i := range 20 {
			for _, work := range []Work{ByAgent, ByAgenity} {
				if _, _, err := account.Short.LoginAt(h.Address(fmt.Sprintf("acme/p%d", i)), work); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if n := h.Asked()["app"]; n != 40 {
		t.Errorf("the logins for 20 projects cost %d questions in 50 minutes", n)
	}
}
