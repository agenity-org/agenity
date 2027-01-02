// Package gitapptest is a stand-in for a GitHub with Apps, for tests. It is as strict as the
// descriptions of GitHub allow: a code is good once and for an hour, a signature is checked with the
// key, its times and its number, and a token opens the repositories and has the rights that it was
// made with. What GitHub says only in its own words is marked with "words".
//
//	https://docs.github.com/en/apps/sharing-github-apps/registering-a-github-app-from-a-manifest
//	https://docs.github.com/en/rest/apps/apps
//	https://docs.github.com/en/rest/authentication/permissions-required-for-github-apps
package gitapptest

import (
	"cmp"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/forge/forgetest"
)

// Host is a GitHub at an address of its own, as a company has it.
type Host struct {
	URL string

	// Set these before the first request.
	Git   string                      // the folder with owner/name.git, for git over http
	Repos http.Handler                // answers below /api/v3/repos when the token may ask; else {} comes back
	Token func(answer map[string]any) // changes what it says of a new token, as GitHub never should

	mu            sync.Mutex
	accounts      map[string]*account
	repositories  []*repository
	apps          []*app
	installations []*installation
	tokens        map[string]*token
	classic       map[string]*account // tokens that a person made by hand
	former        map[string]int64    // names that a repository had, in small letters
	hooks         string              // the folder with what git asks before a branch changes
	last          int64

	off    time.Duration // of its clock
	silent bool
	limits map[int64]time.Time // by installation, 0 for all Apps
	asked  map[string]int
	seen   []string
}

type account struct {
	id           int64
	name         string
	organization bool
}

type repository struct {
	id   int64
	path string
}

type app struct {
	id        int64
	slug      string
	owner     *account
	rights    map[string]string
	key       *rsa.PrivateKey
	code      string
	codeEnds  time.Time
	gone      bool
	setup     string
	pemSecret string
}

type installation struct {
	id        int64
	app       *app
	all       bool
	has       []int64
	rights    map[string]string
	suspended bool
}

type token struct {
	of     *installation
	has    []int64 // nil for all that the installation has
	rights map[string]string
	ends   time.Time
}

// New has the person ada and the organization acme.
func New(t testing.TB) *Host {
	t.Helper()
	forgetest.Needs(t, "github") // without its folder nothing can have an App there
	h := &Host{accounts: map[string]*account{}, tokens: map[string]*token{}, limits: map[int64]time.Time{}, asked: map[string]int{}, last: 100}
	h.accounts["ada"] = &account{id: 7, name: "ada"}
	h.accounts["acme"] = &account{id: 8, name: "acme", organization: true}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	h.URL = srv.URL
	return h
}

func (h *Host) next() int64 { h.last++; return h.last }

// Make makes a repository, and says its number.
func (h *Host) Make(path string) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	owner, _, _ := strings.Cut(path, "/")
	if h.accounts[owner] == nil {
		h.accounts[owner] = &account{id: h.next(), name: owner, organization: true}
	}
	r := &repository{h.next(), path}
	h.repositories = append(h.repositories, r)
	return r.id
}

// Rename gives a repository another name. Its number stays, and the old address leads on to it until another
// repository has that name.
//
//	https://docs.github.com/en/repositories/creating-and-managing-repositories/renaming-a-repository
func (h *Host) Rename(path, to string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.at(path)
	if h.former == nil {
		h.former = map[string]int64{}
	}
	h.former[strings.ToLower(r.path)] = r.id
	if h.Git != "" {
		if err := os.Rename(filepath.Join(h.Git, r.path+".git"), filepath.Join(h.Git, to+".git")); err != nil {
			panic(err)
		}
	}
	r.path = to
}

// Classic is a token that a person has made by hand, with all rights. It opens every repository.
func (h *Host) Classic(word, person string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.classic == nil {
		h.classic = map[string]*account{}
	}
	if h.accounts[person] == nil {
		h.accounts[person] = &account{id: h.next(), name: person}
	}
	h.classic[word] = h.accounts[person]
}

