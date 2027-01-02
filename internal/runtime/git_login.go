package runtime

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/forge"
)

// gitLogin is an account at a git server. The settings of a clone name the
// variable that holds it, and every agent that starts in the clone gets the value
// in its environment (prepareWorkspace); the daemon's own `git clone` works in
// the same way. So the password is in no address, on no command line and in no
// file but the encrypted list of git servers. The token of an account that a person
// signed in to does not get that far, and neither does the login of a project at the
// built-in Git server: git asks the daemon for it (GitLoginFor), and the variable has
// only the program that asks.
type gitLogin struct {
	address        string // of the server, or of the one repository that it was given for
	user, password string
	variable       string
	id, login      string // of the account, see boundAccount
	person         string // who has connected it
	// signedIn is the account when a person signed in to it, or when it is for the program of somebody else, else nil.
	signedIn *GitProvider
	// builtIn is the built-in Git server. Each project has a login of its own there, so there is
	// no password here before fresh says of which one, and that of the administrator is in none.
	builtIn bool
	// short is the account when it gives a login for one repository each time (git_short.go), else nil.
	short *GitProvider
}

// fresh sees to it that the password is there and good now, for the repository that it is for.
func (l *gitLogin) fresh(stateDir, repository string) (err error) {
	switch {
	case l.builtIn:
		l.user, l.password, err = builtInLoginAt(stateDir, repository)
	case l.short != nil:
		l.user, l.password, err = l.short.Short.LoginAt(repository, ByAgent)
	case l.signedIn != nil:
		err = l.signedIn.Fresh(stateDir)
		l.user, l.password = l.signedIn.User, l.signedIn.Token
	}
	return err
}

// bound is the account as a project notes it.
func (l gitLogin) bound() boundAccount {
	return boundAccount{GitServer(l.address), l.id, l.login, l.person}
}

// asked says whether git asks the daemon for it, each time that it needs it.
func (l gitLogin) asked() bool { return l.signedIn != nil || l.builtIn || l.short != nil }

// GitServer is the server of an address, as git compares it: https://host:port.
// It is empty for an address that is not for http.
func GitServer(address string) string {
	scheme, rest, _ := strings.Cut(WithoutUser(address), "://")
	if scheme = strings.ToLower(scheme); scheme != "https" && scheme != "http" {
		return ""
	}
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		rest = rest[:end]
	}
	return scheme + "://" + strings.ToLower(rest)
}

// pair is what git gets. With a token the name is only a placeholder.
func (l gitLogin) pair() (user, password string) { return cmp.Or(l.user, "oauth2"), l.password }

func (l gitLogin) env() string {
	user, password := l.pair()
	return l.variable + "=" + user + ":" + password
}

// helper answers git, which asks it only for the server that it is set for.
func (l gitLogin) helper() string {
	if l.asked() { // an agent from before that has no variable, and mostly the program
		return `!f() { test "$1" = get && "${` + l.variable + `:-agenity}" ` + GitLoginCommand + `; }; f`
	}
	return strings.ReplaceAll(`!f() { test "$1" = get && test -n "$LOGIN" && printf 'username=%s\npassword=%s\n' "${LOGIN%%:*}" "${LOGIN#*:}"; }; f`, "LOGIN", l.variable)
}

func (p *GitProvider) login() gitLogin {
	sum := sha256.Sum256([]byte(p.ID))
	l := gitLogin{address: p.RepoURL, user: p.User, password: p.Token, variable: fmt.Sprintf("AGENITY_GIT_%X", sum[:6]), id: p.ID, login: p.Login, person: p.Person}
	if p.SignedIn() || p.For != "" {
		l.variable, l.signedIn = fmt.Sprintf("AGENITY_GIT_ASK_%X", sum[:6]), p
	} else if p.Short != nil {
		l.variable, l.short, l.password = fmt.Sprintf("%s%X", AppVariable, sum[:6]), p, ""
	}
	return l
}

// AppVariable is how the variable in the settings of a clone begins whose login is one of an App.
const AppVariable = "AGENITY_GIT_ASK_APP_"

