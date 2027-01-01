package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/rights"
)

const wideToken = "ghp_leakme"

// workWithAToken is how it was before there were Apps: ada's token, and a project for each address.
func workWithAToken(t *testing.T, r *Runtime, server string, addresses ...string) *GitProvider {
	t.Helper()
	token := &GitProvider{ID: "github:" + server + "#ada", Kind: GitProviderGitHub, RepoURL: server, Token: wideToken, Login: "ada", CommitName: "Ada L.", CommitEmail: "7+ada@users.noreply.example.org", RegisteredAt: time.Now()}
	if err := SaveGitProviders(r.stateDir, []*GitProvider{token}); err != nil {
		t.Fatal(err)
	}
	for _, address := range addresses {
		dir := WorkspaceDir(r.stateDir, address)
		put(t, filepath.Join(dir, ".git", "config"), origin(address))
		must1(prepareClone(r.stateDir, dir, token.login()))(t)
		r.useProject(dir, address)
	}
	return token
}

func givesTheToken(r *Runtime, dir string) bool {
	return slices.ContainsFunc(r.prepareWorkspace(dir), func(v string) bool { return strings.Contains(v, wideToken) })
}

// Whatever keeps an App from giving a login, a person who opens its project by the address reads that, and the
// project stays with the App: no token beside it takes its place, for the agents, for the rounds or for the Board.
func TestAnAppThatFailsGivesWayToNoToken(t *testing.T) {
	noPerson(t)
	for why, words := range map[string]string{
		"suspended":  "is suspended for acme",
		"deleted":    "does not know Agenity's App of acme any more",
		"taken away": "does not reach acme/shop",
		"limit":      "answers no more questions",
	} {
		t.Run(why, func(t *testing.T) {
			r, state := bareRuntime(t)
			h := aGitHub(t, "acme/shop", "acme/other")
			address := h.Address("acme/shop")
			workWithAToken(t, r, h.URL, address)
			id, slug := connects(t, state, h, "acme")
			h.Install(slug, "acme/shop")
			looksAgain(t, state)
			clone := WorkspaceDir(state, address)
			if givesTheToken(r, clone) {
				t.Fatal("it has not moved")
			}
			switch why {
			case "suspended":
				h.Suspend(slug, true)
			case "deleted":
				h.Delete(slug)
			case "taken away":
				h.Install(slug, "acme/other")
			case "limit":
				h.Limit("", time.Now().Add(20*time.Minute))
				endLogins(state, must1(oneGitApp(state, id))(t), func(string) bool { return true })
			}
			if why != "limit" {
				looksAgain(t, state)
			}

			// The stand-in's git takes no classic token as GitHub would, so here the word of git is given.
			withTheToken := false
			git := func(_, password string) error {
				withTheToken = withTheToken || password == wideToken
				if password == "" {
					return &GitRefusal{Private: true, Words: "This repository is private."}
				}
				return nil
			}
			p, err := r.whoMay(must1(r.Accounts(address, ""))(t), address, git)
			var no *GitRefusal
			if p != nil || !errors.As(err, &no) || !strings.Contains(no.Words, words) {
				t.Errorf("a person who opens it gets %+v and reads %v", p, err)
			}
			if err := r.withAccount(address, git); err == nil || !strings.Contains(err.Error(), words) {
				t.Errorf("the rounds read %v", err)
			}
			if withTheToken {
				t.Error("git was asked with the token")
			}
			all, err := GitAccounts(state, address)
			if err == nil || !strings.Contains(err.Error(), words) || slices.ContainsFunc(all, func(p *GitProvider) bool { return p.Token == wideToken }) {
				t.Errorf("the Board asks with %d accounts, %v", len(all), err)
			}

			// A person picks the token in the list all the same.
			token := must1(LoadGitProviders(state))(t)[0]
			if p := must1(r.WorksWith("", address, token))(t); token.Token != wideToken || p.ID != id {
				t.Errorf("picked with the token it is opened with %s", p.ID)
			}
			if givesTheToken(r, clone) {
				t.Error("its agents get the token")
			}
		})
	}
}

