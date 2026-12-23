package runtime

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

// gitLogin is an account at a git server. The settings of a clone name the
// variable that holds it, and every agent that starts in the clone gets the value
// in its environment (prepareWorkspace); the daemon's own `git clone` works in
// the same way. So the password is in no address, on no command line and in no
// file but the encrypted list of git servers.
type gitLogin struct {
	address        string // of the server, or of the one repository that it was given for
	user, password string
	variable       string
}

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

func (l gitLogin) env() string {
	// With a token the name is only a placeholder.
	return l.variable + "=" + cmp.Or(l.user, "oauth2") + ":" + l.password
}

// helper answers git, which asks it only for the server that it is set for.
func (l gitLogin) helper() string {
	return strings.ReplaceAll(`!f() { test "$1" = get && test -n "$LOGIN" && printf 'username=%s\npassword=%s\n' "${LOGIN%%:*}" "${LOGIN#*:}"; }; f`, "LOGIN", l.variable)
}

func (p *GitProvider) login() gitLogin {
	sum := sha256.Sum256([]byte(p.ID))
	return gitLogin{p.RepoURL, p.User, p.Token, fmt.Sprintf("AGENITY_GIT_%X", sum[:6])}
}

func giteaLogin(stateDir string) gitLogin {
	info, err := loadGiteaCredsFromState(stateDir)
	if err != nil {
		return gitLogin{}
	}
	return gitLogin{info.CloneURLBase, giteaAdminUser, info.AdminPass, "AGENITY_GIT_BUILTIN"}
}

// gitLogins are the logins that the daemon has: that of the embedded Gitea, and
// those of the stored git servers.
func gitLogins(stateDir string) []gitLogin {
	logins := []gitLogin{giteaLogin(stateDir)}
	providers, err := LoadGitProviders(stateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: the list of git servers cannot be read: %v\n", err)
	}
	for _, p := range providers {
		logins = append(logins, p.login())
	}
	return slices.DeleteFunc(logins, func(l gitLogin) bool { return l.password == "" })
}

