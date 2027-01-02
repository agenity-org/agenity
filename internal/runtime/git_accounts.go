package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/forge"
)

// A person can have two accounts at one git server, one for work and a private one. So
// an account is a login at a server, connecting one is no choice of a repository, and
// each project, which is a clone, carries the account that it was opened with. The
// daemon keeps that in a file of its own: what stands in the settings of a clone an
// agent can write, and it would get the login of the other account with one line.

// Name is what a person reads for an account: ada at forge.example.
func (p *GitProvider) Name() string {
	if p.DisplayName != "" && !strings.Contains(p.DisplayName, "://") { // until 0.18.0 it was the address
		return p.DisplayName
	}
	_, host, _ := strings.Cut(discovery.Home(discovery.Kind(p.Kind), p.RepoURL), "://")
	host = cmp.Or(host, p.RepoURL)
	if who := cmp.Or(p.Login, p.CommitName); who != "" {
		return who + " at " + host
	}
	return host
}

// ConnectGitProvider asks the git server whose account it is, and stores it. The same
// login again gets the new token and stays the account that its projects know; another
// login is one more account. One that its person gives for another program than the one that is there now, or for other hosts,
// goes nowhere.
func ConnectGitProvider(ctx context.Context, stateDir string, p *GitProvider) error {
	service, _ := forge.Of(p.Kind)
	if p.For != "" && p.For != service.Mark {
		return forge.Refusal{Status: http.StatusConflict, Words: cmp.Or(service.Name, "The connector") + " has changed since this page was opened. Look at it once more, then connect the account."}
	}
	p.For = service.Mark
	if err := p.Look(ctx); err != nil {
		return err
	}
	at := func(q *GitProvider) string { // until 0.9.4 an account could be for one repository
		address := strings.Replace(strings.ToLower(WithoutUser(q.RepoURL)), "://www.", "://", 1)
		return string(q.Kind) + ":" + strings.TrimRight(address, "/")
	}
	same := func(q *GitProvider) bool { return at(q) == at(p) && !q.OfInstallation() && q.Person == p.Person }
	// An account of an earlier version does not say whose it is. One whose token the
	// server refuses cannot say it any more: the new token is for that one.
	stored, err := LoadGitProviders(stateDir)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotSaved, err)
	}
	known, refused := map[string]*GitProvider{}, map[string]bool{}
	for _, q := range stored {
		if !same(q) || q.Login != "" {
			continue
		}
		var said *discovery.HTTPError
		if q.Token == "" {
			refused[q.ID] = true
		} else if err := q.Look(ctx); err == nil {
			known[q.ID] = q
		} else if errors.As(err, &said) && said.Status == http.StatusUnauthorized {
			refused[q.ID] = true
		}
	}

	gitProvidersMu.Lock()
	defer gitProvidersMu.Unlock()
	if stored, err = LoadGitProviders(stateDir); err != nil {
		return fmt.Errorf("%w: %w", ErrNotSaved, err)
	}
	its := -1
	for i, q := range stored {
		if !same(q) {
			continue
		}
		if k := known[q.ID]; q.Login == "" && k != nil && k.Token == q.Token {
			q.Login, q.CommitName, q.CommitEmail = k.Login, k.CommitName, k.CommitEmail
		}
		if strings.EqualFold(q.Login, p.Login) || q.Login == "" && refused[q.ID] && its < 0 {
			its = i
		}
	}
	p.RegisteredAt = time.Now().UTC()
	if its >= 0 {
		p.ID = stored[its].ID
		stored[its] = p
	} else {
		id := at(p) + "#" + p.Login
		p.ID = id
		for n := 2; slices.ContainsFunc(stored, func(q *GitProvider) bool { return q.ID == p.ID }); n++ { // of somebody else
			p.ID = fmt.Sprintf("%s#%d", id, n)
		}
		stored = append(stored, p)
	}
	if err := SaveGitProviders(stateDir, stored); err != nil {
		return fmt.Errorf("%w: %w", ErrNotSaved, err)
	}
	return nil
}