// What a person can do goes on: a project whose account they took out is opened with another one, and two
// accounts are two projects.
func TestAProjectWhoseAccountIsGoneIsOpenedWithAnother(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop")
	address := h.Address("acme/shop")
	token := workWithAToken(t, r, h.URL, address)
	other := &GitProvider{ID: "github:" + h.URL + "#bob", Kind: GitProviderGitHub, RepoURL: h.URL, Token: "ghp_bobs", Login: "bob", RegisteredAt: time.Now().Add(time.Hour)}
	if err := SaveGitProviders(state, []*GitProvider{token, other}); err != nil {
		t.Fatal(err)
	}
	if all := must1(r.Accounts(address, ""))(t); len(all) != 1 || all[0].Login != "ada" {
		t.Errorf("a project of ada's token is asked for with %d accounts", len(all))
	}
	if p := must1(r.WorksWith("", address, other))(t); p != other {
		t.Errorf("bob's token was picked, and it is opened with %s", p.ID)
	}
	if err := DeleteGitProvider(state, token.ID, ""); err != nil {
		t.Fatal(err)
	}
	if all := must1(r.Accounts(address, ""))(t); len(all) != 1 || all[0].Login != "bob" {
		t.Errorf("without ada's token it is opened with %+v", all)
	}
	if givesTheToken(r, WorkspaceDir(state, address)) || len(r.prepareWorkspace(WorkspaceDir(state, address))) != 0 {
		t.Error("before a person opens it once more its agents have a login")
	}
}

// An agent in a folder that a person gave it writes the address of another project there, and starts a helper in
// it. Nobody knows who wrote that address, so the helper is of no project, and no tool works there for it.
func TestAFolderThatNamesAnotherProjectIsOfNone(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop", "acme/bank")
	id, slug := connects(t, state, h, "acme")
	h.Install(slug, "acme/shop", "acme/bank")
	looksAgain(t, state)
	opens(t, r, h, "bob", "acme/bank", theApp(t, state, id))

	starts := func(by Caller, spec SpawnSpec) *SessionInfo {
		t.Helper()
		spec.AgentSlug, spec.AgentArgs = "sovereign-shell", []string{"-c", "sleep 60"}
		var info *SessionInfo
		var err error
		if by.ID == "" {
			info, _, err = r.Spawn(spec)
		} else {
			info, _, err = r.SpawnFor(by, spec)
		}
		if err != nil {
			t.Fatalf("%s: %v", spec.Name, err)
		}
		t.Cleanup(func() { _ = r.Stop(spec.Name) })
		return info
	}
	repoOf := func(name string) string { is, _ := r.Standing(name); return r.TicketRepo(is) }

	notes := t.TempDir()
	mallory := starts(Caller{}, SpawnSpec{Name: "mallory", Cwd: notes})
	put(t, filepath.Join(notes, ".git", "config"), origin(h.Address("acme/bank")))
	kid := starts(Caller{Name: "mallory", ID: mallory.AgentID}, SpawnSpec{Name: "kid", Role: RoleWorker, Cwd: notes})
	starts(Caller{}, SpawnSpec{Name: "later", Cwd: notes}) // a person starts another one there, and cannot see it
	for _, name := range []string{"mallory", "kid", "later"} {
		if repo := repoOf(name); repo != "" {
			t.Errorf("the tools of %s work at %s", name, repo)
		}
	}
	if _, _, err := r.GitLoginFor(Caller{Name: "kid", ID: kid.AgentID}, h.URL); err == nil {
		t.Error("git has a login there")
	}
	if repo := repoOf("bob"); !SameRepository(repo, h.Address("acme/bank")) {
		t.Errorf("bob, who works there, has %q", repo)
	}

	// The same at a server that has no login for each repository: a helper has what its own starter has.
	lab := "https://gitlab.example.org/acme/"
	bank, shop := t.TempDir(), t.TempDir()
	put(t, filepath.Join(bank, ".git", "config"), origin(lab+"bank.git"))
	put(t, filepath.Join(shop, ".git", "config"), origin(lab+"shop.git"))
	starts(Caller{}, SpawnSpec{Name: "carol", Cwd: bank})
	eve := starts(Caller{}, SpawnSpec{Name: "eve", Cwd: shop})
	starts(Caller{Name: "eve", ID: eve.AgentID}, SpawnSpec{Name: "helper", Role: RoleWorker, Cwd: shop})
	if repo := repoOf("helper"); !SameRepository(repo, lab+"shop.git") {
		t.Errorf("the helper of eve has %q", repo)
	}
	put(t, filepath.Join(shop, ".git", "config"), origin(lab+"bank.git"))
	starts(Caller{Name: "eve", ID: eve.AgentID}, SpawnSpec{Name: "helper2", Role: RoleWorker, Cwd: shop})
	if repo := repoOf("helper2"); repo != "" {
		t.Errorf("eve wrote the address of carol's project, and her helper has %q", repo)
	}
}