// chooseLogin takes the login for an address: the one that the settings of the
// clone name, otherwise the one that was given for the longest part of the address.
func chooseLogin(logins []gitLogin, address, config string) (best gitLogin, found bool) {
	var rank []int
	for _, l := range logins {
		if GitServer(l.address) != GitServer(address) {
			continue
		}
		r := []int{strings.LastIndex(config, l.variable), 0}
		if strings.HasPrefix(address, l.address) {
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
// another password keeps that, and this one gets an entry of its own.
func keepGitLogin(stateDir, address, user, password string) (gitLogin, error) {
	server := GitServer(address)
	if l := giteaLogin(stateDir); l.password != "" && (server == GitServer(l.address) || user == l.user && password == l.password) {
		return l, nil // of the embedded Gitea, maybe at a former address; it is stored elsewhere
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
	var p *GitProvider
	accounts := 0
	for _, q := range providers {
		if GitServer(q.RepoURL) != server {
			continue
		}
		accounts++
		if q.Token == password && (user == "" || q.User == user) {
			return q.login(), nil
		}
		if q.Token == password && q.User == "" || q.Token == "" && p == nil {
			p = q
		}
	}
	if p == nil && accounts >= mostPasswords {
		return gitLogin{}, fmt.Errorf("the list has %d accounts for %s; remove those that you do not know", accounts, server)
	}
	if p == nil {
		kind := GitProviderGitea
		for _, k := range []GitProviderKind{GitProviderGitHub, GitProviderGitLab, GitProviderBitbucket} {
			if strings.Contains(server, string(k)) {
				kind = k
			}
		}
		id := string(kind) + ":" + server
		p = &GitProvider{ID: id, Kind: kind, RepoURL: server, DisplayName: address, RegisteredAt: time.Now().UTC()}
		for n := 2; slices.ContainsFunc(providers, func(q *GitProvider) bool { return q.ID == p.ID }); n++ {
			p.ID = fmt.Sprintf("%s#%d", id, n)
		}
		providers = append(providers, p)
	}
	p.User, p.Token = cmp.Or(user, p.User), password
	return p.login(), SaveGitProviders(stateDir, providers)
}

// CloneRepository clones a repository into dir, unless one is there. With `keep`
// the password is stored when it has worked, and the agents that start in the clone
// get it. Without, it is only for the clone: the token of another git server.
func (r *Runtime) CloneRepository(dir, address, user, password string, keep bool) error {
	if _, err := os.Stat(filepath.Join(dir, ".git")); os.IsNotExist(err) {
		_ = os.MkdirAll(dir, 0o755) // the folder above is closed, see CleanState
		args, env := []string{"clone", "--depth=1", address, dir}, os.Environ()
		if password != "" {
			l := gitLogin{address, user, password, "AGENITY_GIT_CLONE"}
			// The empty helper drops those of the machine: one could answer with
			// another account, or store the password. Nobody is asked, either.
			setting := "credential." + GitServer(address) + ".helper="
			args = append([]string{"-c", setting, "-c", setting + l.helper()}, args...)
			env = append(env, l.env(), "GIT_ASKPASS=", "GIT_TERMINAL_PROMPT=0")
		}
		cmd := exec.Command("git", args...)
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git clone failed: %w\n%s", err, out)
		}
	}
	if password == "" || !keep {
		return nil
	}
	r.workspaceMu.Lock()
	defer r.workspaceMu.Unlock()
	l, err := keepGitLogin(r.stateDir, address, user, password)
	if err == nil {
		_, err = prepareClone(r.stateDir, dir, l)
	}
	if err != nil && !errors.Is(err, fs.ErrPermission) { // see prepareWorkspace
		fmt.Fprintf(os.Stderr, "runtime: the agents in the clone of %s may not be able to fetch and push: %v\n", address, err)
	}
	return nil
}

// notToCommit are the files that Agenity puts into the folder of an agent.
var notToCommit = []string{".mcp.json", "graphify-out/"}

var (
	urlLine  = regexp.MustCompile(`(?mi)^[ \t]*(?:push)?url[ \t]*=.*$`)
	unquoted = strings.NewReplacer(`\\`, `\`, `\"`, `"`, `"`, ``)
)

// urlsIn are the addresses in the settings of a repository, and their lines.
func urlsIn(config string) (lines, addresses []string) {
	lines = urlLine.FindAllString(config, -1)
	for _, line := range lines {
		_, address, _ := strings.Cut(line, "=")
		addresses = append(addresses, unquoted.Replace(strings.TrimSpace(address)))
	}
	return lines, addresses
}

// prepareClone makes a repository in the state folder ready for an agent: no
// password in its addresses, a way to fetch from and push to its git server, and
// our own files out of the commits. What is right already is not written again. A
// password goes to the list of git servers first; if it cannot be stored, the
// settings stay as they are. It returns the logins that the clone uses; one of
// `given` goes before those that are stored.
//
// An agent can write in the folder, so a link that leads out of it is not
// followed, and its name, which may hold a password, is in no error.
func prepareClone(stateDir, dir string, given ...gitLogin) (used []gitLogin, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, withoutPath(err)
	}
	defer root.Close()
	before, fi, err := readSettings(root, ".git/config")
	if err != nil {
		return nil, err
	}
	config := before
	lines, addresses := urlsIn(before)
	passwords := 0
	for _, address := range addresses {
		if clean, _, password := CutUserPart(address); password != "" {
			if passwords++; passwords > mostPasswords {
				return nil, fmt.Errorf("the settings of a clone of %s hold more than %d passwords, so none is stored and they stay there", clean, mostPasswords)
			}
		}
	}
	for i, address := range addresses {
		clean, user, password := CutUserPart(address)
		if password != "" {
			l, err := keepGitLogin(stateDir, clean, user, password)
			if err != nil {
				return nil, fmt.Errorf("the password in the settings of a clone of %s cannot be stored, so it stays there: %w", clean, err)
			}
			given = append(given, l)
		} else if user != "" {
			continue // https://name@host: only a name, and git needs it
		}
		if line := WithoutUser(lines[i]); line != lines[i] {
			config = strings.ReplaceAll(config, lines[i], line)
		}
	}
	stored := gitLogins(stateDir)
	for _, address := range addresses {
		address, user, _ := CutUserPart(address)
		server := GitServer(address)
		if server == "" || slices.ContainsFunc(used, func(l gitLogin) bool { return GitServer(l.address) == server }) {
			continue
		}
		l, found := chooseLogin(given, address, "")
		if !found {
			if l, found = chooseLogin(stored, address, config); !found {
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
	for _, name := range notToCommit {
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
// and to push.
func (r *Runtime) prepareWorkspace(cwd string) (env []string) {
	rel, err := filepath.Rel(filepath.Join(r.stateDir, "workspaces"), cwd)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return nil
	}
	name, _, _ := strings.Cut(rel, string(filepath.Separator))
	r.workspaceMu.Lock() // the agents of a team start at the same moment
	defer r.workspaceMu.Unlock()
	used, err := prepareClone(r.stateDir, filepath.Join(r.stateDir, "workspaces", name))
	switch {
	case err == nil || noRepository(err):
	case errors.Is(err, fs.ErrPermission):
		// With podman the folder belongs to the agents' user after the first start.
		// It was prepared then, or by CleanState. If its settings cannot be read
		// either, its name tells the server (WorkspaceDir, sandboxDir).
		if used == nil {
			for _, l := range gitLogins(r.stateDir) {
				if strings.HasPrefix(name, SanitizeID(GitServer(l.address))+"-") || l == giteaLogin(r.stateDir) && strings.HasPrefix(name, "embedded-") {
					used = append(used, l)
				}
			}
		}
	default:
		fmt.Fprintf(os.Stderr, "runtime: a clone is not ready for its agent: %v\n", err)
	}
	for _, l := range used {
		env = append(env, l.env())
	}
	return env
}

// noRepository: the folder has no .git, or it is a worktree, which has a file there.
func noRepository(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