// EndGitServices takes out the accounts of everybody at these kinds of server, because nothing speaks with them any more. Else
// the next one of this name would get them.
func EndGitServices(stateDir string, kinds ...GitProviderKind) error {
	return changeGitAccounts(stateDir, kinds, func(p *GitProvider) (stays bool, err error) { return false, rememberLogin(stateDir, p) })
}

// GitServicesGoOn lets the accounts of a person go to the programs that speak with these kinds of server now. The person has
// read where that is. Those of others wait for their own yes.
func GitServicesGoOn(stateDir, person string, kinds ...GitProviderKind) error {
	return changeGitAccounts(stateDir, kinds, func(p *GitProvider) (stays bool, err error) {
		if p.Person == person {
			service, _ := forge.Of(p.Kind)
			p.For = service.Mark
		}
		return true, nil
	})
}

func changeGitAccounts(stateDir string, kinds []GitProviderKind, change func(*GitProvider) (stays bool, err error)) error {
	gitProvidersMu.Lock()
	defer gitProvidersMu.Unlock()
	stored, err := LoadGitProviders(stateDir)
	if err != nil || !slices.ContainsFunc(stored, func(p *GitProvider) bool { return slices.Contains(kinds, p.Kind) }) {
		return err
	}
	stay := stored[:0]
	for _, p := range stored {
		stays := true
		if slices.Contains(kinds, p.Kind) {
			if stays, err = change(p); err != nil {
				return err
			}
		}
		if stays {
			stay = append(stay, p)
		}
	}
	return SaveGitProviders(stateDir, stay)
}

// project is what the daemon knows about a clone.
type project struct {
	Address  string         `json:"address,omitempty"`
	Used     time.Time      `json:"used,omitzero"` // when a person last began work in it; never in the clone of one agent alone
	Accounts []boundAccount `json:"accounts"`

	// Before is the account with a token that it had until an App took its place, see MovesToShort.
	Before *boundAccount `json:"before,omitempty"`
	// Number is that of its repository at the service, as an App knew it that is gone, see gitApp.Meant.
	Number int64 `json:"number,omitzero"`
}

// savedProject is how it is written. A version before 0.37.0 knows no Apps and takes the account of a project
// from accounts alone, so there stands what that one can work with: the token from before, or nothing, and then
// it takes one that is connected. The App stands beside it. So the way back needs nothing to be done, and when
// a version before has written the file, the App is not in it and takes the project again as at the first time.
type savedProject struct {
	plainProject
	Apps []boundAccount `json:"apps,omitempty"`
}

type plainProject project // without the methods

func (p project) MarshalJSON() ([]byte, error) {
	s := savedProject{plainProject: plainProject(p)}
	s.Accounts = []boundAccount{}
	for _, b := range p.Accounts {
		if !isApp(b.ID) {
			s.Accounts = append(s.Accounts, b)
			continue
		}
		s.Apps = append(s.Apps, b)
		if p.Before != nil && p.Before.Server == b.Server {
			s.Accounts = append(s.Accounts, *p.Before)
		}
	}
	return json.Marshal(s)
}

func (p *project) UnmarshalJSON(b []byte) error {
	var s savedProject
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	*p = project(s.plainProject)
	for _, app := range s.Apps {
		if its := p.at(app.Server); its != nil {
			*its = app
		} else {
			p.Accounts = append(p.Accounts, app)
		}
	}
	return nil
}

// boundAccount is the account that a project uses at a git server.
type boundAccount struct {
	Server string `json:"server"`
	ID     string `json:"id"`
	Login  string `json:"login,omitempty"`
	Person string `json:"person,omitempty"` // who has connected it
}

func (b boundAccount) is(l gitLogin) bool {
	if GitServer(l.address) != b.Server || b.Person != l.person {
		return false
	}
	if b.Login != "" && l.login != "" { // also when it was removed and connected again
		return strings.EqualFold(b.Login, l.login)
	}
	return b.ID == l.id
}

// projectsMu guards a change of the list, from its reading to its writing.
var projectsMu sync.Mutex

