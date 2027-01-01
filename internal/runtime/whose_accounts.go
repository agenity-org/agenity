package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/rights"
)

// An account at a Git server belongs to whoever has connected it, and one that comes with the installation to everybody who
// uses it. A project goes on with the account that it was opened with, for all who order work there; one that has none gets that
// of somebody who has had work begun there, and never that of anybody else (docs/adr/0062, 5).

func (l gitLogin) ofInstallation() bool {
	return l.id == string(GitProviderEmbedded) || strings.HasPrefix(l.id, ofInstallation(""))
}

// ServesFor says whether somebody can begin work with an account.
func (p *GitProvider) ServesFor(person string) bool {
	return p.Person == person && person != NoPerson || p.OfInstallation() || p.ID == string(GitProviderEmbedded)
}

// thatServe are the logins of some people, and those of the installation.
func thatServe(logins []gitLogin, people []string) []gitLogin {
	return slices.DeleteFunc(slices.Clone(logins), func(l gitLogin) bool { return !l.ofInstallation() && !slices.Contains(people, l.person) })
}

// begunBy are the people who have had work begun in a clone or a repository. What nobody has noted is from before somebody else
// came, and so the first person's.
func begunBy(stateDir, key string) (people []string) {
	had := map[string][]hadBy{}
	b, err := os.ReadFile(filepath.Join(stateDir, whoseFiles))
	if err == nil {
		err = json.Unmarshal(b, &had)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "[rights] whose the files of the projects are cannot be read, so they get no Git account: %v\n", err)
		return nil
	}
	all, noted := had[key]
	if !noted {
		return []string{""}
	}
	for _, one := range all {
		if one.By != NoPerson && !slices.Contains(people, one.By) {
			people = append(people, one.By)
		}
	}
	return people
}

// GitAccountsOf are the accounts with which somebody can begin work.
func (r *Runtime) GitAccountsOf(person string) ([]*GitProvider, error) {
	all, err := LoadGitProviders(r.stateDir)
	return slices.DeleteFunc(all, func(p *GitProvider) bool { return !p.ServesFor(person) }), err
}

// GitAccountOf is one of those that a person can take for a repository, nil when it is none of them.
func (r *Runtime) GitAccountOf(person, id, address string) (*GitProvider, error) {
	all, err := LoadGitProviders(r.stateDir)
	if err != nil {
		return nil, err
	}
	may, err := r.mayTake(person, address)
	i := slices.IndexFunc(all, func(p *GitProvider) bool { return p.ID == id && may(p) })
	if err != nil || i < 0 {
		return nil, err
	}
	return all[i], nil
}

// mayTake says with which accounts somebody can work in a repository: theirs, those of the installation, and the one that it has
// already in a project where they order work.
func (r *Runtime) mayTake(person, address string) (func(*GitProvider) bool, error) {
	book := r.rights.Load()
	projects, err := readProjects(r.stateDir)
	if err != nil || book == nil || address == "" {
		return func(p *GitProvider) bool { return p.ServesFor(person) }, err
	}
	var its []boundAccount
	r.mu.Lock()
	for _, d := range r.desired {
		if d.far != nil && !d.far.NoAccount && SameRepository(d.far.Repo, address) && book.In(d.spec.Team, person).Has(rights.OrderWork) {
			its = append(its, d.far.gitAccount())
		}
	}
	r.mu.Unlock()
	r.hadMu.Lock()
	defer r.hadMu.Unlock()
	for clone, p := range projects {
		if p.Address != "" && SameRepository(p.Address, address) && slices.ContainsFunc(r.readHadLocked()[cloneKey(clone)], func(one hadBy) bool {
			return book.In(one.Project, person).Has(rights.OrderWork)
		}) {
			its = append(its, p.Accounts...)
		}
	}
	return func(p *GitProvider) bool {
		return p.ServesFor(person) || slices.ContainsFunc(its, func(b boundAccount) bool { return b.is(p.login()) })
	}, nil
}

// goesOnWith says whether an agent of a project goes on with an account: whoever connected it orders work there, or has ordered
// this where there is no project.
func (r *Runtime) goesOnWith(l gitLogin, project, orderer string) bool {
	book := r.rights.Load()
	return book == nil || l.ofInstallation() || book.In(project, l.person).Has(rights.OrderWork) || l.person == orderer && !book.Known(project)
}

// stillHas is the account whose token an agent gets in its environment, "" when it has that one not any more.
func (r *Runtime) stillHas(spec SpawnSpec, account string) string {
	if account == "" || r.rights.Load() == nil {
		return account
	}
	all, err := LoadGitProviders(r.stateDir)
	if err != nil {
		return ""
	}
	i := slices.IndexFunc(all, func(p *GitProvider) bool { return p.ID == account })
	if i >= 0 && !all[i].ServesFor(spec.For) && !r.goesOnWith(all[i].login(), spec.Team, spec.For) {
		return ""
	}
	return account
}