// builtInLogin is the account of a project at the built-in Git server, whichever project it is. It
// goes by the name of the administrator, as the projects of earlier versions know it. Those had
// the login itself in AGENITY_GIT_BUILTIN.
func builtInLogin(stateDir string) gitLogin {
	is := builtInAdmin(stateDir)
	if is.Address == "" {
		return gitLogin{}
	}
	return gitLogin{address: is.Address, variable: "AGENITY_GIT_ASK_BUILTIN", id: string(GitProviderEmbedded), login: is.User, builtIn: true}
}

// BuiltInGit is the address of the built-in Git server, "" where nobody has used it. Only Agenity
// and its agents reach it.
func (r *Runtime) BuiltInGit() string { return builtInLogin(r.stateDir).address }

// gitLogins are the logins that projects can have: those at the built-in Git server, and
// those of the stored git servers.
func gitLogins(stateDir string) []gitLogin {
	logins := []gitLogin{builtInLogin(stateDir)}
	providers, err := LoadGitProviders(stateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: the list of git servers cannot be read: %v\n", err)
	}
	for _, p := range providers {
		if !p.Rests() {
			logins = append(logins, p.login())
		}
	}
	// For a project that has no account of its own yet, the one that the person chose counts.
	if s, err := readSetup(stateDir); err == nil && s.GitAccount != "" {
		if i := slices.IndexFunc(logins, func(l gitLogin) bool { return l.id == s.GitAccount }); i > 0 {
			chosen := logins[i]
			logins = slices.Insert(slices.Delete(logins, i, i+1), 0, chosen)
		}
	}
	return slices.DeleteFunc(logins, func(l gitLogin) bool { return l.password == "" && !l.builtIn && l.short == nil })
}

// chooseLogin takes the login for an address: the one that the settings of the
// clone name, otherwise the one that was given for the longest part of the address.
func chooseLogin(logins []gitLogin, address, config string) (best gitLogin, found bool) {
	var rank []int
	for _, l := range logins {
		if GitServer(l.address) != GitServer(address) || l.short != nil && !l.short.Short.Reaches(address) {
			continue
		}
		r := []int{strings.LastIndex(config, l.variable), 0}
		if l.short != nil { // before a token, which reaches more than this repository, when it may do enough
			if r[1] = len(address); !l.short.Short.Enough(address) {
				r[1] = -1
			}
		} else if strings.HasPrefix(address, l.address) {
			r[1] = len(l.address)
		}
		if !found || slices.Compare(r, rank) > 0 {
			best, rank, found = l, r, true
		}
	}
	return best, found
}

// mostPasswords is how many a clone may bring into the list of git servers, and how
// many accounts of one server an address can add to. Each one writes the whole list
// again, and an agent can write as many addresses into its clone as it likes.
const mostPasswords = 20

// keepGitLogin stores the name and the password that stood in an address, and
// returns their login. A git server that has no password gets it. One that has
// another password keeps that, and this one gets an entry of its own. It is the account
// of this person.
func keepGitLogin(stateDir, address, user, password, person string) (gitLogin, error) {
	server := GitServer(address)
	if own := builtInAdmin(stateDir); own.Address != "" && (server == GitServer(own.Address) || user == own.User && password == own.Password) {
		return builtInLogin(stateDir), nil // of the built-in Git server, maybe at a former address; what stood there is not needed
	}
	if why := BuiltInGitRests(address); why != "" {
		return gitLogin{}, errors.New(why) // it is the login of Agenity itself, and not one of a person
	}
	if server == "" {
		return gitLogin{}, errors.New("it is not the address of a git server for http")
	}
	gitProvidersMu.Lock()
	defer gitProvidersMu.Unlock()
	providers, err := LoadGitProviders(stateDir)
	if err != nil {
		return gitLogin{}, err
	}
	login := func(p *GitProvider) gitLogin {
		if p.Rests() {
			return gitLogin{} // it is kept, and goes nowhere
		}
		return p.login()
	}
	var p *GitProvider
	accounts := 0
	for _, q := range providers {
		if GitServer(q.RepoURL) != server || q.OfInstallation() && q.Token == "" || q.Short != nil || !q.ServesFor(person) {
			continue
		}
		accounts++
		its := cmp.Or(q.Token, q.rests)
		if its == password && (user == "" || q.User == user || q.SignedIn()) {
			return login(q), nil
		}
		if its == password && q.User == "" || its == "" && p == nil {
			p = q
		}
	}
	if p == nil && accounts >= mostPasswords {
		return gitLogin{}, fmt.Errorf("the list has %d accounts for %s; remove those that you do not know", accounts, server)
	}
	if p == nil {
		kind := kindOf(stateDir, server)
		id := string(kind) + ":" + server
		p = &GitProvider{ID: id, Kind: kind, RepoURL: server, DisplayName: address, RegisteredAt: time.Now().UTC(), Person: person}
		for n := 2; slices.ContainsFunc(providers, func(q *GitProvider) bool { return q.ID == p.ID }); n++ {
			p.ID = fmt.Sprintf("%s#%d", id, n)
		}
		providers = append(providers, p)
	}
	if cmp.Or(p.Token, p.rests) != password {
		p.Login, p.CommitName, p.CommitEmail = "", "", "" // maybe another person
	}
	p.User, p.Token = cmp.Or(user, p.User), password
	return login(p), SaveGitProviders(stateDir, providers)
}

