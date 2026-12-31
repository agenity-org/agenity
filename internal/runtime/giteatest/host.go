// Package giteatest is a stand-in for the built-in Git server, for tests: the accounts, tokens and
// rights that its administrator gives. It refuses what Gitea 28.5 refuses there, which
// TestAProjectAtTheRealProgram shows with the program itself.
package giteatest

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
)

// Account is one at the server.
type Account struct {
	Name, Email, Password string
	Admin                 bool
	Set                   map[string]any // what the administrator said about it
	Tokens                []Token
	Last                  time.Time // when somebody signed in at the pages with it
}

type Token struct {
	ID     int64
	Word   string
	Scopes []string
}

type repository struct {
	ID          int64
	Owner, Name string
	Private     bool
	May         map[string]string // name of an account in small letters: read, write
}

// Host is the server.
type Host struct {
	URL string

	mu      sync.Mutex
	has     state
	file    string // that keeps the state, "" for none
	changes []string
	lost    func(n int) bool
	refused func(method, path string) bool
	pages   map[string]string // the accounts of the pages that are open, by their cookies
	srv     *httptest.Server
}

type state struct {
	Last     int64
	Accounts map[string]*Account // by the name in small letters
	Repos    []*repository
}

// Open is a server that keeps in a file what it has, for a program that is started again.
func Open(file, admin, password string) *Host {
	h := &Host{file: file, has: state{Accounts: map[string]*Account{admin: {Name: admin, Password: password, Admin: true}}}}
	if b, err := os.ReadFile(file); err == nil {
		if err := json.Unmarshal(b, &h.has); err != nil {
			panic(err)
		}
	}
	return h
}

// New starts a server with its administrator.
func New(t testing.TB, admin, password string) *Host {
	t.Helper()
	h := Open("", admin, password)
	h.srv = Serve(h)
	t.Cleanup(h.srv.Close)
	h.URL = h.srv.URL
	return h
}

// Stop ends the server of New, so that somebody else can listen at its address.
func (h *Host) Stop() { h.srv.Close() }

// Serve is httptest.NewServer for one that is the built-in server of a test: it shows that it is, as Gitea
// does with files of its folder. It has an address of its own where the computer has more than one, so
// that no server of another test gets the same one later.
func Serve(next http.Handler) *httptest.Server {
	var texts sync.Map
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if text, ok := texts.LoadAndDelete(r.URL.Path); ok {
			_, _ = io.WriteString(w, text.(string))
			return
		}
		next.ServeHTTP(w, r)
	}))
	if ln, err := net.Listen("tcp", "127.0.0.77:0"); err == nil {
		srv.Listener.Close()
		srv.Listener = ln
	}
	srv.Start()
	discovery.Own(srv.URL, fmt.Sprintf("%p", srv), func(context.Context) (path, text string, err error) {
		path, text = "/assets/"+rand.Text(), rand.Text()
		texts.Store(path, text)
		return path, text, nil
	})
	return srv
}

// Lose says of which changes the answer gets lost: they are made, and nobody hears it. The first
// one from now on has the number 1.
func (h *Host) Lose(lost func(n int) bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lost, h.changes = lost, nil
}

// Refuse says which requests the server cannot do now, nil for none.
func (h *Host) Refuse(refused func(method, path string) bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.refused = refused
}

// Changes are the requests that changed something, since Lose.
func (h *Host) Changes() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.changes)
}

// Make makes a repository, owner/name.
func (h *Host) Make(path string, private bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	owner, name, _ := strings.Cut(path, "/")
	h.make(owner, name, private)
}

func (h *Host) make(owner, name string, private bool) *repository {
	h.has.Last++
	r := &repository{h.has.Last, owner, name, private, map[string]string{}}
	h.has.Repos = append(h.has.Repos, r)
	return r
}

// Rename gives a repository another name, and with "" it is gone.
func (h *Host) Rename(path, name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.at(path)
	if r.Name = name; name == "" {
		h.has.Repos = slices.DeleteFunc(h.has.Repos, func(one *repository) bool { return one == r })
	}
}

// Join makes an account by hand, or changes one.
func (h *Host) Join(a Account) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.has.Accounts[strings.ToLower(a.Name)] = &a
}

// Let lets an account into a repository.
func (h *Host) Let(name, path, may string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.at(path).May[strings.ToLower(name)] = may
}

