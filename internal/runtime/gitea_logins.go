package runtime

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/trouble"
)

// Each repository at the built-in Git server has two accounts of its own there: what works in it
// for an agent gets the login of the first, and with the second one Agenity itself writes there
// what a person or the method says: docs/adr/0043. Neither sees another repository. Agenity makes
// them here, with the login of the administrator, which it keeps for itself. What shall be stands
// in logins.json first, and is then made so at the server. Each step can be done again, so a start
// goes on where the last one was stopped.

// giteaProject is a repository at the built-in Git server and its accounts.
type giteaProject struct {
	ID          int64  `json:"id"`              // of the repository, which keeps it with another name
	Path        string `json:"path"`            // owner/name in small letters, "" when another one has that now
	User        string `json:"user"`            // of the account of its agents
	Token       string `json:"token,omitempty"` // "" until the server has given one
	Itself      string `json:"itself"`          // of the account of Agenity itself
	ItselfToken string `json:"itself_token,omitempty"`
}

// giteaRole is one of the two accounts of a project.
type giteaRole struct {
	first, may  string // the beginning of its name, and its right in the repository
	user, token *string
}

func (p *giteaProject) roles() []giteaRole {
	return []giteaRole{
		{giteaOwner, "write", &p.User, &p.Token},
		{giteaOwner + "-itself", "admin", &p.Itself, &p.ItselfToken},
	}
}

func (p giteaProject) has(user string) bool {
	return slices.ContainsFunc(p.roles(), func(a giteaRole) bool { return strings.EqualFold(*a.user, user) })
}

const (
	giteaMail     = "@project.agenity.local" // of the accounts that Agenity makes, and of no other
	giteaLongest  = 40                       // letters in the name of an account
	giteaPage     = 50                       // entries at once; the server gives no more
	giteaOneLogin = 40 * time.Second         // git waits a little longer for an answer
)

// giteaMay is what a login of a project is for: code with its pull requests and reviews, tickets,
// and who somebody is.
var giteaMay = []string{"write:repository", "write:issue", "read:user"}

// giteaGrace is how long the administrator's former login goes on: what Agenity began with it ends
// before that. Tests shorten it.
var giteaGrace = 30 * time.Second

// giteaLoginsMu guards the list and what is made of it at the server, one repository at a time. Who
// needs giteaMu too takes that one first.
var giteaLoginsMu sync.Mutex

func giteaProjectsPath(stateDir string) string {
	return filepath.Join(giteaDir(stateDir), "logins.json")
}