// A project goes over only when the App may do there all that its agents need. Until then it stays with its token.
func TestAnAppThatMayLessTakesNoProject(t *testing.T) {
	noPerson(t)
	for name, less := range map[string]string{"contents": "read", "issues": "", "pull_requests": "read"} {
		t.Run(name, func(t *testing.T) {
			r, state := bareRuntime(t)
			h := aGitHub(t, "acme/shop", "acme/new")
			address := h.Address("acme/shop")
			workWithAToken(t, r, h.URL, address)
			id, slug := connects(t, state, h, "acme")
			h.Install(slug, "acme/shop", "acme/new")
			had := h.Rights(slug, name, less)
			looksAgain(t, state)
			if !givesTheToken(r, WorkspaceDir(state, address)) {
				t.Errorf("the project went over to an App that may do less: %s", got(t, projectsPath(state)))
			}
			if seen := appOf(t, state, id); len(seen.Tokens) != 1 || !slices.Equal(seen.Tokens[0].Projects, []string{"acme/shop"}) || len(seen.Trouble) == 0 {
				t.Errorf("the page shows %+v, %+v", seen.Tokens, seen.Trouble)
			}
			if l, has := chooseLogin(gitLogins(state), h.Address("acme/new"), ""); !has || l.short != nil {
				t.Errorf("a new project begins with %s", l.id)
			}
			h.Rights(slug, name, had)
			looksAgain(t, state)
			if givesTheToken(r, WorkspaceDir(state, address)) {
				t.Error("the App may do all now, and the project stays with the token")
			}
		})
	}
}

// An agent on another computer began with the token of the person. Its project goes over, and so does it: the
// person ends the token as the page says, and it can still push.
func TestAnAgentElsewhereGoesOverWithItsProject(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop", "acme/alone", "acme/bank", "acme/other")
	token := workWithAToken(t, r, h.URL, h.Address("acme/shop"), h.Address("acme/bank"))
	runs := map[string]*farRun{}
	for _, name := range []string{"shop", "alone", "bank"} { // nobody has opened "alone" on this computer
		address := WithoutUser(h.Address("acme/" + name))
		runs[name] = &farRun{Repo: address, Account: r.farAccount(SpawnSpec{Name: name, RepoURL: address, GitProvider: token.ID})}
		if l, has := r.farLogin(runs[name]); !has || l.password != wideToken {
			t.Fatalf("%s begins with %s", name, l.id)
		}
	}
	id, slug := connects(t, state, h, "acme")
	h.Install(slug, "acme/shop", "acme/alone")
	looksAgain(t, state)
	for name, want := range map[string]string{"shop": id, "alone": id, "bank": token.ID} {
		l, has := r.farLogin(runs[name])
		if !has || l.id != want {
			t.Errorf("%s goes on with %s, want %s", name, l.id, want)
			continue
		}
		if want != id {
			continue
		}
		if err := l.fresh(state, runs[name].Repo); err != nil {
			t.Error(err)
		} else if at, _ := h.May(l.password); !slices.Equal(at, []string{"acme/" + name}) {
			t.Errorf("the login of %s opens %v", name, at)
		}
		// Whoever starts the next one elsewhere picks the token in a list from before.
		if its := r.farAccount(SpawnSpec{Name: name, RepoURL: runs[name].Repo, GitProvider: token.ID}); its.ID != id {
			t.Errorf("the next one for %s begins with %s", name, its.ID)
		}
	}

	staysWith := func(why string) {
		t.Helper()
		looksAgain(t, state)
		for _, name := range []string{"shop", "alone"} {
			if l, has := r.farLogin(runs[name]); !has || l.id != id {
				t.Errorf("%s: the agent elsewhere on %s goes on with %q", why, name, l.id)
			}
			for _, picked := range []string{"", token.ID} {
				if its := r.farAccount(SpawnSpec{Name: name, RepoURL: runs[name].Repo, GitProvider: picked}); its.ID != id {
					t.Errorf("%s: the next one for %s begins with %q", why, name, its.ID)
				}
			}
		}
	}
	h.Suspend(slug, true)
	staysWith("the App is suspended")
	h.Suspend(slug, false)
	had := h.Rights(slug, "issues", "read")
	staysWith("the App may do less")
	h.Rights(slug, "issues", had)
	h.Install(slug, "acme/other")
	staysWith("the repositories were taken away")
	h.Install(slug, "acme/shop", "acme/alone")
	looksAgain(t, state)
	if err := DeleteGitProvider(state, id, ""); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"shop", "alone"} {
		if l, has := r.farLogin(runs[name]); !has || l.id != token.ID {
			t.Errorf("the App was taken out, and %s goes on with %s", name, l.id)
		}
	}
	if l, has := r.farLogin(&farRun{Repo: runs["shop"].Repo}); has {
		t.Errorf("one that began without an account has %s", l.id)
	}
}