// StartAnew is what a new process does: no page is open any more.
func (h *Host) StartAnew() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pages = nil
}

// Give makes a token of an account.
func (h *Host) Give(name string, scopes ...string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.give(h.has.Accounts[strings.ToLower(name)], scopes).Word
}

func (h *Host) give(a *Account, scopes []string) Token {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	h.has.Last++
	a.Tokens = append(a.Tokens, Token{h.has.Last, hex.EncodeToString(b), scopes})
	return a.Tokens[len(a.Tokens)-1]
}

// Accounts are those that are there, by their names.
func (h *Host) Accounts() map[string]Account {
	h.mu.Lock()
	defer h.mu.Unlock()
	all := map[string]Account{}
	for name, a := range h.has.Accounts {
		one := *a
		one.Tokens, one.Set = slices.Clone(a.Tokens), maps.Clone(a.Set)
		all[name] = one
	}
	return all
}

// Private says whether a repository is.
func (h *Host) Private(path string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.at(path).Private
}

// May says what somebody with this login can do with a repository: "", "read", "write" or "admin".
func (h *Host) May(name, word, path string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.may(h.who(name, word), h.at(path))
}

func (h *Host) may(a *Account, r *repository) string {
	switch {
	case a == nil || r == nil:
		return ""
	case a.Admin || strings.EqualFold(a.Name, r.Owner):
		return "admin"
	}
	if may := r.May[strings.ToLower(a.Name)]; may != "" {
		return may
	}
	if !r.Private {
		return "read"
	}
	return ""
}

func (h *Host) who(name, word string) *Account {
	a := h.has.Accounts[strings.ToLower(name)]
	if a == nil || word == "" || word != a.Password && !slices.ContainsFunc(a.Tokens, func(t Token) bool { return t.Word == word }) {
		return nil
	}
	return a
}

func (h *Host) at(path string) *repository {
	for _, r := range h.has.Repos {
		if strings.EqualFold(r.Owner+"/"+r.Name, path) {
			return r
		}
	}
	return nil
}

var validName = regexp.MustCompile(`^[A-Za-z0-9]([-_.]?[A-Za-z0-9])*$`)

