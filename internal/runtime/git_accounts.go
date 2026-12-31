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
)

// A person can have two accounts at one git server, one for work and a private one. So
// an account is a login at a server, connecting one is no choice of a repository, and
// each project, which is a clone, carries the account that it was opened with. The
// daemon keeps that in a file of its own: what stands in the settings of a clone an
// agent can write, and it would get the login of the other account with one line.

// Name is what a person reads for an account: ada at github.com.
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
// login is one more account.
func ConnectGitProvider(ctx context.Context, stateDir string, p *GitProvider) error {
	if err := p.Look(ctx); err != nil {
		return err
	}
	at := func(q *GitProvider) string { // until 0.9.4 an account could be for one repository
		address := strings.Replace(strings.ToLower(WithoutUser(q.RepoURL)), "://www.", "://", 1)
		return string(q.Kind) + ":" + strings.TrimRight(address, "/")
	}
	same := func(q *GitProvider) bool { return at(q) == at(p) && !q.OfInstallation() }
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
		p.ID = at(p) + "#" + p.Login
		stored = append(stored, p)
	}
	if err := SaveGitProviders(stateDir, stored); err != nil {
		return fmt.Errorf("%w: %w", ErrNotSaved, err)
	}
	return nil
}

// project is what the daemon knows about a clone.
type project struct {
	// Address and Used are of the last time that a person began work in it.
	Address  string         `json:"address,omitempty"`
	Used     time.Time      `json:"used,omitzero"`
	Accounts []boundAccount `json:"accounts"`
}

// boundAccount is the account that a project uses at a git server.
type boundAccount struct {
	Server string `json:"server"`
	ID     string `json:"id"`
	Login  string `json:"login,omitempty"`
}

func (b boundAccount) is(l gitLogin) bool {
	if GitServer(l.address) != b.Server {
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
// that of another person. A project that has none yet gets that of the server. config is
// for a clone of an earlier version, whose settings alone name its account.
func (p *project) loginOf(logins []gitLogin, address, config string) (gitLogin, bool) {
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
	return chooseLogin(logins, address, config)
}

// signedInAt says whether the account of the project at a server is one that a person signed in to.
func (p *project) signedInAt(logins []gitLogin, server string) bool {
	if p == nil || !slices.ContainsFunc(p.Accounts, func(b boundAccount) bool { return b.Server == server }) {
		return false
	}
	l, found := p.loginOf(logins, server, "")
	return found && l.signedIn != nil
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
			b := boundAccount{GitServer(l.address), l.id, l.login}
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

// SameRepository compares two addresses of repositories.
func SameRepository(a, b string) bool {
	plain := func(s string) string {
		return strings.ToLower(strings.TrimSuffix(strings.TrimRight(WithoutUser(s), "/"), ".git"))
	}
	return plain(a) == plain(b)
}

// Accounts are the stored accounts in the order in which they are asked for a
// repository: that of the project first, then the one that the person takes for new work,
// then the newest one.
func (r *Runtime) Accounts(address string) ([]*GitProvider, error) {
	accounts, _, err := accountsFor(r.stateDir, address)
	return accounts, err
}

// GitAccounts are the accounts that the daemon asks with about a repository, in the order
// of Accounts, and that of the embedded Gitea. A project that has an account asks with no
// other one at its server: nothing is written there in the name of somebody else.
func GitAccounts(stateDir, address string) ([]*GitProvider, error) {
	accounts, its, err := accountsFor(stateDir, address)
	if err != nil {
		return nil, err
	}
	accounts = slices.DeleteFunc(accounts, func(p *GitProvider) bool {
		return p.Token == "" || its != nil && GitServer(p.RepoURL) == its.Server && !its.is(p.login())
	})
	if l := giteaLogin(stateDir); l.password != "" {
		accounts = append(accounts, &GitProvider{Kind: GitProviderGitea, RepoURL: l.address, User: l.user, Token: l.password})
	}
	return accounts, nil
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
		if p.Address == "" {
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
	err := changeProjects(r.stateDir, func(all map[string]*project) bool {
		clone := filepath.Base(dir)
		if all[clone] == nil {
			all[clone] = &project{Accounts: []boundAccount{}}
		}
		all[clone].Address, all[clone].Used = WithoutUser(address), time.Now().UTC()
		return true
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: the list of projects cannot be written: %v\n", err)
	}
}
