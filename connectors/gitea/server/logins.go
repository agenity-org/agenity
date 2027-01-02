package server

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
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/gitserver"
)

// Each repository at the built-in Git server has two accounts of its own there: what works in it
// for an agent gets the login of the first, and with the second one Agenity itself writes there
// what a person or the method says: docs/adr/0043. Neither sees another repository. Agenity makes
// them here, with the login of the administrator, which it keeps for itself. What shall be stands
// in logins.json first, and is then made so at the server. Each step can be done again, so a start
// goes on where the last one was stopped.

// Project is a repository at the built-in Git server and its accounts.
type Project struct {
	ID          int64  `json:"id"`              // of the repository, which keeps it with another name
	Path        string `json:"path"`            // owner/name in small letters, "" when another one has that now
	User        string `json:"user"`            // of the account of its agents
	Token       string `json:"token,omitempty"` // "" until the server has given one
	Itself      string `json:"itself"`          // of the account of Agenity itself
	ItselfToken string `json:"itself_token,omitempty"`
}

// role is one of the two accounts of a project.
type role struct {
	first, may  string // the beginning of its name, and its right in the repository
	user, token *string
}

func (p *Project) roles() []role {
	return []role{
		{Owner, "write", &p.User, &p.Token},
		{Owner + "-itself", "admin", &p.Itself, &p.ItselfToken},
	}
}

func (p Project) has(user string) bool {
	return slices.ContainsFunc(p.roles(), func(a role) bool { return strings.EqualFold(*a.user, user) })
}

const (
	Mail     = "@project.agenity.local" // of the accounts that Agenity makes, and of no other
	longest  = 40                       // letters in the name of an account
	atOnce   = 50                       // entries at once; the server gives no more
	oneLogin = 40 * time.Second         // git waits a little longer for an answer
)

// May is what a login of a project is for: code with its pull requests and reviews, tickets,
// and who somebody is.
var May = []string{"write:repository", "write:issue", "read:user"}

// Grace is how long the administrator's former login goes on: what Agenity began with it ends
// before that. Tests shorten it.
var Grace = 30 * time.Second

func (s *Server) ProjectsPath() string {
	return filepath.Join(s.Dir(), "logins.json")
}

func (s *Server) Projects() (all []Project, err error) {
	b, err := os.ReadFile(s.ProjectsPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return all, json.Unmarshal(b, &all)
}

// Ask sends a request to the API of the server in the name of its administrator.
func (g *Login) Ask(ctx context.Context, method, path string, body, out any) error {
	var send io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		send = bytes.NewReader(b)
	}
	return discovery.Ask(ctx, Kind, method, g.CloneURLBase+"/api/v1"+path, g.AdminUser+":"+g.AdminPass, send, out)
}

// asAdmin is Agenity as the administrator. It reads the login for each request, because a start
// changes it (renewAdmin).
type asAdmin struct {
	ctx context.Context
	s   *Server
}

func (a asAdmin) ask(method, path string, body, out any) error {
	info, err := a.s.Load()
	if err != nil {
		return err
	}
	return info.Ask(a.ctx, method, path, body, out)
}

func saidStatus(err error, status int) bool {
	var said *discovery.HTTPError
	return errors.As(err, &said) && said.Status == status
}

// pages reads a list of the server to its end.
func pages[T any](page func(query string) ([]T, error)) (all []T, err error) {
	for n := 1; ; n++ {
		some, err := page(fmt.Sprintf("limit=%d&page=%d", atOnce, n))
		if err != nil || len(some) == 0 {
			return all, err
		}
		all = append(all, some...)
	}
}

type repository struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
}

type account struct {
	Login  string    `json:"login"`
	Email  string    `json:"email"`
	SignIn string    `json:"login_name"`
	Source int64     `json:"source_id"`
	Admin  bool      `json:"is_admin"`
	Last   time.Time `json:"last_login"` // at the pages of the server; 1970 when never
}

