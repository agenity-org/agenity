package runtime

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
)

// With which login a project works is a property of the project as it is now (docs/adr/0053): of the account
// that its clone is bound to. It does not hang on who asks, on the account that an agent began with, or on
// what else lies in this Agenity. When that login fails, whoever asks reads why, and gets no wider one instead.

// same says whether two are one account.
func (b boundAccount) same(other boundAccount) bool {
	if b.Server != other.Server || b.Person != other.Person {
		return false
	}
	if b.Login != "" && other.Login != "" { // see is
		return strings.EqualFold(b.Login, other.Login)
	}
	return b.ID == other.ID
}

// at is the account of a project at a Git server, nil when it has none there.
func (p *project) at(server string) *boundAccount {
	if i := slices.IndexFunc(p.Accounts, func(b boundAccount) bool { return b.Server == server }); i >= 0 {
		return &p.Accounts[i]
	}
	return nil
}

// accountNow is the account with which work on a repository goes on that began with one, or for which a person
// has picked one. It is that one as long as a project here has it. When the project has another one since, it is
// that, and an account that gives a login for this repository alone goes before one that reaches more. It is
// empty where nobody picked one and no project has one. may says with which accounts this work can go on: that of
// a project of others is not looked at (docs/adr/0062, 5).
func accountNow(stateDir, address string, began boundAccount, may func(boundAccount) bool) (boundAccount, error) {
	projects, err := readProjects(stateDir)
	if err != nil {
		return boundAccount{}, err
	}
	accounts, err := LoadGitProviders(stateDir)
	if err != nil {
		return boundAccount{}, err
	}
	server := GitServer(address)
	narrow := func(b *boundAccount) bool {
		return slices.ContainsFunc(accounts, func(p *GitProvider) bool { return p.Short != nil && b.is(p.login()) })
	}
	var last, instead *boundAccount // of the project that was used last, and of the last one that had this account
	var used, usedInstead time.Time
	for _, p := range projects {
		if p.Address == "" || !SameRepository(p.Address, address) {
			continue
		}
		now := p.at(server)
		if now == nil || !may(*now) {
			continue
		}
		if began.Server != "" && now.same(began) {
			return *now, nil
		}
		if began.Server != "" && p.Before != nil && p.Before.same(began) && (instead == nil || p.Used.After(usedInstead)) {
			instead, usedInstead = now, p.Used
		}
		if last == nil || p.Used.After(used) {
			last, used = now, p.Used
		}
	}
	switch {
	case instead != nil:
		return *instead, nil
	case last != nil && (began.Server == "" || narrow(last)):
		return *last, nil
	case narrow(&began):
		return began, nil
	}
	// No project here has it, as for a repository that is opened on another computer alone. An App takes it over as it
	// takes a project over, and then keeps it: when the App fails, the token is not good for it again.
	apps := slices.DeleteFunc(accounts, func(p *GitProvider) bool {
		return p.Short == nil || GitServer(p.RepoURL) != server || !may(p.login().bound()) || began.Server != "" && !p.insteadOf(began)
	})
	i := slices.IndexFunc(apps, func(p *GitProvider) bool { return p.Short.Took(address) })
	if i < 0 && began.Server != "" {
		if i = slices.IndexFunc(apps, func(p *GitProvider) bool { return p.Short.Enough(address) }); i >= 0 {
			apps[i].Short.Take(address)
		}
	}
	if i < 0 {
		return began, nil
	}
	return apps[i].login().bound(), nil
}

// insteadOf says whether an App can take the place of an account: of one of the same person, or of one that comes with the
// installation, which is nobody's.
func (p *GitProvider) insteadOf(b boundAccount) bool {
	return p.Person == b.Person || (gitLogin{id: b.ID}).ofInstallation()
}

// WorksWith is the account with which a person opens a repository for which they picked one. Two accounts are two
// projects (ProjectDir). But a project in which this person orders work, and whose account gives a login for this
// repository alone, is not opened with another one beside it, neither a token nor the App of somebody else, who would
// then say for all what agents may do there: whoever wants that takes the account out.
func (r *Runtime) WorksWith(person, address string, picked *GitProvider) (*GitProvider, error) {
	if GitServer(address) == "" || GitServer(address) != GitServer(picked.RepoURL) {
		return picked, nil
	}
	accounts, its, err := accountsFor(r.stateDir, address)
	if err != nil || its == nil {
		return picked, err
	}
	may, err := r.mayTake(person, address)
	if err != nil {
		return nil, err
	}
	for _, p := range accounts {
		if p.Short != nil && its.is(p.login()) && may(p) {
			return p, nil
		}
	}
	return picked, nil
}

