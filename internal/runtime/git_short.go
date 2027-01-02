package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Some Git servers give a login for one repository alone, for the work that somebody has to do there,
// and it ends by itself (docs/adr/0053). An account of such a server has no token: whoever needs a
// login says for which repository, and gets one that is good now. Apps are the first
// that do it (git_app.go).

// Work is for what a login is.
type Work int

const (
	ByAgent   Work = iota // of an agent, and what Agenity reads for a project
	ByAgenity             // what only Agenity does: the state at a commit, a merge, what a person says on the Board
)

// ShortLogins is where an account gets such logins.
type ShortLogins interface {
	// LoginAt is a login for the repository at an address, and for no other one. An error is a *GitRefusal.
	LoginAt(address string, work Work) (user, password string, err error)
	// Reaches says whether the account may see the repository. In doubt not.
	Reaches(address string) bool
	// Enough says whether it may do there all that the agents of a project need. In doubt not.
	Enough(address string) bool
	// Took says whether it took a repository over that no project here has, see accountNow.
	Took(address string) bool
	// Take notes that.
	Take(address string)
	// Opened hears that a person opens the repository: the one that has the address now is meant.
	Opened(address string)
}

// at sees to it that the account has a login that is good now for the repository at an address.
func (p *GitProvider) at(stateDir, address string) (err error) {
	if p.Short == nil {
		return p.Fresh(stateDir)
	}
	p.User, p.Token, err = p.Short.LoginAt(address, ByAgent)
	return err
}

// Connected says whether it is an account that has a token, or gets a login when one is needed. One that rests is connected
// too: whoever wants to go on with it hears why not from Fresh, and no other one takes its place.
func (p *GitProvider) Connected() bool { return p.Token != "" || p.rests != "" || p.Short != nil }

// AsksEachTime says whether git asks the daemon each time that it needs a login of the account. So it does too where the
// program of somebody else speaks for the service: that one can be switched off or changed while an agent works.
func (p *GitProvider) AsksEachTime() bool { return p.SignedIn() || p.For != "" || p.Short != nil }

// shortAccount is the account with a login for the one repository at an address, nil where none gives
// such a one: that of its project, else one that reaches it, of somebody who has had work begun there.
func shortAccount(stateDir, address string, work Work) (*GitProvider, error) {
	accounts, its, err := accountsFor(stateDir, address)
	if err != nil {
		return nil, err
	}
	begun := begunBy(stateDir, repoKey(address))
	i := slices.IndexFunc(accounts, func(p *GitProvider) bool {
		if p.Short == nil || GitServer(p.RepoURL) != GitServer(address) {
			return false
		}
		if its != nil {
			return its.is(p.login())
		}
		return slices.ContainsFunc(begun, p.ServesFor) && p.Short.Reaches(address)
	})
	if i < 0 {
		return nil, nil
	}
	p := accounts[i]
	p.User, p.Token, err = p.Short.LoginAt(address, work)
	return p, err
}

// withShortLogins gives those of the accounts that need it a login for the repository at an address: that
// of an agent, because whoever asks with them only reads. One that gets none is left out where another
// account of the server is there, too.
func withShortLogins(stateDir, address string, accounts []*GitProvider) (ready []*GitProvider, err error) {
	others := false
	for _, p := range accounts {
		if p.Short != nil {
			if no := p.at(stateDir, address); no != nil {
				err = no
				continue
			}
		}
		others = others || GitServer(p.RepoURL) == GitServer(address)
		ready = append(ready, p)
	}
	if others {
		err = nil
	}
	return ready, err
}

// shortRepository is the repository of a clone whose login ends by itself: what a person opened it with,
// never what stands in its settings. One that nobody noted has none.
func (r *Runtime) shortRepository(dir string) (string, error) {
	its, err := r.notedRepository(dir)
	if err != nil || its == "" {
		return "", err
	}
	projects, err := readProjects(r.stateDir)
	if err != nil {
		return "", err
	}
	login, has := projects[filepath.Base(dir)].loginOf(gitLogins(r.stateDir), its, "", begunBy(r.stateDir, cloneKey(dir)))
	if !has || login.short == nil {
		return "", nil
	}
	return its, nil
}

// loginRepository is the repository for which alone the agents in a clone have a login, "" when they
// have the account of a person, or none.
func (r *Runtime) loginRepository(dir string) (string, error) {
	if its, err := r.builtInRepository(dir); err != nil || its != "" {
		return its, err
	}
	return r.shortRepository(dir)
}

// itsShort is itsRepository for the servers here: in a clone of ours it is what a person opened. In
// a folder that Agenity did not clone nobody knows who wrote the address, so an agent there has no
// project that would work with such an account.
func (r *Runtime) itsShort(folder, address string) (bool, error) {
	if !r.givesShort(address) {
		return true, nil
	}
	dir, is := r.cloneOf(folder)
	if !is {
		return !r.reachedShort(address), nil
	}
	its, err := r.shortRepository(dir)
	if errors.As(err, new(unclear)) { // nobody will ever know it
		return false, nil
	} else if err != nil {
		return false, err
	}
	return its == "" && !r.reachedShort(address) || its != "" && SameRepository(its, address), nil
}