func readGiteaProjects(stateDir string) (all []giteaProject, err error) {
	b, err := os.ReadFile(giteaProjectsPath(stateDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return all, json.Unmarshal(b, &all)
}

// writeWhole writes a file with a login in it: whole or not at all, also when the power fails.
func writeWhole(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// ask sends a request to the API of the server in the name of its administrator.
func (g *EmbeddedGiteaInfo) ask(ctx context.Context, method, path string, body, out any) error {
	var send io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		send = bytes.NewReader(b)
	}
	return discovery.Ask(ctx, BuiltInKind, method, g.CloneURLBase+"/api/v1"+path, g.AdminUser+":"+g.AdminPass, send, out)
}

// giteaAdmin is Agenity as the administrator. It reads the login for each request, because a start
// changes it (renewGiteaAdmin).
type giteaAdmin struct {
	ctx      context.Context
	stateDir string
}

func (a giteaAdmin) ask(method, path string, body, out any) error {
	info, err := loadGiteaCredsFromState(a.stateDir)
	if err != nil {
		return err
	}
	return info.ask(a.ctx, method, path, body, out)
}

func saidStatus(err error, status int) bool {
	var said *discovery.HTTPError
	return errors.As(err, &said) && said.Status == status
}

// giteaPages reads a list of the server to its end.
func giteaPages[T any](page func(query string) ([]T, error)) (all []T, err error) {
	for n := 1; ; n++ {
		some, err := page(fmt.Sprintf("limit=%d&page=%d", giteaPage, n))
		if err != nil || len(some) == 0 {
			return all, err
		}
		all = append(all, some...)
	}
}

type giteaRepository struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
}

type giteaAccount struct {
	Login  string    `json:"login"`
	Email  string    `json:"email"`
	SignIn string    `json:"login_name"`
	Source int64     `json:"source_id"`
	Admin  bool      `json:"is_admin"`
	Last   time.Time `json:"last_login"` // at the pages of the server; 1970 when never
}

// repositories are all that the server has.
func (a giteaAdmin) repositories() ([]giteaRepository, error) {
	all, err := giteaPages(func(query string) ([]giteaRepository, error) {
		var some struct {
			Data []giteaRepository `json:"data"`
		}
		err := a.ask(http.MethodGet, "/repos/search?sort=id&order=asc&"+query, nil, &some)
		return some.Data, err
	})
	if err != nil {
		return nil, fmt.Errorf("the built-in Git server does not name its projects: %w", err)
	}
	return all, nil
}

var repositoryPath = regexp.MustCompile(`^[a-z0-9_.-]*[a-z0-9_-][a-z0-9_.-]*/[a-z0-9_.-]*[a-z0-9_-][a-z0-9_.-]*$`)

// giteaPath is the repository in an address at the built-in Git server, as owner/name in small
// letters, and "" for every other address.
func giteaPath(stateDir, address string) string {
	l := giteaLogin(stateDir)
	if !l.builtIn || GitServer(l.address) != GitServer(address) {
		return ""
	}
	path := strings.TrimPrefix(strings.ToLower(WithoutUser(address)), strings.ToLower(strings.TrimRight(l.address, "/"))+"/")
	path = strings.TrimSuffix(strings.TrimRight(path, "/"), ".git")
	if !repositoryPath.MatchString(path) {
		return ""
	}
	return path
}

// giteaLoginAt is the login of the agents of a project at an address of the built-in Git server. One that
// has none yet gets it now.
func giteaLoginAt(stateDir, address string) (user, token string, err error) {
	return giteaLoginOf(stateDir, address, func(p giteaProject) (string, string) { return p.User, p.Token })
}

// giteaItselfAt is the login with which Agenity itself writes there. No agent gets it.
func giteaItselfAt(stateDir, address string) (user, token string, err error) {
	return giteaLoginOf(stateDir, address, func(p giteaProject) (string, string) { return p.Itself, p.ItselfToken })
}

func giteaLoginOf(stateDir, address string, which func(giteaProject) (user, token string)) (user, token string, err error) {
	path := giteaPath(stateDir, address)
	if path == "" {
		return "", "", &GitRefusal{Words: "There is no project of the built-in Git server at " + WithoutUser(address) + "."}
	}
	if aside := liesAside(stateDir, path); aside != "" {
		return "", "", &GitRefusal{Words: aside}
	}
	all, err := readGiteaProjects(stateDir)
	if err != nil {
		return "", "", err
	}
	if i := slices.IndexFunc(all, func(p giteaProject) bool { return p.Path == path }); i >= 0 {
		if user, token := which(all[i]); token != "" {
			return user, token, nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), giteaOneLogin)
	defer cancel()
	p, err := makeGiteaLogin(ctx, stateDir, path)
	if saidStatus(err, http.StatusNotFound) {
		return "", "", &GitRefusal{Private: true, Words: "The built-in Git server has no project " + path + " any more."}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: the login of %s at the built-in Git server: %v\n", path, err)
	}
	if user, token = which(p); token == "" {
		return "", "", &GitRefusal{Words: trouble.Says("The built-in Git server gives no login for "+path+" now.", err)}
	}
	return user, token, nil
}

// makeGiteaLogin makes what the repository at path shall have at the server: an account that may
// write to it, one that administers it, and both do nothing else, each with one token. What is there
// already stays. With an error comes what there is all the same.
func makeGiteaLogin(ctx context.Context, stateDir, path string) (none giteaProject, err error) {
	giteaLoginsMu.Lock()
	defer giteaLoginsMu.Unlock()
	admin := giteaAdmin{ctx, stateDir}
	var repo giteaRepository
	if err := admin.ask(http.MethodGet, "/repos/"+path, nil, &repo); err != nil {
		return none, err
	}
	if repo.ID == 0 || !repositoryPath.MatchString(strings.ToLower(repo.FullName)) {
		return none, errors.New("its answer names no repository")
	}
	all, err := readGiteaProjects(stateDir)
	if err != nil {
		return none, err
	}

	// First it is written down, so that a start after this one goes on with the same name.
	was := slices.Clone(all)
	path = strings.ToLower(repo.FullName)
	for i := range all {
		if all[i].Path == path && all[i].ID != repo.ID { // that one is gone or has another name now
			all[i].Path = ""
		}
	}
	i := slices.IndexFunc(all, func(p giteaProject) bool { return p.ID == repo.ID })
	if i < 0 {
		i, all = len(all), append(all, giteaProject{ID: repo.ID})
	}
	p := &all[i]
	p.Path = path
	for _, a := range p.roles() {
		if *a.user == "" {
			if *a.user, err = admin.freeName(a.first, repo, all); err != nil {
				return none, err
			}
		}
	}
	if !slices.Equal(was, all) {
		if err := writeWhole(giteaProjectsPath(stateDir), all); err != nil {
			return none, err
		}
	}

	// Everybody with an account reads a public one. A fork is as private as what it was made from.
	if !repo.Private {
		if err := admin.ask(http.MethodPatch, "/repos/"+repo.FullName, map[string]any{"private": true}, nil); err != nil {
			return none, err
		}
	}
	for _, a := range p.roles() { // that of the agents first: their work does not wait for the other one
		if err := admin.account(*a.user); err != nil {
			return *p, err
		}
		if err := admin.ask(http.MethodPut, "/repos/"+repo.FullName+"/collaborators/"+*a.user, map[string]any{"permission": a.may}, nil); err != nil {
			return *p, err
		}
		has, err := admin.onlyToken(*a.user, *a.token)
		if err != nil {
			return *p, err
		}
		if has {
			continue
		}
		if *a.token, err = admin.newToken(*a.user, giteaMay...); err != nil {
			return *p, err
		}
		if err := writeWhole(giteaProjectsPath(stateDir), all); err != nil {
			return none, err
		}
	}
	return *p, admin.onlyWriters(repo.FullName, *p)
}

// onlyWriters takes the right to administer a repository from whoever was let into it: they go on
// reading and writing there. The accounts of another project have nothing to do in it.
func (a giteaAdmin) onlyWriters(repo string, own giteaProject) error {
	at := "/repos/" + repo + "/collaborators"
	there, err := giteaPages(func(query string) (some []giteaAccount, err error) {
		return some, a.ask(http.MethodGet, at+"?"+query, nil, &some)
	})
	if err != nil {
		return err
	}
	for _, u := range there {
		if own.has(u.Login) || u.Admin { // who administers the server does it no more first (renewGiteaAdmin)
			continue
		}
		its := at + "/" + url.PathEscape(u.Login)
		if strings.HasSuffix(u.Email, giteaMail) {
			if err := a.ask(http.MethodDelete, its, nil, nil); err != nil {
				return err
			}
			continue
		}
		var has struct {
			Permission string `json:"permission"`
		}
		if err := a.ask(http.MethodGet, its+"/permission", nil, &has); err != nil {
			return err
		}
		if has.Permission != "admin" {
			continue
		}
		if err := a.ask(http.MethodPut, its, map[string]any{"permission": "write"}, nil); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "[agenity-git] the account %q reads and writes %s at the built-in Git server and administers it no more: only Agenity does\n", u.Login, repo)
	}
	return nil
}