// CloneRepository clones a repository into dir, unless one is there. With `keep`
// the password is stored when it has worked, and the agents that start in the clone
// get it. Without, it is only for the clone: the token of another git server. A project
// at the built-in one is cloned with its own login, and nobody has to give that.
func (r *Runtime) CloneRepository(person, dir, address, user, password string, keep bool) error {
	if l := builtInLogin(r.stateDir); password == "" && builtInPath(r.stateDir, address) != "" {
		if err := l.fresh(r.stateDir, address); err != nil {
			return err
		}
		return r.clone(person, dir, address, &GitProvider{User: l.user, Token: l.password}, func() (gitLogin, error) { return l, nil })
	}
	return r.clone(person, dir, address, &GitProvider{User: user, Token: password}, func() (gitLogin, error) {
		if password == "" || !keep {
			return gitLogin{}, nil
		}
		return keepGitLogin(r.stateDir, address, user, password, person)
	})
}

// CloneSignedIn does it with an account that a person signed in to, which the agents in the
// clone get. Its token is stored already, and may be another one when the clone is done.
func (r *Runtime) CloneSignedIn(person, dir, address string, account *GitProvider) error {
	return r.clone(person, dir, address, account, func() (gitLogin, error) { return account.login(), nil })
}

func (r *Runtime) clone(person, dir, address string, as *GitProvider, kept func() (gitLogin, error)) error {
	if its, err := r.RepositoryDir(dir, address); err != nil {
		return err
	} else if its != dir {
		return fmt.Errorf("the folder %s is of another project than %s", filepath.Base(dir), WithoutUser(address))
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); os.IsNotExist(err) {
		if err := as.at(r.stateDir, address); err != nil {
			return err
		}
		err := cloneInto(dir, 0o755, func(fresh string) error {
			// All branches: a lead reads what its helper has pushed on another one.
			return gitWith(address, as.User, as.Token, fresh, 0, "clone", "--progress", "--depth=1", "--no-single-branch", "--", address, fresh).
				withoutTheirs(r.forOthers(address, person)).at(address, as.Token)
		})
		if err != nil {
			return cloneRefusal(address, err)
		}
		r.fetched.Store(dir, time.Now())
	}
	r.workspaceMu.Lock()
	defer r.workspaceMu.Unlock()
	_, err := cloneServers(r.stateDir, filepath.Base(dir), nil, GitServer(address))
	if err == nil {
		var l gitLogin
		if l, err = kept(); err == nil && (l.password != "" || l.builtIn || l.short != nil) {
			_, err = prepareClone(r.stateDir, dir, l)
		}
	}
	if err != nil && !errors.Is(err, fs.ErrPermission) { // see prepareWorkspace
		fmt.Fprintf(os.Stderr, "runtime: the agents in the clone of %s may not be able to fetch and push: %v\n", address, err)
	}
	r.useProject(dir, address)
	if as.Short != nil {
		as.Short.Opened(address)
	}
	return nil
}