// repositories are all that the server has.
func (a asAdmin) repositories() ([]repository, error) {
	all, err := pages(func(query string) ([]repository, error) {
		var some struct {
			Data []repository `json:"data"`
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

// MakeLogin makes what the repository at path shall have at the server: an account that may
// write to it, one that administers it, and both do nothing else, each with one token. What is there
// already stays. With an error comes what there is all the same.
func (s *Server) MakeLogin(ctx context.Context, path string) (none Project, err error) {
	s.loginsMu.Lock()
	defer s.loginsMu.Unlock()
	admin := asAdmin{ctx, s}
	var repo repository
	if err := admin.ask(http.MethodGet, "/repos/"+path, nil, &repo); err != nil {
		return none, err
	}
	if repo.ID == 0 || !repositoryPath.MatchString(strings.ToLower(repo.FullName)) {
		return none, errors.New("its answer names no repository")
	}
	all, err := s.Projects()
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
	i := slices.IndexFunc(all, func(p Project) bool { return p.ID == repo.ID })
	if i < 0 {
		i, all = len(all), append(all, Project{ID: repo.ID})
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
		if err := writeWhole(s.ProjectsPath(), all); err != nil {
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
		if *a.token, err = admin.newToken(*a.user, May...); err != nil {
			return *p, err
		}
		if err := writeWhole(s.ProjectsPath(), all); err != nil {
			return none, err
		}
	}
	return *p, admin.onlyWriters(repo.FullName, *p)
}

// onlyWriters takes the right to administer a repository from whoever was let into it: they go on
// reading and writing there. The accounts of another project have nothing to do in it.
func (a asAdmin) onlyWriters(repo string, own Project) error {
	at := "/repos/" + repo + "/collaborators"
	there, err := pages(func(query string) (some []account, err error) {
		return some, a.ask(http.MethodGet, at+"?"+query, nil, &some)
	})
	if err != nil {
		return err
	}
	for _, u := range there {
		if own.has(u.Login) || u.Admin { // who administers the server does it no more first (renewAdmin)
			continue
		}
		its := at + "/" + url.PathEscape(u.Login)
		if strings.HasSuffix(u.Email, Mail) {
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
func (a asAdmin) freeName(first string, repo repository, all []Project) (string, error) {
	plain := strings.ToLower(repo.Name)
	name := strings.TrimRight(first+"-"+strings.Trim(notPlain.ReplaceAllString(plain, "-"), "-"), "-")
	for n := range 20 {
		user, tail := name, ""
		if n > 0 || name != first+"-"+plain || len(name) > longest {
			tail = "-" + strconv.FormatInt(repo.ID, 10)
		}
		if n > 1 {
			tail += "-" + strconv.Itoa(n)
		}
		user = strings.TrimRight(user[:min(len(user), longest-len(tail))], "-") + tail
		if slices.ContainsFunc(all, func(p Project) bool { return p.has(user) }) {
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
func (a asAdmin) account(user string) error {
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
		"username": user, "email": user + Mail, "password": rand.Text(), "must_change_password": false,
		"restricted": true, "visibility": "private",
	}, nil); err != nil {
		return err
	}
	return limits()
}

// onlyToken ends all tokens of an account but this one, and says whether the server has this one.
func (a asAdmin) onlyToken(user, token string) (has bool, err error) {
	type entry struct {
		ID   int64  `json:"id"`
		Last string `json:"token_last_eight"`
	}
	at := "/users/" + user + "/tokens"
	there, err := pages(func(query string) (some []entry, err error) {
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

func (a asAdmin) newToken(user string, may ...string) (string, error) {
	var got struct {
		Token string `json:"sha1"`
	}
	name := fmt.Sprintf("agenity-%d", time.Now().UnixNano())
	if err := a.ask(http.MethodPost, "/users/"+user+"/tokens", map[string]any{"name": name, "scopes": may}, &got); err != nil {
		return "", err
	}
	if !tokenForm.MatchString(got.Token) {
		return "", errors.New("it gave no token for " + user)
	}
	return got.Token, nil
}

// settle gives each repository at the built-in Git server its login, ends those that nobody
// needs any more, and then gives the administrator a new one, which nobody but Agenity knows. A
// project whose login cannot be made does not keep the former one alive for all the others: who
// works in it hears why (Login), and the error names it.
func (s *Server) settle(ctx context.Context) error {
	if err := s.settleProjects(ctx); err != nil && !errors.As(err, new(gitserver.Lacks)) {
		return err
	}
	if err := s.renewAdmin(ctx); err != nil {
		return err
	}
	// Whoever had the former login could change all of that until it was over.
	return s.settleProjects(ctx)
}

// settleProjects is settle without the login of the administrator.
func (s *Server) settleProjects(ctx context.Context) error {
	repos, err := asAdmin{ctx, s}.repositories()
	if err != nil {
		return err
	}
	var lack error
	for _, repo := range repos {
		if _, one := s.MakeLogin(ctx, strings.ToLower(repo.FullName)); one != nil && !saidStatus(one, http.StatusNotFound) {
			lack = errors.Join(lack, fmt.Errorf("%s has no login of its own yet: %w", repo.FullName, one))
		}
	}
	err = s.endLogins(ctx)
	lack = errors.Join(lack, err)
	if lack != nil && (err == nil || errors.As(err, new(gitserver.Lacks))) {
		return gitserver.Lacks{Why: lack}
	}
	return lack
}

// endLogins ends the accounts of projects that are gone, and those that Agenity made and does
// not know any more. One that cannot be ended now holds up no other one.
func (s *Server) endLogins(ctx context.Context) error {
	admin := asAdmin{ctx, s}
	accounts, err := admin.accounts()
	if err != nil {
		return err
	}
	s.loginsMu.Lock()
	defer s.loginsMu.Unlock()
	all, err := s.Projects()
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
	kept, lack := []Project{}, error(nil)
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
		if err := writeWhole(s.ProjectsPath(), kept); err != nil {
			return err
		}
	}
	for _, u := range accounts { // of a list that was lost
		if strings.HasSuffix(u.Email, Mail) && !slices.ContainsFunc(all, func(p Project) bool { return p.has(u.Login) }) {
			lack = errors.Join(lack, end(u.Login))
		}
	}
	if lack != nil {
		return gitserver.Lacks{Why: lack}
	}
	return nil
}

func (a asAdmin) accounts() ([]account, error) {
	return pages(func(query string) (some []account, err error) {
		return some, a.ask(http.MethodGet, "/admin/users?"+query, nil, &some)
	})
}

// renewAdmin gives the administrator a new login, which stands in the file before the former
// one ends. Stopped in between, both are good, and the next start does it all again.
func (s *Server) renewAdmin(ctx context.Context) error {
	admin := asAdmin{ctx, s}
	user, err := func() (string, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		info, err := s.Load()
		if err != nil {
			return "", err
		}
		if info.AdminPass, err = admin.newToken(info.AdminUser, "all"); err != nil {
			return "", err
		}
		if err := s.Save(info); err != nil {
			return "", err
		}
		if s.cached != nil {
			s.cached = info
		}
		return info.AdminUser, nil
	}()
	if err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(Grace):
	}

	if err := admin.onlyAgenity(user); err != nil {
		return err
	}
	if anew, err := s.endPages(ctx, user); err != nil {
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
func (a asAdmin) onlyAgenity(user string) error {
	info, err := a.s.Load()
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

// endPages ends the pages of the server that are open with an account of Agenity, and says whether
// there could be one. They outlive the password that they were opened with, in the memory of the server, so
// that starts anew. Agenity itself opens none: when nobody ever did, or nobody since the last time, nothing
// has to end.
func (s *Server) endPages(ctx context.Context, user string) (anew bool, err error) {
	accounts, err := asAdmin{ctx, s}.accounts()
	if err != nil {
		return false, err
	}
	last := int64(0)
	for _, u := range accounts {
		if strings.EqualFold(u.Login, user) || strings.HasSuffix(u.Email, Mail) {
			last = max(last, u.Last.Unix())
		}
	}
	file, now := filepath.Join(s.Dir(), "last-page"), strconv.FormatInt(last, 10)
	if ended, _ := os.ReadFile(file); last == 0 || string(ended) == now {
		return false, nil
	}
	if err := s.restart(); err != nil {
		return false, err
	}
	return true, os.WriteFile(file, []byte(now), 0o600)
}