func projectsPath(stateDir string) string { return filepath.Join(stateDir, "projects.json") }

// readProjects returns the projects by the names of their folders.
func readProjects(stateDir string) (all map[string]*project, err error) {
	all = map[string]*project{}
	b, err := os.ReadFile(projectsPath(stateDir))
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, err
	}
	for clone, p := range all {
		if p == nil {
			delete(all, clone)
		}
	}
	return all, nil
}

// changeProjects writes the list again if change says so.
func changeProjects(stateDir string, change func(all map[string]*project) bool) error {
	projectsMu.Lock()
	defer projectsMu.Unlock()
	all, err := readProjects(stateDir)
	if err != nil || !change(all) {
		return err
	}
	b, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	path := projectsPath(stateDir)
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// loginOf is the login that a project uses for an address: that of the account that it
// was opened with. When a person has removed that one, the project has none, and not
// that of another person. A project that has none yet gets that of the server, of one of
// those who have had work begun there. config is for a clone of an earlier version, whose
// settings alone name its account.
func (p *project) loginOf(logins []gitLogin, address, config string, begun []string) (gitLogin, bool) {
	if p != nil {
		config = ""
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
	if p == nil || p.Address == "" { // nobody noted of which repository it is, so no login for one is given to it
		logins = slices.DeleteFunc(slices.Clone(logins), func(l gitLogin) bool { return l.short != nil })
	}
	return chooseLogin(thatServe(logins, begun), address, config)
}

// signedInAt says whether the account of the project at a server is one that gave no token of its own.
func (p *project) signedInAt(logins []gitLogin, server string, begun []string) bool {
	if p == nil || !slices.ContainsFunc(p.Accounts, func(b boundAccount) bool { return b.Server == server }) {
		return false
	}
	l, found := p.loginOf(logins, server, "", begun)
	return found && (l.signedIn != nil || l.short != nil)
}

// bindProject keeps the accounts that a clone uses now.
func bindProject(stateDir, clone string, used []gitLogin) error {
	return changeProjects(stateDir, func(all map[string]*project) bool {
		p, known := all[clone]
		if !known {
			p = &project{Accounts: []boundAccount{}}
			all[clone] = p
		}
		changed := !known
		for _, l := range used {
			b := l.bound()
			i := slices.IndexFunc(p.Accounts, func(have boundAccount) bool { return have.Server == b.Server })
			if i < 0 {
				p.Accounts, changed = append(p.Accounts, b), true
			} else if p.Accounts[i] != b {
				p.Accounts[i], changed = b, true
			}
		}
		return changed
	})
}

// rememberLogin writes the login of an account into its projects before it is removed,
// so that none of them goes on with the account of somebody else.
func rememberLogin(stateDir string, gone *GitProvider) error {
	if gone.Login == "" {
		return nil
	}
	return changeProjects(stateDir, func(all map[string]*project) (changed bool) {
		for _, p := range all {
			for i, b := range p.Accounts {
				if b.ID == gone.ID && b.Login == "" {
					p.Accounts[i].Login, changed = gone.Login, true
				}
			}
		}
		return changed
	})
}

// Accounts are the stored accounts in the order in which they are asked for a repository: the one
// that the person takes for new work, then the newest one. A project has its own, and as long as that
// one is connected it is the only one: when it does not get at the repository, no other one takes its place.
// Only those that this person can take.
func (r *Runtime) Accounts(address, person string) ([]*GitProvider, error) {
	accounts, its, err := accountsFor(r.stateDir, address)
	if err != nil {
		return nil, err
	}
	may, err := r.mayTake(person, address)
	if err != nil {
		return nil, err
	}
	accounts = slices.DeleteFunc(accounts, func(p *GitProvider) bool { return !may(p) })
	if its != nil {
		if i := slices.IndexFunc(accounts, func(p *GitProvider) bool { return p.Connected() && its.is(p.login()) }); i >= 0 {
			return accounts[i : i+1], nil
		}
	}
	return accounts, nil
}

// GitAccounts are the accounts that the daemon asks with about a repository, for a person, for an
// agent and for itself, in the order of Accounts. A project that has an account asks with no
// other one at its server: nothing is written there in the name of somebody else. For a project that
// has none yet it is one of somebody who has had work begun there. At the built-in Git server it is
// the login of the project alone, which sees no other one: so whoever names an address gets no
// further with the daemon than with that login.
func GitAccounts(stateDir, address string) ([]*GitProvider, error) {
	l := builtInLogin(stateDir)
	if why := BuiltInGitRests(address); why != "" {
		return nil, &GitRefusal{Words: why}
	}
	if !l.builtIn || GitServer(address) != GitServer(l.address) {
		accounts, err := connectedAccounts(stateDir, address)
		if err != nil {
			return nil, err
		}
		return withShortLogins(stateDir, address, accounts)
	}
	if err := l.fresh(stateDir, address); err != nil {
		return nil, err
	}
	return []*GitProvider{{Kind: BuiltInKind(stateDir), RepoURL: l.address, User: l.user, Token: l.password}}, nil
}

// GitAccountsToWrite is the account with which Agenity itself writes in a project at the built-in Git
// server: what a person does on the Board, and what it says at a commit. No agent gets it. It
// administers this project and sees no other one, because what Agenity writes there is often in the
// words of an agent, and the server does what they say, as "closes owner/name#1", with the rights of
// who writes them. At another server that gives logins for one repository it is one for Agenity's own
// work. Else it is nil, and GitAccounts does both.
func GitAccountsToWrite(stateDir, address string) ([]*GitProvider, error) {
	l := builtInLogin(stateDir)
	if !l.builtIn || GitServer(address) != GitServer(l.address) {
		p, err := shortAccount(stateDir, address, ByAgenity)
		if err != nil || p == nil {
			return nil, err
		}
		return []*GitProvider{p}, nil
	}
	user, token, err := builtInItselfAt(stateDir, address)
	if err != nil {
		return nil, err
	}
	return []*GitProvider{{Kind: BuiltInKind(stateDir), RepoURL: l.address, User: user, Token: token}}, nil
}

func connectedAccounts(stateDir, address string) ([]*GitProvider, error) {
	accounts, its, err := accountsFor(stateDir, address)
	if err != nil {
		return nil, err
	}
	begun := append(begunBy(stateDir, repoKey(address)), NoPerson)
	return slices.DeleteFunc(accounts, func(p *GitProvider) bool {
		here := GitServer(p.RepoURL) == GitServer(address)
		switch {
		case !p.Connected():
			return true
		case its != nil && here:
			return !its.is(p.login())
		}
		return !slices.ContainsFunc(begun, p.ServesFor) || p.Short != nil && !(here && p.Short.Reaches(address))
	}), nil
}

// accountsFor returns also the account that the project of the repository has.
func accountsFor(stateDir, address string) ([]*GitProvider, *boundAccount, error) {
	accounts, err := LoadGitProviders(stateDir)
	if err != nil {
		return nil, nil, err
	}
	projects, err := readProjects(stateDir)
	if err != nil {
		return nil, nil, err
	}
	setup, err := readSetup(stateDir)
	if err != nil {
		return nil, nil, err
	}
	var its *boundAccount
	var used time.Time
	for _, p := range projects {
		if p.Address == "" || !SameRepository(p.Address, address) || p.Used.Before(used) {
			continue
		}
		for _, b := range p.Accounts {
			if b.Server == GitServer(address) {
				its, used = &b, p.Used
			}
		}
	}
	first := func(p *GitProvider) int {
		switch {
		case its != nil && its.is(p.login()):
			return 0
		case p.ID == setup.GitAccount:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(accounts, func(a, b *GitProvider) int {
		return cmp.Or(cmp.Compare(first(a), first(b)), b.RegisteredAt.Compare(a.RegisteredAt))
	})
	return accounts, its, nil
}

// ProjectDir is the folder for a repository that is opened with an account. The clone
// that is there already is of another account if that one is still connected; then this
// one gets a folder of its own beside it.
func (r *Runtime) ProjectDir(dir string, account *GitProvider) string {
	if account.Short != nil { // it takes the place of the token with which the project worked
		return dir
	}
	its := account.login()
	own := dir + "-" + SanitizeID(cmp.Or(account.Login, its.variable))
	if _, err := os.Stat(filepath.Join(own, ".git")); err == nil {
		return own
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return dir
	}
	projects, err := readProjects(r.stateDir)
	if err != nil || projects[filepath.Base(dir)] == nil {
		return dir
	}
	for _, b := range projects[filepath.Base(dir)].Accounts {
		if b.Server != GitServer(its.address) || b.is(its) {
			continue
		}
		if slices.ContainsFunc(gitLogins(r.stateDir), b.is) {
			return own
		}
	}
	return dir
}

// Project is a repository that a person has worked on.
type Project struct {
	Address string    `json:"address"`
	Account string    `json:"account"` // the id of the account, "" where none was needed
	Folder  string    `json:"folder"`  // the name of its clone; two accounts have two of them
	Used    time.Time `json:"used"`
}

// Projects are the repositories that a person began work in, the last one first. One
// whose account is not connected any more cannot be opened, so it is not among them.
func (r *Runtime) Projects() ([]Project, error) {
	projects, err := readProjects(r.stateDir)
	if err != nil {
		return nil, err
	}
	logins := gitLogins(r.stateDir)
	list := []Project{}
	for clone, p := range projects {
		if p.Address == "" || p.Used.IsZero() {
			continue
		}
		one, open := Project{Address: p.Address, Folder: clone, Used: p.Used}, true
		for _, b := range p.Accounts {
			if b.Server != GitServer(p.Address) {
				continue
			}
			if i := slices.IndexFunc(logins, b.is); i >= 0 {
				one.Account = logins[i].id
			} else {
				open = false
			}
		}
		if open {
			list = append(list, one)
		}
	}
	slices.SortFunc(list, func(a, b Project) int {
		return cmp.Or(b.Used.Compare(a.Used), strings.Compare(a.Address, b.Address))
	})
	return list, nil
}

// useProject remembers that a person began work in a clone.
func (r *Runtime) useProject(dir, address string) {
	if err := r.noteProject(dir, address, time.Now().UTC()); err != nil {
		fmt.Fprintf(os.Stderr, "runtime: the list of projects cannot be written: %v\n", err)
	}
}

// noteProject writes down of which repository a clone is.
func (r *Runtime) noteProject(dir, address string, used time.Time) error {
	return changeProjects(r.stateDir, func(all map[string]*project) bool {
		clone := filepath.Base(dir)
		if all[clone] == nil {
			all[clone] = &project{Accounts: []boundAccount{}}
		}
		all[clone].Address, all[clone].Used = WithoutUser(address), used
		return true
	})
}

// notOfAnother refuses an agent that would start one in the clone of another project of a Git server that has
// a login for each: whoever works there has the login of that project. own is the folder of the agent, none when it
// runs elsewhere. A shepherd is made by a person, for all projects.
func (r *Runtime) notOfAnother(by string, own folder, is Standing, asked folder) error {
	clone, inOne := r.cloneOf(asked.real)
	if !inOne || is.Role == RoleShepherd {
		return nil
	}
	mine, has := r.cloneOf(own.real)
	if has && mine == clone {
		return nil
	}
	its, err := r.loginRepository(clone)
	if err != nil {
		return fmt.Errorf("no agent is started in %s: %w", clone, err)
	}
	if its == "" {
		return nil
	}
	repo := ""
	if has {
		if repo, err = r.loginRepository(mine); err != nil {
			return fmt.Errorf("no agent is started in %s: %w", clone, err)
		}
	} else if repo, _, _, err = r.farRepositoryFor(by); err != nil {
		return fmt.Errorf("no agent is started in %s: %w", clone, err)
	}
	if SameRepository(repo, its) {
		return nil
	}
	return fmt.Errorf("no agent is started in %s: another project works there. Message its lead, or ask the person to start one there", clone)
}