// cloneServers returns the git servers whose logins the agents of a clone get. An
// agent can write any address into the settings of its clone, and the next one there
// would get the login of that server too. So the daemon keeps the list where no agent
// writes: the server that it cloned from, given in add, and for a clone of an earlier
// version those that it finds there when it sees it for the first time.
func cloneServers(stateDir, clone string, found []string, add ...string) ([]string, error) {
	all, err := readCloneServers(stateDir)
	if err != nil {
		return nil, err
	}
	servers, known := all[clone]
	if !known {
		if len(found) > mostPasswords {
			return nil, fmt.Errorf("the settings of a clone name %d git servers, so its agents get no login", len(found))
		}
		servers = found
	}
	n := len(servers)
	for _, s := range add {
		if s != "" && !slices.Contains(servers, s) {
			servers = append(servers, s)
		}
	}
	if known && len(servers) == n {
		return servers, nil
	}
	all[clone] = servers
	b, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return nil, err
	}
	path := cloneServersPath(stateDir)
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return nil, err
	}
	return servers, os.Rename(path+".tmp", path)
}

func cloneServersPath(stateDir string) string {
	return filepath.Join(stateDir, "clone-servers.json")
}

func readCloneServers(stateDir string) (all map[string][]string, err error) {
	all = map[string][]string{}
	b, err := os.ReadFile(cloneServersPath(stateDir))
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, err
	}
	return all, json.Unmarshal(b, &all)
}

// notToCommit are the files that Agenity puts into the folder of an agent, and what the tools of connectors leave there.
func notToCommit() []string {
	all := []string{".mcp.json"}
	for _, folder := range connectors.Here.Leaves() {
		all = append(all, folder+"/")
	}
	return append(all, ".agenity/")
}

