package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/discovery"
)

// Git makes no commit without a name and an address. An agent in a container knows
// none, and a server without a person has none either. So each clone of ours gets
// one, in a file of its own that the clone's settings include at their beginning:
// whatever a person sets in the repository counts before it, and what they have set
// for themselves on their machine too, because it is then not in the file.

// gitIdentity is whose name a commit carries.
type gitIdentity struct{ name, email string }

// nobody is the identity without an account. No git server asks for more.
var nobody = gitIdentity{"Agenity", "agenity@localhost"}

const (
	identityFile = ".git/agenity-identity"
	// identityAtHome is the same for one agent alone, in the home that it has for itself: the work of two people can
	// be in one clone. git reads it after the one of the clone, so it counts before that.
	identityAtHome  = ".agenity-identity"
	identityLine    = "\tpath = agenity-identity\n"
	identityInclude = "[include]\n" + identityLine + "\tpath = ~/" + identityAtHome + "\n"
	identityComment = `# Agenity writes this file: the name for the commits that are made here.
# Your own name counts before it:  git config user.name "Your Name"
#                                  git config user.email you@example.com
`
)

// plainName is a name as it can stand in a commit.
func plainName(name string) string {
	name = strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || c == '<' || c == '>' || c == unicode.ReplacementChar {
			return -1
		}
		return c
	}, name)
	if long := []rune(name); len(long) > 100 {
		name = string(long[:100])
	}
	return strings.Trim(name, " .,:;\"'\\")
}

func (id gitIdentity) text() string {
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	text := identityComment
	if id != (gitIdentity{}) {
		text += "[user]\n"
	}
	if id.name != "" {
		text += "\tname = \"" + quote.Replace(id.name) + "\"\n"
	}
	if id.email != "" {
		text += "\temail = \"" + quote.Replace(id.email) + "\"\n"
	}
	return text
}

// APIToken is what the interface of the git server takes for the account.
func (p *GitProvider) APIToken() string {
	if p.Kind == GitProviderBitbucket && p.User != "" && !strings.Contains(p.Token, ":") {
		return p.User + ":" + p.Token
	}
	return p.Token
}

// Look asks the git server who the account is. It is the check of a token too: an
// error says that the server refused it, or that there is no such server. The
// address for the commits is the one that the server gives to people who do not want
// to publish theirs, or one that the person has published there.
func (p *GitProvider) Look(ctx context.Context) error {
	kind := discovery.Kind(p.Kind)
	api := discovery.API(kind, p.RepoURL)
	if api == "" {
		return fmt.Errorf("%w: %s at %s", discovery.ErrUnknownProvider, p.Kind, p.RepoURL)
	}
	var who struct {
		ID          any    `json:"id"`
		Login       string `json:"login"`    // GitHub, Gitea
		Username    string `json:"username"` // GitLab, Bitbucket
		Name        string `json:"name"`
		FullName    string `json:"full_name"`
		DisplayName string `json:"display_name"`
		Email       string `json:"email"`
		PublicEmail string `json:"public_email"`
		CommitEmail string `json:"commit_email"`
	}
	if err := discovery.Ask(ctx, kind, http.MethodGet, api+"/user", p.APIToken(), nil, &who); err != nil {
		return err
	}
	login := plainName(cmp.Or(who.Login, who.Username))
	if login == "" && who.DisplayName == "" {
		return fmt.Errorf("%w: it names no user", discovery.ErrNoAnswer)
	}
	name := cmp.Or(plainName(cmp.Or(who.Name, who.FullName, who.DisplayName)), login)
	u, err := url.Parse(api)
	if err != nil {
		return err
	}
	host, id, email := u.Hostname(), "", ""
	if n, ok := who.ID.(float64); ok {
		id = fmt.Sprintf("%.0f", n)
	}
	private := func(address string) bool { return strings.Contains(strings.ToLower(address), "noreply") }
	switch kind {
	case discovery.KindGitHub:
		host = strings.TrimPrefix(host, "api.")
		email = id + "+" + login + "@users.noreply." + host
	case discovery.KindGitLab:
		email = id + "-" + login + "@users.noreply." + host
		// Without a choice of the person it is their private address.
		if e := who.CommitEmail; e != "" && (private(e) || e == who.PublicEmail || who.Email != "" && e != who.Email) {
			email = e
		}
	case discovery.KindGitea:
		// Asked by the person, it tells their private address; asked by anybody, the
		// one that others may see.
		var seen struct{ Email string }
		_ = discovery.Ask(ctx, kind, http.MethodGet, api+"/users/"+url.PathEscape(login), "", nil, &seen)
		email = login + "@noreply." + host
		if private(seen.Email) {
			email = seen.Email
		}
	default: // Bitbucket names no such address
		email = nobody.email
	}
	if (kind == discovery.KindGitHub || kind == discovery.KindGitLab) && id == "" || plainName(email) != email || strings.ContainsAny(email, " \t") {
		email = nobody.email
	}
	p.Login = cmp.Or(login, plainName(who.DisplayName))
	p.CommitName, p.CommitEmail = cmp.Or(name, nobody.name), email
	return nil
}

// learnIdentity asks for the identity of an account that an earlier version stored,
// and keeps it.
func (r *Runtime) learnIdentity(p *GitProvider) bool {
	if _, asked := r.askedWho.LoadOrStore(p.ID, true); asked {
		return false
	}
	defer r.askedWho.Delete(p.ID)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := p.Look(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "runtime: %s does not say whose account it is, so commits are made as %s: %v\n", p.RepoURL, nobody.name, err)
		return false
	}
	gitProvidersMu.Lock()
	defer gitProvidersMu.Unlock()
	providers, err := LoadGitProviders(r.stateDir)
	if err != nil {
		return false
	}
	for _, q := range providers {
		if q.ID == p.ID && q.Token == p.Token {
			q.Login, q.CommitName, q.CommitEmail = p.Login, p.CommitName, p.CommitEmail
			return SaveGitProviders(r.stateDir, providers) == nil
		}
	}
	return false
}