// givesShort says whether an account at the server of an address gives logins for one repository.
func (r *Runtime) givesShort(address string) bool {
	return slices.ContainsFunc(gitLogins(r.stateDir), func(l gitLogin) bool { return l.short != nil && GitServer(l.address) == GitServer(address) })
}

// reachedShort says whether such an account would be used for an address of which no clone here is.
func (r *Runtime) reachedShort(address string) bool {
	accounts, its, err := accountsFor(r.stateDir, address)
	return err != nil || slices.ContainsFunc(accounts, func(p *GitProvider) bool {
		return p.Short != nil && GitServer(p.RepoURL) == GitServer(address) && (its != nil && its.is(p.login()) || its == nil && p.Short.Reaches(address))
	})
}

// MovesToShort gives the projects that work with a token the login of an account that needs none, where
// that one reaches their repository, may do there all that their agents need, and has shown it. It has to be one of the
// person whose token it is, and in the place of an account that comes with the installation one of somebody who has had
// work begun there: nobody's project goes over to the App of somebody else. Any other one stays as it is. It says
// how many moved, and which were left at each account.
func MovesToShort(stateDir string) (moved int, left map[string][]string, err error) {
	left = map[string][]string{}
	accounts, err := LoadGitProviders(stateDir)
	if err != nil {
		return 0, nil, err
	}
	projects, err := readProjects(stateDir)
	if err != nil {
		return 0, nil, err
	}
	var short []*GitProvider
	for _, p := range accounts {
		if p.Short != nil {
			short = append(short, p)
		}
	}
	for clone, its := range projects {
		server := GitServer(its.Address)
		i := slices.IndexFunc(its.Accounts, func(b boundAccount) bool { return b.Server == server })
		if its.Address == "" || server == "" || i < 0 || slices.ContainsFunc(short, func(p *GitProvider) bool { return its.Accounts[i].is(p.login()) }) {
			continue
		}
		was := its.Accounts[i]
		n := slices.IndexFunc(accounts, func(p *GitProvider) bool { return p.Short == nil && was.is(p.login()) })
		begun := []string{was.Person}
		if (gitLogin{id: was.ID}).ofInstallation() {
			begun = begunBy(stateDir, cloneKey(clone))
		}
		var to *GitProvider
		for _, p := range short {
			if GitServer(p.RepoURL) != server || !slices.ContainsFunc(begun, p.ServesFor) || !p.Short.Enough(its.Address) {
				continue
			}
			if _, _, err := p.Short.LoginAt(its.Address, ByAgent); err != nil {
				fmt.Fprintf(os.Stderr, "runtime: %s goes on with its token: %v\n", clone, err)
				continue
			}
			to = p
			break
		}
		if to == nil {
			if n >= 0 && !its.Used.IsZero() {
				left[accounts[n].ID] = append(left[accounts[n].ID], pathOfRepository(its.Address))
			}
			continue
		}
		if err := changeProjects(stateDir, func(all map[string]*project) bool {
			now := all[clone]
			if now == nil || i >= len(now.Accounts) || now.Accounts[i] != was || !SameRepository(now.Address, its.Address) {
				return false
			}
			now.Accounts[i] = to.login().bound()
			if n >= 0 {
				now.Before = &was
			}
			moved++
			return true
		}); err != nil {
			return moved, left, err
		}
	}
	for id := range left {
		slices.Sort(left[id])
		left[id] = slices.Compact(left[id])
	}
	return moved, left, nil
}

// backFromShort gives the projects of an account that goes the one that they had before, where it is
// still connected.
func backFromShort(stateDir string, gone *GitProvider) error {
	logins := gitLogins(stateDir)
	return changeProjects(stateDir, func(all map[string]*project) (changed bool) {
		for _, p := range all {
			for i, b := range p.Accounts {
				if !b.is(gone.login()) {
					continue
				}
				if l, is := gone.Short.(appLogins); is && l.app.Meant[plainAddress(p.Address)] != p.Number { // for the next App here
					p.Number, changed = l.app.Meant[plainAddress(p.Address)], true
				}
				if p.Before != nil && p.Before.Server == b.Server && slices.ContainsFunc(logins, p.Before.is) {
					p.Accounts[i], p.Before, changed = *p.Before, nil, true
				}
			}
		}
		return changed
	})
}

// pathOfRepository is owner/name out of an address.
func pathOfRepository(address string) string {
	address = strings.TrimSuffix(strings.TrimRight(WithoutUser(address), "/"), ".git")
	return strings.TrimPrefix(address, GitServer(address)+"/")
}