var (
	urlLine  = regexp.MustCompile(`(?mi)^[ \t]*(?:push)?url[ \t]*=.*$`)
	unquoted = strings.NewReplacer(`\\`, `\`, `\"`, `"`, `"`, ``)
)

// addressIn is the address in a line of the settings of a repository.
func addressIn(line string) string {
	_, address, _ := strings.Cut(line, "=")
	return unquoted.Replace(strings.TrimSpace(address))
}

// urlsIn are the addresses in the settings of a repository.
func urlsIn(config string) (addresses []string) {
	for _, line := range urlLine.FindAllString(config, -1) {
		addresses = append(addresses, addressIn(line))
	}
	return addresses
}

var branchLine = regexp.MustCompile(`(?m)^([ \t]*fetch[ \t]*=[ \t]*\+)refs/heads/([^\s:*]+):refs/remotes/([^\s/:*]+)/([^\s:*]+)[ \t]*$`)

// allBranches lets a clone hear of every branch of its server. An earlier version made clones that
// know the main one alone: there `git fetch` says nothing of what another agent has pushed.
func allBranches(config string) string {
	return branchLine.ReplaceAllStringFunc(config, func(line string) string {
		m := branchLine.FindStringSubmatch(line)
		if m[2] != m[4] { // somebody wants it under another name
			return line
		}
		return m[1] + "refs/heads/*:refs/remotes/" + m[3] + "/*"
	})
}

// prepareClone makes a repository in the state folder ready for an agent: no
// password in its addresses, a way to fetch from and push to its git server, all
// branches of that server, and our own files out of the commits. What is right already is not written again. A
// password goes to the list of git servers first; if it cannot be stored, the
// settings stay as they are. It returns the logins that the clone uses, and keeps
// them for it (bindProject); one of `given` goes before those that are stored.
//
// An agent can write in the folder, so a link that leads out of it is not
// followed, and its name, which may hold a password, is in no error. An address at
// a server that is not one of the clone's own (cloneServers) stays as it is.
func prepareClone(stateDir, dir string, given ...gitLogin) (used []gitLogin, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, withoutPath(err)
	}
	defer root.Close()
	clone := filepath.Base(dir)
	before, fi, err := readSettings(root, ".git/config")
	if noRepository(err) {
		_, _ = cloneServers(stateDir, clone, nil) // what an agent makes there later is no clone of ours
	}
	if err != nil {
		return nil, err
	}
	addresses := urlsIn(before)
	var servers []string
	for _, address := range addresses {
		if server := GitServer(address); server != "" {
			servers = append(servers, server)
		}
	}
	slices.Sort(servers)
	if servers, err = cloneServers(stateDir, clone, slices.Compact(servers)); err != nil {
		return nil, err
	}
	foreign := func(address string) bool {
		server := GitServer(address)
		return server != "" && !slices.Contains(servers, server)
	}
	stored, begun := gitLogins(stateDir), begunBy(stateDir, cloneKey(clone))
	projects, err := readProjects(stateDir)
	if err != nil {
		return nil, err
	}
	// Git writes the password of a clone into the addresses of its submodules too,
	// so the same one can stand there often. The first one of a server counts.
	type login struct{ server, user, password string }
	var typed []login
	var at []string // the address that each of them stands in
	for _, address := range addresses {
		clean, user, password := CutUserPart(address)
		l := login{GitServer(clean), user, password}
		// The project of a person who signed in keeps that account: what an agent writes into an
		// address there is mostly an earlier token of it, which has ended or soon will.
		if password == "" || foreign(clean) || slices.Contains(typed, l) || projects[clone].signedInAt(stored, l.server, begun) {
			continue
		}
		if len(typed) == mostPasswords {
			return nil, fmt.Errorf("the settings of a clone of %s hold more than %d passwords, so none is stored and they stay there", clean, mostPasswords)
		}
		typed, at = append(typed, l), append(at, clean)
	}
	for i, l := range typed {
		by := NoPerson
		if len(begun) > 0 {
			by = begun[0]
		}
		kept, err := keepGitLogin(stateDir, at[i], l.user, l.password, by)
		if err != nil {
			return nil, fmt.Errorf("the password in the settings of a clone of %s cannot be stored, so it stays there: %w", at[i], err)
		}
		given = append(given, kept)
	}
	config := urlLine.ReplaceAllStringFunc(before, func(line string) string {
		// https://name@host stays: that is only a name, and git needs it.
		if clean, _, password := CutUserPart(addressIn(line)); password == "" || foreign(clean) {
			return line
		}
		return WithoutUser(line)
	})
	config = allBranches(config)
	if len(typed) > 0 {
		stored = gitLogins(stateDir)
	}
	for _, address := range addresses {
		address, user, _ := CutUserPart(address)
		server := GitServer(address)
		if !slices.Contains(servers, server) || slices.ContainsFunc(used, func(l gitLogin) bool { return GitServer(l.address) == server }) {
			continue
		}
		l, found := chooseLogin(given, address, "")
		if !found {
			if l, found = projects[clone].loginOf(stored, address, config, begun); !found {
				continue
			}
		}
		l.user = cmp.Or(l.user, user)
		used = append(used, l)
		// The empty helper: see CloneRepository. The last section counts for git.
		section := fmt.Sprintf("[credential %q]\n", server)
		if last := strings.LastIndex(config, section); last < 0 || !strings.Contains(config[last:], l.variable) {
			config = strings.TrimSuffix(config, "\n") + "\n" + section + fmt.Sprintf("\thelper =\n\thelper = %q\n", l.helper())
		}
	}
	if err := bindProject(stateDir, clone, used); err != nil {
		return used, err
	}
	if config != before {
		if err := replaceSettings(root, ".git/config", before, config, fi); err != nil {
			return used, err
		}
	}

	exclude, was, err := readSettings(root, ".git/info/exclude")
	if errors.Is(err, fs.ErrNotExist) {
		was, err = fi, root.MkdirAll(".git/info", 0o755)
	}
	if err != nil {
		return used, err
	}
	after := strings.Split(strings.TrimSuffix(exclude, "\n"), "\n")
	n := len(after)
	for _, name := range notToCommit() {
		if !slices.Contains(after, name) {
			after = append(after, name)
		}
	}
	if len(after) == n {
		return used, nil
	}
	return used, replaceSettings(root, ".git/info/exclude", exclude, strings.Join(after, "\n")+"\n", was)
}

// withoutPath leaves the path out of an error: a folder of an earlier version may
// have a password in its name.
func withoutPath(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return fmt.Errorf("a folder in workspaces: %s: %w", pathErr.Op, pathErr.Err)
	}
	return err
}

// readSettings reads a file of a repository. An agent can put something else in
// its place: a pipe, on which one would wait for ever, or a file without an end.
func readSettings(root *os.Root, name string) (string, fs.FileInfo, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", nil, err
	}
	const limit = 1 << 20
	if !fi.Mode().IsRegular() {
		return "", nil, fmt.Errorf("%s of a clone is no regular file", name)
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && len(b) > limit {
		err = fmt.Errorf("%s of a clone is too long", name)
	}
	return string(b), fi, err
}