// tokenNow says whose token an agent gets into its environment, "" when it gets none, and of which kinds of Git
// servers no other token may be there: a key that somebody keeps here for all agents is not the login of a project.
// A folder that is no clone of ours is no project, so there it is what the person picked. short are the services where its
// project has a login of its own, or may have one: then nothing else that signs in there goes to it. The token of
// somebody who orders no work in the project is not for it, see stillHas.
func (r *Runtime) tokenNow(spec SpawnSpec) (account string, noOther, short []GitProviderKind) {
	clone, is := r.cloneOf(spec.folder.real)
	if !is {
		return r.stillHas(spec, spec.GitProvider), nil, nil
	}
	var every []GitProviderKind
	for _, its := range forge.All() {
		every = append(every, its.Kind)
	}
	projects, err := readProjects(r.stateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: %s gets no token for git, because the list of projects cannot be read: %v\n", spec.Name, err)
		return "", every, every
	}
	accounts, err := LoadGitProviders(r.stateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: %s gets no token for git, because the list of accounts cannot be read: %v\n", spec.Name, err)
		return "", every, every
	}
	its := projects[filepath.Base(clone)]
	if its == nil {
		return r.stillHas(spec, spec.GitProvider), nil, nil
	}
	bound := its.Accounts // of a clone of which nobody noted the repository, those at each server that it names
	if its.Address != "" {
		server := GitServer(its.Address)
		if b := its.at(server); b != nil {
			bound = []boundAccount{*b}
		} else if l, has := its.loginOf(gitLogins(r.stateDir), its.Address, "", begunBy(r.stateDir, cloneKey(clone))); has { // this start binds it, see prepareClone
			bound = []boundAccount{l.bound()}
		} else {
			return "", nil, nil
		}
	}
	for _, b := range bound {
		kind, _, _ := strings.Cut(b.ID, ":")
		if isApp(b.ID) {
			kind = string(kindOfApp(r.stateDir, b.ID))
			short = append(short, GitProviderKind(kind))
		} else if b.ID == string(GitProviderEmbedded) {
			kind = string(BuiltInKind(r.stateDir))
		}
		id := ""
		for _, p := range accounts {
			if b.is(p.login()) && (id == "" || p.ID == b.ID) {
				id, kind = p.ID, string(p.Kind)
			}
		}
		noOther = append(noOther, GitProviderKind(kind))
		if account == "" || id == spec.GitProvider {
			account = cmp.Or(id, account)
		}
	}
	return r.stillHas(spec, account), noOther, short
}

// WithToken are the names of the agents that run and still have the token of an account in their environment. A
// project can work with another account since then, and they keep the old one until they start again. One that works on
// another computer has none: git asks there each time (farLogin).
func (r *Runtime) WithToken(account string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	names := []string{}
	for _, d := range r.desired {
		if info := r.info[r.byName[d.spec.Name]]; info != nil && !info.Exited && d.far == nil && slices.Contains(d.tokens, account) {
			names = append(names, d.spec.Name)
		}
	}
	slices.Sort(names)
	return names
}

// hasTokensOf are the accounts whose tokens an agent gets with this environment. It looks at what is there and not at
// how it came there: from the account of a person, from the clone (prepareWorkspace), from what is kept for all
// agents, or from the environment of Agenity.
func hasTokensOf(stateDir string, env []string) (accounts []string) {
	all, err := LoadGitProviders(stateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: nobody can say whose tokens an agent has, because the list of accounts cannot be read: %v\n", err)
		return nil
	}
	for _, p := range all {
		if p.Token != "" && !p.SignedIn() && slices.ContainsFunc(env, func(kv string) bool {
			_, value, _ := strings.Cut(kv, "=")
			return value == p.Token || strings.HasSuffix(value, ":"+p.Token) // see gitLogin.env
		}) {
			accounts = append(accounts, p.ID)
		}
	}
	return accounts
}

// signsInAt says whether a variable signs in at a service: its name tells it, or how its value begins. An old token of a
// company's own server under a name of its own tells neither.
func signsInAt(its forge.Entry) func(name, value string) bool {
	var words []string
	for _, token := range its.Tokens {
		words = append(words, regexp.QuoteMeta(strings.TrimSuffix(token, "_TOKEN")))
	}
	named := regexp.MustCompile(`(?i)(^|_)(` + strings.Join(words, "|") + `)_(.*_)?(TOKEN|PAT|KEY|SECRET|PASSWORD)$`)
	return func(name, value string) bool {
		_, secret, _ := strings.Cut(value, ":") // behind the name of an account
		return len(words) > 0 && named.MatchString(name) || its.Looks != nil && (its.Looks.MatchString(value) || its.Looks.MatchString(secret))
	}
}

// withoutSignIns is an environment without what signs in at these services, for an agent whose project has a login of its
// own there. What was set for this agent stays, for example the key of its model.
func withoutSignIns(agent string, env []string, set map[string]string, at []GitProviderKind) []string {
	for _, kind := range at {
		its, _ := forge.Of(kind)
		signs := signsInAt(its)
		env = slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
			name, value, _ := strings.Cut(kv, "=")
			if _, ours := set[name]; ours || value == "" || !signs(name, value) {
				return false
			}
			fmt.Fprintf(os.Stderr, "[chepherd-spawn-env] %s: it does not get %s, because its project has a login of its own at %s\n", agent, name, its.Name)
			return true
		})
	}
	return env
}