// prepareIdentity gives the clone that an agent is about to start in an identity,
// as prepareWorkspace gives it the account. An account of an earlier version is
// asked for it in the background: no start waits for a git server.
func (r *Runtime) prepareIdentity(real, home, person string) {
	dir, ok := r.cloneOf(real)
	if !ok {
		return
	}
	unknown, err := r.writeIdentity(dir, home, person)
	if err != nil && !noRepository(err) && !errors.Is(err, fs.ErrPermission) { // see prepareWorkspace
		fmt.Fprintf(os.Stderr, "runtime: the agents in a clone have no name for their commits: %v\n", err)
	}
	if err == nil && unknown != nil {
		go func() {
			if r.learnIdentity(unknown) {
				_, _ = r.writeIdentity(dir, home, person)
			}
		}()
	}
}

// writeIdentity is for an agent that works for a person, "" the first one. It returns the account of the clone if nobody knows yet whose it is.
func (r *Runtime) writeIdentity(dir, home, person string) (unknown *GitProvider, err error) {
	r.workspaceMu.Lock()
	defer r.workspaceMu.Unlock()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, withoutPath(err)
	}
	defer root.Close()
	config, was, err := readSettings(root, ".git/config")
	if err != nil {
		return nil, err
	}

	id := nobody
	if account := r.accountOf(filepath.Base(dir), config); account != nil && account.CommitName != "" {
		id = r.commitsFor(person, account)
	} else {
		unknown = account
	}
	own := func(key string) string {
		if person != "" { // it is set for the user of this computer, and that is the first person
			return ""
		}
		value, _ := runFor(10*time.Second, "git", "config", "--global", "--includes", "--get", key)
		if value == "" {
			value, _ = runFor(10*time.Second, "git", "config", "--system", "--includes", "--get", key)
		}
		return strings.TrimSpace(value)
	}
	name, email := own("user.name"), own("user.email")
	if r.sharedHome() {
		// Git finds these by itself.
		if name != "" {
			id.name = ""
		}
		if email != "" {
			id.email = ""
		}
	} else {
		id = gitIdentity{cmp.Or(plainName(name), id.name), cmp.Or(plainName(email), id.email)}
		// The agent has a home of its own, and the person may have set it there.
		if setAtHome(home, "user.name") {
			id.name = ""
		}
		if setAtHome(home, "user.email") {
			id.email = ""
		}
	}

	text, included := id.text(), strings.Contains(config, "path = agenity-identity")
	if id == (gitIdentity{}) && !included {
		return unknown, nil
	}
	before, file, err := readSettings(root, identityFile)
	if errors.Is(err, fs.ErrNotExist) {
		file, err = was, nil
	}
	if err == nil && before != text {
		err = replaceSettings(root, identityFile, before, text, file)
	}
	if err == nil && !included {
		err = replaceSettings(root, ".git/config", config, identityInclude+config, was)
	} else if err == nil && !strings.Contains(config, identityAtHome) { // of a version before
		err = replaceSettings(root, ".git/config", config, strings.Replace(config, "[include]\n"+identityLine, identityInclude, 1), was)
	}
	if err == nil && !r.sharedHome() {
		err = identityFor(home, text, was)
	}
	return unknown, err
}

// identityFor writes the one in the home of an agent.
func identityFor(home, text string, was fs.FileInfo) error {
	root, err := os.OpenRoot(home)
	if err != nil {
		return withoutPath(err)
	}
	defer func() { _ = root.Close() }()
	before, file, err := readSettings(root, identityAtHome)
	if errors.Is(err, fs.ErrNotExist) {
		file, err = was, nil
	}
	if err != nil || before == text {
		return err
	}
	return replaceSettings(root, identityAtHome, before, text, file)
}

// accountOf is the stored account that a clone with these settings uses.
func (r *Runtime) accountOf(clone, config string) *GitProvider {
	providers, err := LoadGitProviders(r.stateDir)
	projects, err2 := readProjects(r.stateDir)
	addresses := urlsIn(config)
	if err != nil || err2 != nil || len(addresses) == 0 {
		return nil
	}
	var logins []gitLogin
	for _, p := range providers {
		if p.Connected() {
			logins = append(logins, p.login())
		}
	}
	l, found := projects[clone].loginOf(logins, WithoutUser(addresses[0]), config, begunBy(r.stateDir, cloneKey(clone)))
	for _, p := range providers {
		if found && p.login().variable == l.variable {
			return p
		}
	}
	return nil
}

// setAtHome says whether a file for git in the home of an agent has a value for a
// key. The agent writes there: git gets only the text of the file.
func setAtHome(home, key string) bool {
	root, err := os.OpenRoot(home)
	if err != nil {
		return false
	}
	defer root.Close()
	for _, name := range []string{".gitconfig", ".config/git/config"} {
		text, _, err := readSettings(root, filepath.FromSlash(name))
		if err != nil {
			continue
		}
		cmd := exec.Command("git", "config", "--no-includes", "--file", "-", "--get", key)
		cmd.Stdin = strings.NewReader(text)
		if out, err := cmd.Output(); err == nil && strings.TrimSpace(string(out)) != "" {
			return true
		}
	}
	return false
}
