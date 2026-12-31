package runtime

import (
	"cmp"
	"slices"
)

// A Git account belongs to the person who connected it (people.GitAccount). Everybody here works with it, and it stays
// when they leave only on the word of the first person. What their agents commit carries the name of the person
// whose work it is, also with the App of somebody else.

func (r *Runtime) people() People {
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	return r.itself.people
}

// whoseAccount is who has connected a Git account, "" for the first person.
func (r *Runtime) whoseAccount(id string) string {
	if p := r.people(); p != nil {
		return p.WhoseAccount(WithoutUser(id))
	}
	return ""
}

// GitAccountUse is what goes with an account, for whoever decides about it.
type GitAccountUse struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	App          bool     `json:"app,omitzero"`
	Organization bool     `json:"organization,omitzero"` // it is an App of an organization, and so not only theirs
	Settings     string   `json:"settings,omitempty"`    // where the App is at GitHub
	Projects     []string `json:"projects"`              // that work with it
}

// UseOfGitAccounts says of those of these accounts that are still connected what goes with them.
func UseOfGitAccounts(stateDir string, ids []string) ([]GitAccountUse, error) {
	accounts, err := LoadGitProviders(stateDir)
	if err != nil {
		return nil, err
	}
	projects, err := readProjects(stateDir)
	if err != nil {
		return nil, err
	}
	all := []GitAccountUse{}
	for _, p := range accounts {
		if !slices.Contains(ids, WithoutUser(p.ID)) || p.OfInstallation() {
			continue
		}
		use := GitAccountUse{ID: p.ID, Name: p.Name(), Projects: []string{}}
		if l, is := p.Short.(appLogins); is {
			use.App, use.Organization, use.Settings = true, l.app.Organization, l.app.app().Settings()
		}
		for _, one := range projects {
			if !one.Used.IsZero() && one.Address != "" && slices.ContainsFunc(one.Accounts, func(b boundAccount) bool { return b.is(p.login()) }) {
				use.Projects = append(use.Projects, pathOfRepository(one.Address))
			}
		}
		slices.Sort(use.Projects)
		use.Projects = slices.Compact(use.Projects)
		all = append(all, use)
	}
	return all, nil
}

// DisconnectGit takes an account out. The Apps at its server keep as whom its person commits: with the token goes the
// only place where that stood.
func (r *Runtime) DisconnectGit(id string) error {
	accounts, err := LoadGitProviders(r.stateDir)
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(accounts, func(p *GitProvider) bool { return p.ID == id }); i >= 0 && accounts[i].commits() {
		p, whose := accounts[i], r.whoseAccount(id)
		if err := changeGitApps(r.stateDir, func(all []*gitApp) ([]*gitApp, bool) {
			changed := false
			for _, a := range all {
				if GitServer(a.Server) != GitServer(p.RepoURL) {
					continue
				}
				if a.Commits == nil {
					a.Commits = map[string]commitName{}
				}
				a.Commits[whose], changed = commitName{p.CommitName, p.CommitEmail}, true
			}
			return all, changed
		}); err != nil {
			return err
		}
	}
	return DeleteGitProvider(r.stateDir, id)
}

// ForgetCommitName drops as whom somebody commits who was taken out.
func ForgetCommitName(stateDir, person string) error {
	return changeGitApps(stateDir, func(all []*gitApp) ([]*gitApp, bool) {
		changed := false
		for _, a := range all {
			if _, has := a.Commits[person]; has {
				delete(a.Commits, person)
				changed = true
			}
		}
		return all, changed
	})
}

// commitName is as whom somebody commits.
type commitName struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// commits says whether this is a token that says as whom its person commits.
func (p *GitProvider) commits() bool {
	return p.Short == nil && p.CommitName != "" && p.CommitEmail != "" && p.CommitEmail != nobody.email
}

// commitsFor is whose name the commits of an agent carry that works for a person, "" the first one. With a token it is
// that of the account. An App is nobody, so there it is that person: as in their own account at this server, else
// with the name that they have here, and with no address, because nobody has said that theirs may be published.
func (r *Runtime) commitsFor(person string, account *GitProvider) gitIdentity {
	l, is := account.Short.(appLogins)
	if !is {
		return gitIdentity{account.CommitName, account.CommitEmail}
	}
	if accounts, err := LoadGitProviders(r.stateDir); err == nil {
		slices.SortStableFunc(accounts, func(p, q *GitProvider) int { return q.RegisteredAt.Compare(p.RegisteredAt) })
		for _, p := range accounts {
			if p.commits() && GitServer(p.RepoURL) == GitServer(account.RepoURL) && r.whoseAccount(p.ID) == person {
				return gitIdentity{p.CommitName, p.CommitEmail}
			}
		}
	}
	if id, has := l.app.Commits[person]; has {
		return gitIdentity{id.Name, id.Email}
	}
	if l.app.Name != "" && r.whoseAccount(account.ID) == person {
		return gitIdentity{l.app.Name, l.app.Email}
	}
	return gitIdentity{cmp.Or(plainName(r.NameOfPerson(person)), nobody.name), nobody.email}
}

// follows gives an App what a person said about the one before it of the same owner.
func (a *gitApp) follows(was *gitApp) {
	a.Workflows = was.Workflows
	for person, id := range was.Commits {
		if _, has := a.Commits[person]; !has {
			if a.Commits == nil {
				a.Commits = map[string]commitName{}
			}
			a.Commits[person] = id
		}
	}
	for address, number := range was.Meant {
		if a.Meant[address] == 0 {
			a.means(address, number)
		}
	}
	for address := range was.Took {
		if a.Took == nil {
			a.Took = map[string]bool{}
		}
		a.Took[address] = true
	}
}

// numbersOf are the repositories that projects mean by their address, as an App knew them that is gone.
func numbersOf(stateDir, server string) (map[string]int64, error) {
	projects, err := readProjects(stateDir)
	numbers := map[string]int64{}
	for _, p := range projects {
		if p.Number != 0 && GitServer(p.Address) == GitServer(server) {
			numbers[plainAddress(p.Address)] = p.Number
		}
	}
	return numbers, err
}