// Address is that of a clone.
func (h *Host) Address(path string) string { return h.URL + "/" + path + ".git" }

func (h *Host) at(path string) *repository {
	i := slices.IndexFunc(h.repositories, func(r *repository) bool { return strings.EqualFold(r.path, path) })
	if i < 0 {
		return nil
	}
	return h.repositories[i]
}

// movedTo is the repository that had this name before, nil when there is none or another one has it now.
func (h *Host) movedTo(path string) *repository {
	id, was := h.former[strings.ToLower(path)]
	if !was || h.at(path) != nil {
		return nil
	}
	i := slices.IndexFunc(h.repositories, func(r *repository) bool { return r.id == id })
	return h.repositories[i]
}

// Create is the person who says "Create" on the page that action opens with this manifest. It
// returns where GitHub sends the browser then. A manifest that GitHub would not take is an error.
func (h *Host) Create(action, manifest, state string) (back string, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	who := "ada"
	if rest, is := strings.CutPrefix(action, h.URL+"/organizations/"); is {
		who = strings.TrimSuffix(rest, "/settings/apps/new")
	} else if action != h.URL+"/settings/apps/new" {
		return "", fmt.Errorf("404 at %s", action)
	}
	owner := h.accounts[who]
	if owner == nil {
		return "", fmt.Errorf("404: no organization %s", who)
	}
	var m struct {
		Name   string            `json:"name"`
		URL    string            `json:"url"`
		Back   string            `json:"redirect_url"`
		Setup  string            `json:"setup_url"`
		Public bool              `json:"public"`
		Rights map[string]string `json:"default_permissions"`
		Hook   *struct{ URL string }
	}
	if err := json.Unmarshal([]byte(manifest), &m); err != nil {
		return "", err
	}
	slug := strings.ToLower(strings.ReplaceAll(m.Name, " ", "-"))
	switch {
	case m.URL == "":
		return "", fmt.Errorf("url is required")
	case m.Name == "" || len(m.Name) > 34:
		return "", fmt.Errorf("the name %q has to have 1 to 34 characters", m.Name)
	case slices.ContainsFunc(h.apps, func(a *app) bool { return a.slug == slug }) || h.accounts[slug] != nil:
		return "", fmt.Errorf("the name %q is taken", m.Name)
	case m.Hook != nil && m.Hook.URL == "":
		return "", fmt.Errorf("hook_attributes needs a url")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", err
	}
	a := &app{id: h.next(), slug: slug, owner: owner, rights: m.Rights, key: key, code: rand.Text(), codeEnds: time.Now().Add(time.Hour), setup: m.Setup}
	a.pemSecret = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	h.apps = append(h.apps, a)
	to, err := url.Parse(m.Back)
	if err != nil {
		return "", err
	}
	q := to.Query()
	q.Set("code", a.code)
	if state != "" {
		q.Set("state", state)
	}
	to.RawQuery = q.Encode()
	return to.String(), nil
}

// Key is the private key of an App, to look for where it must not be.
func (h *Host) Key(slug string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.app(slug).pemSecret
}

func (h *Host) app(slug string) *app {
	i := slices.IndexFunc(h.apps, func(a *app) bool { return a.slug == slug })
	if i < 0 {
		return nil
	}
	return h.apps[i]
}

func (h *Host) installed(slug string) *installation {
	i := slices.IndexFunc(h.installations, func(i *installation) bool { return i.app.slug == slug })
	if i < 0 {
		return nil
	}
	return h.installations[i]
}

// Install is the person who installs an App for these repositories, for all without any, or
// changes the choice. It returns where GitHub sends the browser then.
func (h *Host) Install(slug string, paths ...string) (seen string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	a := h.app(slug)
	in, action := h.installed(slug), "update"
	if in == nil {
		in, action = &installation{id: h.next(), app: a, rights: cloned(a.rights)}, "install"
		h.installations = append(h.installations, in)
	}
	in.all, in.has = len(paths) == 0, nil
	for _, p := range paths {
		in.has = append(in.has, h.at(p).id)
	}
	return fmt.Sprintf("%s?installation_id=%d&setup_action=%s", a.setup, in.id, action)
}