func (h *Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	path, _ := strings.CutPrefix(r.URL.Path, "/api/v1")
	name, word, _ := r.BasicAuth()
	me := h.who(name, word)
	if path == "/user/login" || path == "/-/admin" {
		h.page(w, r)
		return
	}
	if path == "/version" {
		answer(w, http.StatusOK, map[string]any{"version": "28.5.0"})
		return
	}
	if me == nil {
		w.Header().Set("WWW-Authenticate", `Basic realm="Gitea"`)
		answer(w, http.StatusUnauthorized, map[string]any{"message": "user does not exist"})
		return
	}
	if repo, ok := strings.CutSuffix(strings.Trim(r.URL.Path, "/"), ".git/info/refs"); ok && h.may(me, h.at(repo)) != "" {
		w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement") // of a repository without a commit
		_, _ = io.WriteString(w, "001e# service=git-upload-pack\n00000000")
		return
	}
	if h.refused != nil && h.refused(r.Method, path) {
		answer(w, http.StatusInternalServerError, map[string]any{"message": "database is locked"})
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	status, what := h.does(me, r, strings.Split(strings.Trim(path, "/"), "/"), body)
	if r.Method != http.MethodGet && status < 300 {
		h.changes = append(h.changes, r.Method+" "+path)
		h.keep()
		if h.lost != nil && h.lost(len(h.changes)) {
			panic(http.ErrAbortHandler)
		}
	}
	answer(w, status, what)
}

func (h *Host) keep() {
	if h.file != "" {
		b, _ := json.Marshal(h.has)
		// In one step: a program that is killed just then finds afterwards what it had before.
		if os.WriteFile(h.file+".new", b, 0o600) == nil {
			_ = os.Rename(h.file+".new", h.file)
		}
	}
}

// page signs somebody in with a password, and shows a page to an administrator who did that before. Another
// password ends none that is open.
func (h *Host) page(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a := h.has.Accounts[strings.ToLower(r.PostFormValue("user_name"))]
		if a == nil || a.Password == "" || r.PostFormValue("password") != a.Password {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if h.pages == nil {
			h.pages = map[string]string{}
		}
		cookie := rand.Text()
		a.Last, h.pages[cookie] = time.Now(), strings.ToLower(a.Name)
		h.keep()
		http.SetCookie(w, &http.Cookie{Name: "i_like_gitea", Value: cookie, Path: "/"})
		return
	}
	if c, err := r.Cookie("i_like_gitea"); err != nil || h.has.Accounts[h.pages[c.Value]] == nil || !h.has.Accounts[h.pages[c.Value]].Admin {
		w.WriteHeader(http.StatusForbidden)
	}
}

func answer(w http.ResponseWriter, status int, what any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if what != nil {
		_ = json.NewEncoder(w).Encode(what)
	}
}

func (r *repository) view() map[string]any {
	return map[string]any{"id": r.ID, "name": r.Name, "full_name": r.Owner + "/" + r.Name, "private": r.Private}
}

func (a *Account) view() map[string]any {
	return map[string]any{"login": a.Name, "email": a.Email, "login_name": "", "source_id": 0, "is_admin": a.Admin, "last_login": a.Last}
}

// page is a part of a list, as the query wants it.
func page[T any](r *http.Request, all []T, view func(T) map[string]any) []map[string]any {
	limit, _ := strconv.Atoi(cmp.Or(r.URL.Query().Get("limit"), "30"))
	n, _ := strconv.Atoi(cmp.Or(r.URL.Query().Get("page"), "1"))
	limit = min(limit, 50)
	some := []map[string]any{}
	for i := (n - 1) * limit; i < min(n*limit, len(all)); i++ {
		some = append(some, view(all[i]))
	}
	return some
}

func (h *Host) does(me *Account, r *http.Request, at []string, body map[string]any) (int, any) {
	text := func(name string) string { s, _ := body[name].(string); return s }
	no := func(status int, why string) (int, any) { return status, map[string]any{"message": why} }
	switch what := at[0]; {
	case what == "user" && len(at) == 1:
		return http.StatusOK, me.view()
	case what == "user" && at[1] == "repos" && r.Method == http.MethodPost:
		if h.at(me.Name+"/"+text("name")) != nil {
			return no(http.StatusConflict, "The repository with the same name already exists.")
		}
		if most, limited := me.Set["max_repo_creation"].(float64); limited && most == 0 {
			return no(http.StatusForbidden, "The user has reached the limit.")
		}
		private, _ := body["private"].(bool)
		return http.StatusCreated, h.make(me.Name, text("name"), private).view()
	case what == "repos" && at[1] == "search":
		return http.StatusOK, map[string]any{"ok": true, "data": page(r, slices.DeleteFunc(slices.Clone(h.has.Repos), func(one *repository) bool { return h.may(me, one) == "" }), (*repository).view)}
	case what == "repositories":
		i := slices.IndexFunc(h.has.Repos, func(one *repository) bool { return strconv.FormatInt(one.ID, 10) == at[1] })
		if i < 0 || h.may(me, h.has.Repos[i]) == "" {
			return no(http.StatusNotFound, "The target couldn't be found.")
		}
		return http.StatusOK, h.has.Repos[i].view()
	case what == "repos" && len(at) >= 3:
		one := h.at(at[1] + "/" + at[2])
		may := h.may(me, one)
		if may == "" {
			return no(http.StatusNotFound, "The target couldn't be found.")
		}
		if r.Method == http.MethodGet && len(at) == 3 {
			return http.StatusOK, one.view()
		}
		if may != "admin" {
			return no(http.StatusForbidden, "user should be an owner or a collaborator with admin write of a repository")
		}
		if len(at) == 3 && r.Method == http.MethodPatch {
			if private, said := body["private"].(bool); said {
				one.Private = private
			}
			return http.StatusOK, one.view()
		}
		if len(at) == 4 && at[3] == "collaborators" && r.Method == http.MethodGet {
			names := slices.DeleteFunc(slices.Sorted(maps.Keys(one.May)), func(name string) bool { return h.has.Accounts[name] == nil })
			return http.StatusOK, page(r, names, func(name string) map[string]any { return h.has.Accounts[name].view() })
		}
		if len(at) == 6 && at[3] == "collaborators" && at[5] == "permission" && h.has.Accounts[strings.ToLower(at[4])] != nil {
			return http.StatusOK, map[string]any{"permission": cmp.Or(h.may(h.has.Accounts[strings.ToLower(at[4])], one), "none")}
		}
		if len(at) == 5 && at[3] == "collaborators" && r.Method == http.MethodPut && h.has.Accounts[strings.ToLower(at[4])] != nil {
			one.May[strings.ToLower(at[4])] = text("permission")
			return http.StatusNoContent, nil
		}
		if len(at) == 5 && at[3] == "collaborators" && r.Method == http.MethodDelete {
			delete(one.May, strings.ToLower(at[4]))
			return http.StatusNoContent, nil
		}
	case what == "users" && len(at) == 2 && h.has.Accounts[strings.ToLower(at[1])] != nil:
		return http.StatusOK, h.has.Accounts[strings.ToLower(at[1])].view()
	case what == "users" && len(at) > 2 && at[2] == "tokens" && h.has.Accounts[strings.ToLower(at[1])] != nil:
		a := h.has.Accounts[strings.ToLower(at[1])]
		if !me.Admin && a != me {
			return no(http.StatusForbidden, "user should be the site admin or the same user")
		}
		return h.tokens(a, r, at[3:], body)
	case what == "admin" && !me.Admin:
		return no(http.StatusForbidden, "user should be the site admin")
	case what == "admin" && at[1] == "users":
		return h.administers(r, at[2:], body)
	}
	return no(http.StatusNotFound, "not found")
}

func (h *Host) tokens(a *Account, r *http.Request, at []string, body map[string]any) (int, any) {
	switch {
	case r.Method == http.MethodGet:
		return http.StatusOK, page(r, a.Tokens, func(t Token) map[string]any {
			return map[string]any{"id": t.ID, "token_last_eight": t.Word[32:]}
		})
	case r.Method == http.MethodPost:
		var scopes []string
		all, _ := body["scopes"].([]any)
		for _, one := range all {
			scopes = append(scopes, one.(string))
		}
		if len(scopes) == 0 {
			return http.StatusBadRequest, map[string]any{"message": "access token must have a scope"}
		}
		t := h.give(a, scopes)
		return http.StatusCreated, map[string]any{"id": t.ID, "sha1": t.Word, "scopes": scopes}
	}
	n := len(a.Tokens)
	a.Tokens = slices.DeleteFunc(a.Tokens, func(t Token) bool { return len(at) == 1 && strconv.FormatInt(t.ID, 10) == at[0] })
	if len(a.Tokens) == n {
		return http.StatusNotFound, nil
	}
	return http.StatusNoContent, nil
}

func (h *Host) administers(r *http.Request, at []string, body map[string]any) (int, any) {
	text := func(name string) string { s, _ := body[name].(string); return s }
	no := func(status int, why string) (int, any) { return status, map[string]any{"message": why} }
	if len(at) == 0 {
		if r.Method == http.MethodGet {
			names := slices.Sorted(maps.Keys(h.has.Accounts))
			return http.StatusOK, page(r, names, func(name string) map[string]any { return h.has.Accounts[name].view() })
		}
		name := text("username")
		if h.has.Accounts[strings.ToLower(name)] != nil || !validName.MatchString(name) || len(name) > 40 || text("email") == "" || text("password") == "" {
			return no(http.StatusUnprocessableEntity, "this account cannot be made: "+name)
		}
		a := &Account{Name: name, Email: text("email"), Password: text("password"), Set: body}
		h.has.Accounts[strings.ToLower(name)] = a
		return http.StatusCreated, a.view()
	}
	a := h.has.Accounts[strings.ToLower(at[0])]
	if a == nil {
		return no(http.StatusNotFound, "user does not exist")
	}
	if r.Method == http.MethodDelete {
		if slices.ContainsFunc(h.has.Repos, func(one *repository) bool { return strings.EqualFold(one.Owner, a.Name) }) {
			return no(http.StatusUnprocessableEntity, "user still has ownership of repositories")
		}
		delete(h.has.Accounts, strings.ToLower(a.Name))
		for _, one := range h.has.Repos {
			delete(one.May, strings.ToLower(a.Name))
		}
		return http.StatusNoContent, nil
	}
	if _, said := body["login_name"]; !said {
		return no(http.StatusUnprocessableEntity, "[LoginName]: Required")
	}
	if a.Set == nil {
		a.Set = map[string]any{}
	}
	maps.Copy(a.Set, body)
	if admin, said := body["admin"].(bool); said {
		a.Admin = admin
	}
	a.Password = cmp.Or(text("password"), a.Password)
	return http.StatusOK, a.view()
}