// accountsLeave ends that some projects go on with the Git accounts of somebody who orders no work there any more.
func (r *Runtime) accountsLeave(person string, left func(project string) bool) {
	book := r.rights.Load()
	if book == nil {
		return
	}
	type place struct{ key, project string }
	var works []place // also those that nobody has noted, which are from before
	r.mu.Lock()
	for _, d := range r.desired {
		if d.id == itselfID || d.spec.seat != nil || !left(d.spec.Team) {
			continue
		}
		if clone, is := r.cloneOf(d.spec.folder.real); is && d.spec.folder.real != "" {
			works = append(works, place{cloneKey(clone), d.spec.Team})
		}
		if d.repo != nil && *d.repo != "" {
			works = append(works, place{repoKey(*d.repo), d.spec.Team})
		}
	}
	r.mu.Unlock()

	ends, changed := map[string]bool{}, false
	r.hadMu.Lock()
	had := r.readHadLocked()
	for _, one := range works {
		if _, noted := had[one.key]; !noted && person == "" {
			had[one.key], changed = []hadBy{{one.project, NoPerson}}, true
		}
	}
	for key, all := range had {
		its, goesOn := false, false
		for i, one := range all {
			if left(one.Project) {
				its = true
				if one.By == person {
					all[i].By, changed = NoPerson, true
				}
			} else {
				goesOn = goesOn || book.In(one.Project, person).Has(rights.OrderWork)
			}
		}
		if clone, is := strings.CutPrefix(key, "clone:"); is && its && !goesOn {
			ends[clone] = true
		}
	}
	if changed {
		r.writeHadLocked()
	}
	r.hadMu.Unlock()

	err := changeProjects(r.stateDir, func(all map[string]*project) (changed bool) {
		for clone, p := range all {
			if ends[clone] {
				n := len(p.Accounts)
				p.Accounts = slices.DeleteFunc(p.Accounts, func(b boundAccount) bool { return b.Person == person && !(gitLogin{id: b.ID}).ofInstallation() })
				changed = changed || len(p.Accounts) < n
			}
		}
		return changed
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[rights] a project still has the Git account of somebody who is not in it any more: %v\n", err)
	}
}

// accountsGoTo keeps the Git accounts of a person whose ID is another one now.
func (r *Runtime) accountsGoTo(was, now string) {
	err := r.accountsBecome(was, now, func(boundAccount) bool { return true }, func(string) bool { return true })
	err = errors.Join(err, changeGitApps(r.stateDir, func(all []*gitApp) ([]*gitApp, bool) {
		changed := false
		for _, a := range all {
			if name, has := a.Commits[was]; has {
				a.Commits[now], changed = name, true
				delete(a.Commits, was)
			}
		}
		return all, changed
	}))
	if err != nil {
		fmt.Fprintf(os.Stderr, "[rights] the Git accounts of a person whose ID is another one now: %v\n", err)
	}
}

// GitStays makes an account of somebody who is taken out the first person's. The projects in which that one orders work go on
// with it. The others do not: whoever goes on there opens them with an account of their own.
func (r *Runtime) GitStays(id, was string) error {
	accounts, err := LoadGitProviders(r.stateDir)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(accounts, func(p *GitProvider) bool { return p.ID == id && p.Person == was })
	if i < 0 {
		return nil
	}
	its, book := accounts[i].login(), r.rights.Load()
	return r.accountsBecome(was, "", func(b boundAccount) bool { return b.is(its) }, func(project string) bool {
		return book == nil || book.In(project, "").Has(rights.OrderWork)
	})
}

// accountsBecome makes Git accounts of one person those of another, and in those projects that goOn it is still theirs.
func (r *Runtime) accountsBecome(was, now string, which func(boundAccount) bool, goOn func(project string) bool) error {
	becomes := func(b boundAccount) bool {
		return b.Person == was && !(gitLogin{id: b.ID}).ofInstallation() && which(b)
	}
	stays := map[string]bool{} // the clones in which nobody who goes on works with it
	r.hadMu.Lock()
	for key, all := range r.readHadLocked() {
		if clone, is := strings.CutPrefix(key, "clone:"); is && len(all) > 0 {
			stays[clone] = !slices.ContainsFunc(all, func(one hadBy) bool { return goOn(one.Project) })
		}
	}
	r.hadMu.Unlock()

	err := changeProjects(r.stateDir, func(all map[string]*project) (changed bool) {
		for clone, p := range all {
			if stays[clone] {
				continue
			}
			for i, b := range p.Accounts {
				if becomes(b) {
					p.Accounts[i].Person, changed = now, true
				}
			}
			if p.Before != nil && becomes(*p.Before) {
				p.Before.Person, changed = now, true
			}
		}
		return changed
	})
	r.mu.Lock()
	for _, d := range r.desired {
		if d.far == nil || !goOn(d.spec.Team) {
			continue
		}
		changed := false
		for _, b := range []*boundAccount{&d.far.Account, &d.far.App} {
			if b.Server != "" && becomes(*b) {
				b.Person, changed = now, true
			}
		}
		if changed {
			err = errors.Join(err, r.saveLocked(d))
		}
	}
	r.mu.Unlock()

	return errors.Join(err, func() error {
		gitProvidersMu.Lock()
		defer gitProvidersMu.Unlock()
		all, err := LoadGitProviders(r.stateDir)
		if err != nil {
			return err
		}
		changed := false
		for _, p := range all {
			if p.Short == nil && becomes(p.login().bound()) {
				p.Person, changed = now, true
			}
		}
		if !changed {
			return nil
		}
		return SaveGitProviders(r.stateDir, all)
	}(), changeGitApps(r.stateDir, func(all []*gitApp) ([]*gitApp, bool) {
		changed := false
		for _, a := range all {
			if becomes(a.account(r.stateDir).login().bound()) {
				a.Person, changed = now, true
			}
		}
		return all, changed
	}))
}