func cloned(m map[string]string) map[string]string {
	n := map[string]string{}
	for k, v := range m {
		n[k] = v
	}
	return n
}

// Uninstall takes it out of the account.
func (h *Host) Uninstall(slug string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.installations = slices.DeleteFunc(h.installations, func(i *installation) bool { return i.app.slug == slug })
}

// Suspend switches an installation off, or on again.
func (h *Host) Suspend(slug string, is bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.installed(slug).suspended = is
}

// Delete deletes the App itself.
func (h *Host) Delete(slug string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.app(slug).gone = true
	h.installations = slices.DeleteFunc(h.installations, func(i *installation) bool { return i.app.slug == slug })
}

// Rights changes what the installation has, "" takes a right away, and says what it had. The App still
// asks for all.
func (h *Host) Rights(slug, name, level string) (had string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	in := h.installed(slug)
	had = in.rights[name]
	if in.rights[name] = level; level == "" {
		delete(in.rights, name)
	}
	return had
}

// Silent makes the host break off each request.
func (h *Host) Silent(is bool) { h.mu.Lock(); defer h.mu.Unlock(); h.silent = is }

// Clock sets how far its clock is before the one of this computer.
func (h *Host) Clock(off time.Duration) { h.mu.Lock(); defer h.mu.Unlock(); h.off = off }

// Limit lets it answer nothing more until then: what an App asks for itself, or its installation.
func (h *Host) Limit(slug string, until time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if slug == "" {
		h.limits[0] = until
		return
	}
	h.limits[h.installed(slug).id] = until
}

// Asked is how often each kind of request came, and Seen each request in order.
func (h *Host) Asked() map[string]int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := map[string]int{}
	for k, v := range h.asked {
		n[k] = v
	}
	return n
}

// Forget begins to count anew.
func (h *Host) Forget() { h.mu.Lock(); defer h.mu.Unlock(); h.asked, h.seen = map[string]int{}, nil }

// Seen are the requests with who sent them.
func (h *Host) Seen() []string { h.mu.Lock(); defer h.mu.Unlock(); return slices.Clone(h.seen) }

// May says what a token opens: its repositories and its rights, "" when it opens nothing.
func (h *Host) May(word string) (repositories []string, rights map[string]string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	t := h.tokens[word]
	if t == nil || time.Now().Add(h.off).After(t.ends) {
		return nil, nil
	}
	for _, r := range h.repositories {
		if h.reaches(t, r) {
			repositories = append(repositories, r.path)
		}
	}
	return repositories, cloned(t.rights)
}

// EndAll ends all tokens, as if an hour had passed.
func (h *Host) EndAll() { h.mu.Lock(); defer h.mu.Unlock(); clear(h.tokens) }

func (h *Host) reaches(t *token, r *repository) bool {
	owner, _, _ := strings.Cut(r.path, "/")
	in := t.of
	return strings.EqualFold(owner, in.app.owner.name) && !in.suspended && slices.Contains(h.installations, in) && !in.app.gone &&
		(in.all || slices.Contains(in.has, r.id)) && (t.has == nil || slices.Contains(t.has, r.id))
}

func (h *Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	silent, off := h.silent, h.off
	h.mu.Unlock()
	if silent {
		if c, _, err := http.NewResponseController(w).Hijack(); err == nil {
			_ = c.Close()
		}
		return
	}
	w.Header().Set("Date", time.Now().Add(off).UTC().Format(http.TimeFormat))
	if path, is := strings.CutPrefix(r.URL.Path, "/api/v3"); is {
		h.api(w, r, path)
		return
	}
	h.git(w, r)
}