// replaceSettings writes such a file as git does it: complete or not at all, and
// not while git writes it. Then the next start does it. The owner and the mode
// stay, so an agent of another user can go on writing it.
func replaceSettings(root *os.Root, name, before, after string, was fs.FileInfo) (err error) {
	lock := name + ".lock"
	f, err := root.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if err = errors.Join(err, f.Close()); err == nil {
			err = root.Rename(lock, name)
		}
		if err != nil {
			_ = root.Remove(lock)
		}
	}()
	if now, _, err := readSettings(root, name); now != before || err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(fmt.Errorf("%s of a clone was changed at the same moment", name), err)
	}
	if _, err := f.WriteString(after); err != nil {
		return err
	}
	if st, ok := was.Sys().(*syscall.Stat_t); ok && os.Geteuid() == 0 {
		if err := f.Chown(int(st.Uid), int(st.Gid)); err != nil {
			return err
		}
	}
	return f.Chmod(was.Mode().Perm())
}

// prepareWorkspace makes the folder ready that an agent is about to start in, if
// the daemon made it, never a folder of the person's own. Every start goes
// through it (Spawn). It returns what the agent needs in its environment to fetch
// and to push. The path is the one without any link: an agent that another one
// starts gets only that one.
func (r *Runtime) prepareWorkspace(real string) (env []string) {
	dir, ok := r.cloneOf(real)
	if !ok {
		return nil
	}
	name := filepath.Base(dir)
	if isOwnName(name) { // a repository above it, as of a home that a person keeps in git, is not the agent's
		env = append(env, "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir))
	}
	r.workspaceMu.Lock() // the agents of a team start at the same moment
	defer r.workspaceMu.Unlock()
	used, err := prepareClone(r.stateDir, dir)
	switch {
	case err == nil || noRepository(err):
	case errors.Is(err, fs.ErrPermission):
		// The folder is another user's. If its settings cannot be read either, the
		// daemon's own list tells the servers. An agent can close its .git, so what
		// the list does not name gets nothing.
		if used == nil {
			all, err := readCloneServers(r.stateDir)
			if err != nil {
				fmt.Fprintf(os.Stderr, "runtime: the list of the servers of the clones cannot be read: %v\n", err)
			}
			projects, err := readProjects(r.stateDir)
			if err != nil {
				fmt.Fprintf(os.Stderr, "runtime: the list of projects cannot be read: %v\n", err)
				return env
			}
			logins, servers := gitLogins(r.stateDir), slices.Clone(all[name])
			if l := builtInLogin(r.stateDir); l.builtIn && strings.HasPrefix(name, "embedded-") {
				servers = append(servers, GitServer(l.address))
			}
			slices.Sort(servers)
			for _, server := range slices.Compact(servers) {
				if l, found := projects[name].loginOf(logins, server, "", begunBy(r.stateDir, cloneKey(name))); found {
					used = append(used, l)
				}
			}
		}
	default:
		fmt.Fprintf(os.Stderr, "runtime: a clone is not ready for its agent: %v\n", err)
	}
	asks := 0
	for _, l := range used {
		if !l.asked() {
			env = append(env, l.env())
			continue
		}
		env = append(env, l.variable+"="+r.agentsProgram())
		if err != nil { // the settings may not say how git asks, so the environment does
			for _, helper := range []string{"", l.helper()} {
				env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=credential.%s.helper", asks, GitServer(l.address)), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", asks, helper))
				asks++
			}
		}
	}
	if asks > 0 {
		env = append(env, fmt.Sprintf("GIT_CONFIG_COUNT=%d", asks))
	}
	return env
}

// cloneOf is the folder in workspaces that a path is in or under.
func (r *Runtime) cloneOf(real string) (dir string, ok bool) {
	state, err := r.stateFolder()
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(filepath.Join(state, "workspaces"), real)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", false
	}
	name, _, _ := strings.Cut(rel, string(filepath.Separator))
	return filepath.Join(state, "workspaces", name), !strings.HasPrefix(name, trialFolder)
}

// noRepository: the folder has no .git, or it is a worktree, which has a file there.
func noRepository(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// kindOf is the kind of a server of which only the address is known. Many have it in their name. Of another one it is that
// of the built-in Git server, as most have that run their own, and without one the first that people can run themselves.
func kindOf(stateDir, server string) GitProviderKind {
	kind := cmp.Or(forge.Tells(server), BuiltInKind(stateDir))
	for _, its := range forge.All() {
		if kind == "" && its.Others() {
			kind = its.Kind
		}
	}
	return kind
}