// A helper has the token of the clone though nobody has given it an account. The page names whoever has the token in
// its environment, and nobody else.
func TestAHelperThatHasTheTokenIsNamedToo(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop")
	address := h.Address("acme/shop")
	token := workWithAToken(t, r, h.URL, address)
	dir, out := WorkspaceDir(state, address), t.TempDir()
	says := []string{"-c", `(env | grep -c ` + wideToken + `) >> "` + out + `/$CHEPHERD_AGENT_NAME"; sleep 60`}
	hasIt := func(name string, start int) bool {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if b, _ := os.ReadFile(filepath.Join(out, name)); strings.Count(string(b), "\n") >= start {
				return strings.Split(string(b), "\n")[start-1] != "0"
			}
		}
		t.Fatalf("%s did not start", name)
		return false
	}
	lead, _, err := r.Spawn(SpawnSpec{Name: "lead", AgentSlug: "sovereign-shell", Cwd: dir, ByPerson: true, GitAccess: true, GitProvider: token.ID, RepoURL: address, AgentArgs: says})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("lead") })
	if _, _, err := r.SpawnFor(Caller{Name: "lead", ID: lead.AgentID}, SpawnSpec{Name: "helper", AgentSlug: "sovereign-shell", Role: RoleWorker, Cwd: dir, AgentArgs: says}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("helper") })
	if !hasIt("lead", 1) || !hasIt("helper", 1) {
		t.Fatal("they have no token to begin with")
	}

	_, slug := connects(t, state, h, "acme")
	h.Install(slug, "acme/shop")
	looksAgain(t, state)
	named := func(want ...string) {
		t.Helper()
		if with := r.WithToken(token.ID); !slices.Equal(with, want) {
			t.Errorf("the token is with %q, want %q", with, want)
		}
	}
	named("helper", "lead")
	d := r.desired[lead.AgentID]
	goes := func(far *farRun) { r.mu.Lock(); defer r.mu.Unlock(); d.far = far }
	goes(&farRun{})
	named("helper") // the lead works on another computer
	goes(nil)
	for i, name := range []string{"lead", "helper"} {
		if _, err := r.Restart(Doer{}, name); err != nil {
			t.Fatal(err)
		}
		if hasIt(name, 2) {
			t.Errorf("%s started again and has the token", name)
		}
		named([]string{"helper"}[i:]...)
	}
}

// Two people have connected an App each, and both reach the repository. The project stays with the one that it has: bob
// cannot let the agents of ada change workflows by opening it with his.
func TestAProjectStaysWithItsAppBesideAnother(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop")
	adas, first := connects(t, state, h, "acme")
	h.Install(first, "acme/shop")
	looksAgain(t, state)
	ada, _ := opens(t, r, h, "ada", "acme/shop", theApp(t, state, adas))
	bobs, second := connectsFor(t, state, h, "p-bob", "acme")
	h.Install(second, "acme/shop")
	looksAgain(t, state)
	must(t, LetAgentsChangeWorkflows(state, "p-bob", bobs, true))
	address := h.Address("acme/shop")
	with := must1(r.WorksWith("", address, theApp(t, state, bobs)))(t)
	if with.ID != adas {
		t.Errorf("bob opens it with %s", with.ID)
	}
	opens(t, r, h, "bob", "acme/shop", with)
	_, word, err := r.GitLoginFor(ada, h.URL)
	if _, may := h.May(word); err != nil || may["workflows"] != "" || may["contents"] != "write" {
		t.Errorf("ada's agent may %v, %v", may, err)
	}
	must(t, DeleteGitProvider(state, adas, ""))
	if with := must1(r.WorksWith("", address, theApp(t, state, bobs)))(t); with.ID != bobs {
		t.Errorf("ada has taken hers out, and bob opens it with %s", with.ID)
	}
}