func say(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if status != http.StatusNoContent {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func no(w http.ResponseWriter, status int, words string) {
	say(w, status, map[string]any{"message": words})
}

func (h *Host) counts(what string, r *http.Request, who string) {
	h.asked[what]++
	h.seen = append(h.seen, who+" "+r.Method+" "+r.URL.RequestURI())
}

func (h *Host) limited(w http.ResponseWriter, of int64) bool {
	until := h.limits[of]
	if !time.Now().Before(until) {
		return false
	}
	w.Header().Set("X-RateLimit-Limit", "5000")
	w.Header().Set("X-RateLimit-Remaining", "0")
	w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(until.Add(h.off).Unix(), 10))
	no(w, http.StatusForbidden, "API rate limit exceeded for installation.") // words
	return true
}

func (h *Host) api(w http.ResponseWriter, r *http.Request, path string) {
	word := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	at := strings.Split(strings.Trim(path, "/"), "/")
	if at[0] == "repos" && len(at) >= 3 || at[0] == "repositories" && len(at) >= 2 {
		h.repo(w, r, word, at)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case at[0] == "user" && len(at) == 1:
		if who := h.classic[word]; who != nil {
			say(w, http.StatusOK, map[string]any{"id": who.id, "login": who.name, "name": who.name})
			return
		}
		no(w, http.StatusUnauthorized, "Bad credentials")
	case at[0] == "rate_limit": // GitHub does not count this one
		if t := h.tokens[word]; h.classic[word] == nil && (t == nil || time.Now().Add(h.off).After(t.ends)) {
			no(w, http.StatusUnauthorized, "Bad credentials")
			return
		}
		h.seen = append(h.seen, "installation GET /api/v3/rate_limit")
		say(w, http.StatusOK, map[string]any{"rate": map[string]any{"limit": 5000}})
	case at[0] == "app-manifests" && len(at) == 3 && at[2] == "conversions" && r.Method == http.MethodPost:
		h.counts("app", r, "nobody")
		i := slices.IndexFunc(h.apps, func(a *app) bool { return a.code != "" && a.code == at[1] })
		if i < 0 || time.Now().After(h.apps[i].codeEnds) {
			no(w, http.StatusNotFound, "Not Found")
			return
		}
		a := h.apps[i]
		a.code = ""
		kind := "User"
		page := h.URL + "/github-apps/" + a.slug // so on a company's own server
		if a.owner.organization {
			kind = "Organization"
		}
		say(w, http.StatusCreated, map[string]any{"id": a.id, "slug": a.slug, "client_id": fmt.Sprintf("Iv1.%d", a.id), "client_secret": rand.Text(), "webhook_secret": nil,
			"pem": a.pemSecret, "name": a.slug, "html_url": page, "permissions": a.rights,
			"owner": map[string]any{"login": a.owner.name, "id": a.owner.id, "type": kind}})
	case at[0] == "app":
		h.counts("app", r, "app")
		a, why := h.signedBy(word)
		if a == nil {
			no(w, http.StatusUnauthorized, why)
			return
		}
		if a.gone {
			no(w, http.StatusNotFound, "Integration not found") // words
			return
		}
		if h.limited(w, 0) {
			return
		}
		h.asApp(w, r, a, at[1:])
	case at[0] == "installation":
		t := h.tokens[word]
		if t == nil || time.Now().Add(h.off).After(t.ends) {
			h.counts("nobody", r, "nobody")
			no(w, http.StatusUnauthorized, "Bad credentials")
			return
		}
		h.counts("installation", r, "installation")
		switch {
		case len(at) == 2 && at[1] == "token" && r.Method == http.MethodDelete:
			delete(h.tokens, word)
			say(w, http.StatusNoContent, nil)
		case len(at) == 2 && at[1] == "repositories" && !h.limited(w, t.of.id):
			var all []map[string]any
			for _, repo := range h.repositories {
				if h.reaches(t, repo) {
					all = append(all, h.view(repo))
				}
			}
			say(w, http.StatusOK, map[string]any{"total_count": len(all), "repositories": paged(r, all)})
		}
	default:
		no(w, http.StatusNotFound, "Not Found")
	}
}

func paged[T any](r *http.Request, all []T) []T {
	per, _ := strconv.Atoi(cmp.Or(r.FormValue("per_page"), "30"))
	page, _ := strconv.Atoi(cmp.Or(r.FormValue("page"), "1"))
	from := min(len(all), (page-1)*min(per, 100))
	return append([]T{}, all[from:min(len(all), from+min(per, 100))]...)
}

func (h *Host) view(r *repository) map[string]any {
	_, name, _ := strings.Cut(r.path, "/")
	return map[string]any{"id": r.id, "name": name, "full_name": r.path, "clone_url": h.URL + "/" + r.path + ".git", "default_branch": "main", "private": true, "updated_at": "2026-12-30T10:00:00Z"}
}

// signedBy is the App whose signature this is. The words are GitHub's.
func (h *Host) signedBy(word string) (*app, string) {
	parts := strings.Split(word, ".")
	if len(parts) != 3 {
		return nil, "A JSON web token could not be decoded"
	}
	text, err := base64.RawURLEncoding.DecodeString(parts[1])
	var c struct {
		Iat, Exp int64
		Iss      any
	}
	if err != nil || json.Unmarshal(text, &c) != nil {
		return nil, "A JSON web token could not be decoded"
	}
	i := slices.IndexFunc(h.apps, func(a *app) bool { return fmt.Sprint(c.Iss) == strconv.FormatInt(a.id, 10) })
	if i < 0 {
		return nil, "'Issuer' claim ('iss') must be an Integer"
	}
	a := h.apps[i]
	sign, err := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err != nil || rsa.VerifyPKCS1v15(&a.key.PublicKey, crypto.SHA256, sum[:], sign) != nil {
		return nil, "A JSON web token could not be decoded"
	}
	now := time.Now().Add(h.off)
	switch {
	case time.Unix(c.Exp, 0).After(now.Add(10 * time.Minute)):
		return nil, "'Expiration time' claim ('exp') is too far in the future"
	case time.Unix(c.Exp, 0).Before(now):
		return nil, "'Expiration time' claim ('exp') must be a numeric value representing the future time at which the assertion expires"
	case time.Unix(c.Iat, 0).After(now):
		return nil, "'Issued at' claim ('iat') must be an Integer representing the time that the assertion was issued"
	}
	return a, ""
}

var levels = map[string]int{"read": 1, "write": 2, "admin": 3}

func (h *Host) asApp(w http.ResponseWriter, r *http.Request, a *app, at []string) {
	switch {
	case len(at) == 0:
		say(w, http.StatusOK, map[string]any{"id": a.id, "slug": a.slug, "permissions": a.rights})
	case len(at) == 1 && at[0] == "installations":
		var all []map[string]any
		for _, in := range h.installations {
			if in.app != a {
				continue
			}
			which, page := "selected", h.URL+"/settings/installations/"
			if in.all {
				which = "all"
			}
			if a.owner.organization {
				page = h.URL + "/organizations/" + a.owner.name + "/settings/installations/"
			}
			one := map[string]any{"id": in.id, "html_url": page + strconv.FormatInt(in.id, 10), "repository_selection": which, "permissions": in.rights,
				"account": map[string]any{"login": a.owner.name}, "suspended_at": nil}
			if in.suspended {
				one["suspended_at"] = "2026-12-30T10:00:00Z"
			}
			all = append(all, one)
		}
		say(w, http.StatusOK, paged(r, all))
	case len(at) == 3 && at[0] == "installations" && at[2] == "access_tokens" && r.Method == http.MethodPost:
		i := slices.IndexFunc(h.installations, func(in *installation) bool { return in.app == a && strconv.FormatInt(in.id, 10) == at[1] })
		if i < 0 {
			no(w, http.StatusNotFound, "Not Found")
			return
		}
		in := h.installations[i]
		if in.suspended {
			no(w, http.StatusForbidden, "This installation has been suspended") // words
			return
		}
		var ask struct {
			IDs    []int64           `json:"repository_ids"`
			Rights map[string]string `json:"permissions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&ask)
		t := &token{of: in, has: ask.IDs, rights: ask.Rights, ends: time.Now().Add(h.off).Add(time.Hour)}
		if ask.Rights == nil {
			t.rights = cloned(in.rights)
		}
		for name, how := range ask.Rights {
			if levels[in.rights[name]] < levels[how] {
				no(w, http.StatusUnprocessableEntity, "The permissions requested are not granted to this installation.") // words
				return
			}
		}
		answer := map[string]any{"expires_at": t.ends.UTC().Format(time.RFC3339), "permissions": t.rights, "repository_selection": "all"}
		if ask.IDs != nil {
			var has []map[string]any
			for _, id := range ask.IDs {
				n := slices.IndexFunc(h.repositories, func(r *repository) bool { return r.id == id && h.reaches(t, r) })
				if n < 0 {
					no(w, http.StatusUnprocessableEntity, "There is at least one repository that does not exist or is not accessible to the parent installation.") // words
					return
				}
				has = append(has, h.view(h.repositories[n]))
			}
			answer["repositories"], answer["repository_selection"] = has, "selected"
		}
		// Since October 2026: https://github.blog/changelog/2026-10-02-stateless-github-app-installation-tokens-rolled-out/
		word := fmt.Sprintf("ghs_%d_eyJhbGciOiJSUzI1NiJ9.eyJ%s.%s", a.id, strings.Repeat(rand.Text(), 6), strings.Repeat(rand.Text(), 13))
		answer["token"] = word
		h.tokens[word] = t
		if h.Token != nil {
			h.Token(answer)
		}
		say(w, http.StatusCreated, answer)
	default:
		no(w, http.StatusNotFound, "Not Found")
	}
}

// needs is the right for a request about a repository.
func needs(method string, at []string) (name, how string) {
	how = "read"
	if method != http.MethodGet {
		how = "write"
	}
	if len(at) == 0 {
		return "metadata", how
	}
	switch at[0] {
	case "issues", "labels":
		return "issues", how
	case "pulls":
		if at[len(at)-1] == "merge" && method != http.MethodGet {
			return "contents", "write"
		}
		return "pull_requests", how
	case "statuses":
		return "statuses", how
	case "commits":
		if strings.HasPrefix(at[len(at)-1], "check") {
			return "checks", how
		}
		if strings.HasPrefix(at[len(at)-1], "status") {
			return "statuses", how
		}
	}
	return "contents", how
}

func (h *Host) repo(w http.ResponseWriter, r *http.Request, word string, at []string) {
	h.mu.Lock()
	var repo, former *repository
	rest := at[min(len(at), 3):]
	if at[0] == "repositories" {
		rest = at[2:]
		if i := slices.IndexFunc(h.repositories, func(r *repository) bool { return strconv.FormatInt(r.id, 10) == at[1] }); i >= 0 {
			repo = h.repositories[i]
		}
	} else if repo = h.at(at[1] + "/" + at[2]); repo == nil {
		former = h.movedTo(at[1] + "/" + at[2])
	}
	t := h.tokens[word]
	if t != nil && time.Now().Add(h.off).After(t.ends) {
		t = nil
	}
	name, how := needs(r.Method, rest)
	answered := true
	switch {
	case former != nil && (h.classic[word] != nil || t != nil && h.reaches(t, former)):
		http.Redirect(w, r, strings.TrimSuffix(h.URL+"/api/v3/repositories/"+strconv.FormatInt(former.id, 10)+"/"+strings.Join(rest, "/"), "/"), http.StatusMovedPermanently)
	case h.classic[word] != nil && repo != nil:
		h.counts("classic", r, h.classic[word].name)
		answered = false
	case word != "" && t == nil:
		h.counts("nobody", r, "nobody")
		no(w, http.StatusUnauthorized, "Bad credentials")
	case t == nil || repo == nil || !h.reaches(t, repo):
		h.counts("other", r, "other")
		no(w, http.StatusNotFound, "Not Found")
	case h.limited(w, t.of.id):
	case levels[t.rights[name]] < levels[how]:
		h.counts("other", r, "other")
		no(w, http.StatusForbidden, "Resource not accessible by integration")
	default:
		h.counts("repository", r, t.of.app.slug)
		answered = false
	}
	h.mu.Unlock()
	switch {
	case answered:
	case h.Repos != nil:
		h.Repos.ServeHTTP(w, r)
	default:
		say(w, http.StatusOK, map[string]any{})
	}
}

// git answers git over http, with a token as the password.
func (h *Host) git(w http.ResponseWriter, r *http.Request) {
	path, rest, is := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), ".git/")
	if !is || h.Git == "" {
		http.NotFound(w, r)
		return
	}
	user, word, _ := r.BasicAuth()
	h.mu.Lock()
	t, repo := h.tokens[word], h.at(path)
	former := h.movedTo(path)
	if former != nil {
		repo = former
	}
	how := 1
	if strings.Contains(r.URL.RawQuery+r.URL.Path, "receive-pack") {
		how = 2
	}
	person := h.classic[word]
	may := person != nil && repo != nil || t != nil && user == "x-access-token" && !time.Now().Add(h.off).After(t.ends) && repo != nil && h.reaches(t, repo) && levels[t.rights["contents"]] >= how
	env := []string{"GIT_PROJECT_ROOT=" + h.Git, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=" + user}
	if may && former == nil {
		who := ""
		if person != nil {
			who = person.name
		} else {
			who = t.of.app.slug
		}
		h.counts("git", r, who)
		if person == nil && levels[t.rights["workflows"]] < 2 && how == 2 {
			env = append(env, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.hooksPath", "GIT_CONFIG_VALUE_0="+h.noWorkflows())
		}
	}
	h.mu.Unlock()
	switch {
	case word == "":
		w.Header().Set("WWW-Authenticate", `Basic realm="GitHub"`)
		http.Error(w, "sign in", http.StatusUnauthorized)
		return
	case !may:
		http.Error(w, "Repository not found.", http.StatusNotFound)
		return
	case former != nil:
		http.Redirect(w, r, h.URL+"/"+former.path+".git/"+rest+"?"+r.URL.RawQuery, http.StatusMovedPermanently)
		return
	}
	where, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	r.Header.Set("Content-Type", cmp.Or(r.Header.Get("Content-Type"), "text/plain"))
	(&cgi.Handler{Path: filepath.Join(strings.TrimSpace(string(where)), "git-http-backend"), Env: env}).ServeHTTP(w, r)
}

// noWorkflows is what git asks for each branch that an App without the right for workflows pushes. The words are GitHub's own, as
// people quote them; its description names only the right: "workflows: Update GitHub Action workflow files".
func (h *Host) noWorkflows() string {
	if h.hooks == "" {
		h.hooks = filepath.Join(h.Git, ".hooks")
		const update = `#!/bin/sh
# update <branch> <what it was> <what it is to be>
case "$2" in *[!0]*) was="$2" ;; *) was=$(git hash-object -t tree /dev/null) ;; esac
case "$3" in *[!0]*) ;; *) exit 0 ;; esac
file=$(git diff --name-only "$was" "$3" -- .github/workflows | head -1)
[ -z "$file" ] && exit 0
echo "refusing to allow a GitHub App to create or update workflow '$file' without 'workflows' permission" >&2
exit 1
`
		if err := os.MkdirAll(h.hooks, 0o755); err != nil {
			panic(err)
		}
		if err := os.WriteFile(filepath.Join(h.hooks, "update"), []byte(update), 0o755); err != nil {
			panic(err)
		}
	}
	return h.hooks
}