var notPlain = regexp.MustCompile(`[^a-z0-9]+`)

// freeName is a name for an account of a repository that nobody has: agenity-shop. Another one
// gets the number of the repository behind it.
func (a giteaAdmin) freeName(first string, repo giteaRepository, all []giteaProject) (string, error) {
	plain := strings.ToLower(repo.Name)
	name := strings.TrimRight(first+"-"+strings.Trim(notPlain.ReplaceAllString(plain, "-"), "-"), "-")
	for n := range 20 {
		user, tail := name, ""
		if n > 0 || name != first+"-"+plain || len(name) > giteaLongest {
			tail = "-" + strconv.FormatInt(repo.ID, 10)
		}
		if n > 1 {
			tail += "-" + strconv.Itoa(n)
		}
		user = strings.TrimRight(user[:min(len(user), giteaLongest-len(tail))], "-") + tail
		if slices.ContainsFunc(all, func(p giteaProject) bool { return p.has(user) }) {
			continue
		}
		err := a.ask(http.MethodGet, "/users/"+user, nil, nil)
		if saidStatus(err, http.StatusNotFound) {
			return user, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("no name is free for the account of %s", repo.FullName)
}

// account makes the account of a project, and takes away what it shall not have. Its password is
// made up each time and kept nowhere: it works with a token.
func (a giteaAdmin) account(user string) error {
	limits := func() error {
		return a.ask(http.MethodPatch, "/admin/users/"+user, map[string]any{
			"login_name": user, "source_id": 0, "password": rand.Text(), "must_change_password": false,
			"active": true, "prohibit_login": false, "admin": false, "restricted": true,
			"max_repo_creation": 0, "allow_create_organization": false, "allow_git_hook": false, "allow_import_local": false,
		}, nil)
	}
	err := limits()
	if !saidStatus(err, http.StatusNotFound) {
		return err
	}
	if err := a.ask(http.MethodPost, "/admin/users", map[string]any{
		"username": user, "email": user + giteaMail, "password": rand.Text(), "must_change_password": false,
		"restricted": true, "visibility": "private",
	}, nil); err != nil {
		return err
	}
	return limits()
}

// onlyToken ends all tokens of an account but this one, and says whether the server has this one.
func (a giteaAdmin) onlyToken(user, token string) (has bool, err error) {
	type entry struct {
		ID   int64  `json:"id"`
		Last string `json:"token_last_eight"`
	}
	at := "/users/" + user + "/tokens"
	there, err := giteaPages(func(query string) (some []entry, err error) {
		return some, a.ask(http.MethodGet, at+"?"+query, nil, &some)
	})
	if err != nil {
		return false, err
	}
	for _, t := range there {
		if !has && token != "" && t.Last != "" && strings.HasSuffix(token, t.Last) {
			has = true
			continue
		}
		if err := a.ask(http.MethodDelete, at+"/"+strconv.FormatInt(t.ID, 10), nil, nil); err != nil && !saidStatus(err, http.StatusNotFound) {
			return false, err
		}
	}
	return has, nil
}

func (a giteaAdmin) newToken(user string, may ...string) (string, error) {
	var got struct {
		Token string `json:"sha1"`
	}
	name := fmt.Sprintf("agenity-%d", time.Now().UnixNano())
	if err := a.ask(http.MethodPost, "/users/"+user+"/tokens", map[string]any{"name": name, "scopes": may}, &got); err != nil {
		return "", err
	}
	if !giteaToken.MatchString(got.Token) {
		return "", errors.New("it gave no token for " + user)
	}
	return got.Token, nil
}

// withoutLogin are the projects whose login could not be made or ended, each with why. All the others have
// what they shall have.
type withoutLogin struct{ error }

// settleGitea gives each repository at the built-in Git server its login, ends those that nobody
// needs any more, and then gives the administrator a new one, which nobody but Agenity knows. A
// project whose login cannot be made does not keep the former one alive for all the others: who
// works in it hears why (giteaLoginAt), and the error names it.
func settleGitea(ctx context.Context, stateDir string) error {
	if err := settleGiteaProjects(ctx, stateDir); err != nil && !errors.As(err, new(withoutLogin)) {
		return err
	}
	if err := renewGiteaAdmin(ctx, stateDir); err != nil {
		return err
	}
	// Whoever had the former login could change all of that until it was over.
	return settleGiteaProjects(ctx, stateDir)
}

// settleGiteaProjects is settleGitea without the login of the administrator.
func settleGiteaProjects(ctx context.Context, stateDir string) error {
	repos, err := giteaAdmin{ctx, stateDir}.repositories()
	if err != nil {
		return err
	}
	var lack error
	for _, repo := range repos {
		if _, one := makeGiteaLogin(ctx, stateDir, strings.ToLower(repo.FullName)); one != nil && !saidStatus(one, http.StatusNotFound) {
			lack = errors.Join(lack, fmt.Errorf("%s has no login of its own yet: %w", repo.FullName, one))
		}
	}
	err = endGiteaLogins(ctx, stateDir)
	lack = errors.Join(lack, err)
	if lack != nil && (err == nil || errors.As(err, new(withoutLogin))) {
		return withoutLogin{lack}
	}
	return lack
}

// endGiteaLogins ends the accounts of projects that are gone, and those that Agenity made and does
// not know any more. One that cannot be ended now holds up no other one.
func endGiteaLogins(ctx context.Context, stateDir string) error {
	admin := giteaAdmin{ctx, stateDir}
	accounts, err := admin.accounts()
	if err != nil {
		return err
	}
	giteaLoginsMu.Lock()
	defer giteaLoginsMu.Unlock()
	all, err := readGiteaProjects(stateDir)
	if err != nil {
		return err
	}
	end := func(user string) error {
		if user == "" {
			return nil
		}
		err := admin.ask(http.MethodDelete, "/admin/users/"+user, nil, nil)
		if err == nil || saidStatus(err, http.StatusNotFound) {
			return nil
		}
		return fmt.Errorf("the account %s: %w", user, err)
	}
	kept, lack := []giteaProject{}, error(nil)
	for _, p := range all {
		err := admin.ask(http.MethodGet, "/repositories/"+strconv.FormatInt(p.ID, 10), nil, nil)
		if saidStatus(err, http.StatusNotFound) {
			if err = errors.Join(end(p.User), end(p.Itself)); err == nil {
				continue
			}
		}
		kept, lack = append(kept, p), errors.Join(lack, err)
	}
	if len(kept) < len(all) {
		if err := writeWhole(giteaProjectsPath(stateDir), kept); err != nil {
			return err
		}
	}
	for _, u := range accounts { // of a list that was lost
		if strings.HasSuffix(u.Email, giteaMail) && !slices.ContainsFunc(all, func(p giteaProject) bool { return p.has(u.Login) }) {
			lack = errors.Join(lack, end(u.Login))
		}
	}
	if lack != nil {
		return withoutLogin{lack}
	}
	return nil
}

func (a giteaAdmin) accounts() ([]giteaAccount, error) {
	return giteaPages(func(query string) (some []giteaAccount, err error) {
		return some, a.ask(http.MethodGet, "/admin/users?"+query, nil, &some)
	})
}

// renewGiteaAdmin gives the administrator a new login, which stands in the file before the former
// one ends. Stopped in between, both are good, and the next start does it all again.
func renewGiteaAdmin(ctx context.Context, stateDir string) error {
	admin := giteaAdmin{ctx, stateDir}
	user, err := func() (string, error) {
		giteaMu.Lock()
		defer giteaMu.Unlock()
		info, err := loadGiteaCredsFromState(stateDir)
		if err != nil {
			return "", err
		}
		if info.AdminPass, err = admin.newToken(info.AdminUser, "all"); err != nil {
			return "", err
		}
		if err := saveGiteaCredsToState(stateDir, info); err != nil {
			return "", err
		}
		if giteaCached != nil {
			info.PodmanArgs = giteaCached.PodmanArgs
			giteaCached = info
		}
		return info.AdminUser, nil
	}()
	if err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(giteaGrace):
	}

	if err := admin.onlyAgenity(user); err != nil {
		return err
	}
	if anew, err := endGiteaPages(ctx, stateDir, user); err != nil {
		return err
	} else if anew { // until then an open page could give itself a login again
		if err := admin.onlyAgenity(user); err != nil {
			return err
		}
	}
	accounts, err := admin.accounts()
	if err != nil {
		return err
	}
	var lack error
	for _, u := range accounts { // whoever had the former login could make one
		if !u.Admin || strings.EqualFold(u.Login, user) {
			continue
		}
		if err := admin.ask(http.MethodPatch, "/admin/users/"+url.PathEscape(u.Login), map[string]any{
			"login_name": cmp.Or(u.SignIn, u.Login), "source_id": u.Source, "admin": false,
		}, nil); err != nil {
			lack = errors.Join(lack, fmt.Errorf("the account %s still administers the built-in Git server: %w", u.Login, err))
			continue
		}
		fmt.Fprintf(os.Stderr, "[agenity-git] the account %q at the built-in Git server administers it no more: only Agenity does\n", u.Login)
	}
	return lack
}

// onlyAgenity ends each login of the administrator but the one that Agenity has in its file. The password
// goes too: nothing signs in with it any more.
func (a giteaAdmin) onlyAgenity(user string) error {
	info, err := loadGiteaCredsFromState(a.stateDir)
	if err != nil {
		return err
	}
	if has, err := a.onlyToken(user, info.AdminPass); err != nil || !has {
		return cmp.Or(err, errors.New("the built-in Git server does not know the new login of its administrator"))
	}
	return a.ask(http.MethodPatch, "/admin/users/"+user, map[string]any{
		"login_name": user, "source_id": 0, "password": rand.Text(), "must_change_password": false,
	}, nil)
}

// endGiteaPages ends the pages of the server that are open with an account of Agenity, and says whether
// there could be one. They outlive the password that they were opened with, in the memory of the server, so
// that starts anew. Agenity itself opens none: when nobody ever did, or nobody since the last time, nothing
// has to end.
func endGiteaPages(ctx context.Context, stateDir, user string) (anew bool, err error) {
	accounts, err := giteaAdmin{ctx, stateDir}.accounts()
	if err != nil {
		return false, err
	}
	last := int64(0)
	for _, u := range accounts {
		if strings.EqualFold(u.Login, user) || strings.HasSuffix(u.Email, giteaMail) {
			last = max(last, u.Last.Unix())
		}
	}
	file, now := filepath.Join(giteaDir(stateDir), "last-page"), strconv.FormatInt(last, 10)
	if ended, _ := os.ReadFile(file); last == 0 || string(ended) == now {
		return false, nil
	}
	if err := restartGitea(stateDir); err != nil {
		return false, err
	}
	return true, os.WriteFile(file, []byte(now), 0o600)
}