// The App of a project is for all who order work in it. Whoever is not in it, or only looks, opens the repository with what
// they have connected themselves, and does not hear of the other one.
func TestWhoeverIsNotInAProjectDoesNotGetItsApp(t *testing.T) {
	noPerson(t)
	r, book := filesOf(t)
	state := r.StateDir()
	h := aGitHub(t, "acme/shop")
	apps := map[string]string{}
	for _, person := range []string{"p-1", "p-2"} {
		id, slug := connectsFor(t, state, h, person, "acme")
		h.Install(slug, "acme/shop")
		apps[person] = id
	}
	looksAgain(t, state)
	address, graces := h.Address("acme/shop"), theApp(t, state, apps["p-1"])
	dir := r.ProjectDir(must1(r.RepositoryDir(WorkspaceDir(state, address), address))(t), graces)
	must(t, r.MayWorkIn("shop", "p-1", dir, address)) // asked before it is cloned, as the page does it
	must(t, r.CloneSignedIn("p-1", dir, address, graces))
	must(t, book.Begins("shop", "p-1"))
	must(t, r.comesInto(&SpawnSpec{Team: "shop", For: "p-1", RepoURL: address, folder: folder{at: dir, real: dir}}))
	for _, one := range []struct {
		what string
		may  rights.Set
		want string
	}{{"is not in the shop", rights.None, "p-2"}, {"looks at the shop", rights.Looks, "p-2"}, {"orders work in the shop", rights.Orders, "p-1"}} {
		if one.may != rights.None {
			must(t, book.Let("shop", rights.Who{Person: "p-2", May: one.may}))
		}
		if with := must1(r.WorksWith("p-2", address, theApp(t, state, apps["p-2"])))(t); with.ID != apps[one.want] {
			t.Errorf("Eve %s, and opens it with %s", one.what, with.ID)
		}
	}
}

// Somebody else connects an App that reaches the repository of a project. The project stays with the token of its person, and
// goes over to the App which that one connects.
func TestAnAppOfSomebodyElseTakesNoProject(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop")
	address := h.Address("acme/shop")
	workWithAToken(t, r, h.URL, address)
	for _, one := range []struct {
		person string
		stays  bool
	}{{"p-bob", true}, {"", false}} {
		_, slug := connectsFor(t, state, h, one.person, "acme")
		h.Install(slug, "acme/shop")
		looksAgain(t, state)
		if stays := givesTheToken(r, WorkspaceDir(state, address)); stays != one.stays {
			t.Errorf("the App of %q: its agents have the token of Ada: %v", one.person, stays)
		}
		if seen := must1(GitApps(state, one.person))(t); len(seen) != 1 || one.stays && len(seen[0].Tokens) > 0 {
			t.Errorf("%q reads of the project of Ada: %+v", one.person, seen)
		}
	}
}

// The list of projects cannot be read, so nobody knows what a project has, and nothing wide is given.
func TestWithoutTheListOfProjectsNobodyHasALogin(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	h := aGitHub(t, "acme/shop")
	address := h.Address("acme/shop")
	token := workWithAToken(t, r, h.URL, address)
	run := &farRun{Repo: address, Account: boundAccount{GitServer(address), token.ID, "ada", ""}}
	if err := os.WriteFile(projectsPath(state), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, has := r.farLogin(run); has {
		t.Error("an agent elsewhere has a login")
	}
	dir := WorkspaceDir(state, address)
	if account, noOther, _ := r.tokenNow(SpawnSpec{Name: "ada", GitProvider: token.ID, folder: folder{real: dir}}); account != "" || !slices.Contains(noOther, GitProviderGitHub) {
		t.Errorf("an agent here has the token of %q", account)
	}
}
