// Package githubapp speaks with a GitHub as a GitHub App that belongs to a person or to their
// organization (docs/adr/0053): it makes the App with the manifest flow, looks which repositories
// it reaches, and gets logins for one of them, which end after an hour. It keeps nothing but what
// GitHub has said about its time and its limits.
//
//	https://docs.github.com/en/apps/sharing-github-apps/registering-a-github-app-from-a-manifest
//	https://docs.github.com/en/rest/apps/apps
package githubapp

import (
	"bytes"
	"cmp"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
)

// Rights are GitHub's names for what somebody may do, with read or write.
type Rights map[string]string

// Agenitys is what Agenity itself does at a repository, and so all that an App is made with. It
// has nothing to administer: so whoever administers a repository can install the App alone.
func Agenitys() Rights {
	return Rights{"metadata": "read", "contents": "write", "pull_requests": "write", "issues": "write", "statuses": "write",
		"checks": "read", "actions": "read", "workflows": "write"}
}

// Agents is what an agent gets of it. The state at a commit is Agenity's word alone. Who writes a
// workflow can read the secrets of the repository, so that is only where the person allows it.
func Agents(workflows bool) Rights {
	r := Agenitys()
	r["statuses"] = "read"
	if !workflows {
		delete(r, "workflows")
	}
	return r
}

var level = map[string]int{"read": 1, "write": 2, "admin": 3}

// Lacks are the names of those rights in want that r has not, or only to read.
func (r Rights) Lacks(want Rights) (names []string) {
	for name, how := range want {
		if level[r[name]] < level[how] {
			names = append(names, name)
		}
	}
	return names
}

// Within are those of r that have too, each no higher than there.
func (r Rights) Within(have Rights) Rights {
	both := Rights{}
	for name, how := range r {
		if level[have[name]] < level[how] {
			how = have[name]
		}
		if how != "" {
			both[name] = how
		}
	}
	return both
}

// App is a GitHub App of the person or of their organization.
type App struct {
	Server       string // https://github.com
	ID           int64
	Slug         string // its name in addresses, and as the author of what it writes
	Page         string // where it is installed from
	Owner        string // the account that it belongs to
	OwnerID      int64
	Organization bool   // that account is one of an organization
	Key          string // the private key; it goes into no text and no answer
}

// Why says what stands in the way.
type Why string

const (
	Gone       Why = "gone"       // GitHub does not know the App any more, or not its key
	Away       Why = "away"       // the App is not installed there
	Suspended  Why = "suspended"  // somebody has switched the installation off
	NotReached Why = "repository" // the repository is not among those that the App may see
	Waits      Why = "waits"      // it has fewer rights than it is asked for
	Limit      Why = "limit"      // GitHub answers no more questions until a time
	Silent     Why = "silent"     // no answer
	Clock      Why = "clock"      // the clock of this computer is so wrong that no certificate holds
	Strange    Why = "strange"    // an answer that Agenity does not know
)

// Trouble is what GitHub refuses, or that it says nothing.
type Trouble struct {
	Why   Why
	Until time.Time // for Limit
	Err   error     // for the log; no key, no token and no code is in it
}

func (t *Trouble) Error() string { return string(t.Why) + ": " + t.Err.Error() }
func (t *Trouble) Unwrap() error { return t.Err }

// WhyNot finds the trouble in an error, "" when it is none.
func WhyNot(err error) Why {
	var t *Trouble
	if errors.As(err, &t) {
		return t.Why
	}
	return ""
}

// Server is the address of a GitHub out of what a person typed, "" for github.com. The private key
// comes over it, so it has to be https; only a program on this computer may do without.
func Server(typed string) (string, error) {
	if typed = strings.TrimSpace(typed); typed == "" {
		return "https://github.com", nil
	}
	if !strings.Contains(typed, "://") {
		typed = "https://" + typed
	}
	at := discovery.Home(discovery.KindGitHub, typed)
	u, err := url.Parse(at)
	if at == "" || err != nil || u.Hostname() == "" {
		return "", errors.New("This is not the address of a server. It begins with https://, for example https://github.example.com.")
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme != "https" && u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return "", errors.New("This server has to be reached over https://, because GitHub sends a key over it.")
	}
	return at, nil
}

func (a App) api() string { return discovery.API(discovery.KindGitHub, a.Server) }

var isAccount = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$`)

// Form is what the browser of the person posts to GitHub to make an App: where to, and the text of
// the field "manifest". organization is "" for the person themselves. back is where GitHub sends the
// browser with the code, seen where it goes after each choice of repositories.
func Form(server, organization, back, seen string) (action, manifest string, err error) {
	action = server + "/settings/apps/new"
	if organization != "" {
		if !isAccount.MatchString(organization) || len(organization) > 39 {
			return "", "", errors.New("This is not the name of an organization. It is the one in its address, for example acme in github.com/acme.")
		}
		action = server + "/organizations/" + organization + "/settings/apps/new"
	}
	// A name is there once in all of GitHub and has 34 characters at most.
	name := "agenity"
	if organization != "" {
		name += "-" + strings.TrimRight(organization[:min(len(organization), 34-len(name)-7)], "-")
	}
	name += "-" + strings.ToLower(rand.Text()[:5])
	text, err := json.Marshal(map[string]any{
		"name":                name,
		"url":                 "https://github.com/agenity-org/agenity",
		"description":         "Agenity gives each agent a login for one repository with it, for an hour at most.",
		"redirect_url":        back,
		"setup_url":           seen,
		"setup_on_update":     true,
		"public":              false, // so nobody else can install it
		"default_permissions": Agenitys(),
	})
	return action, string(text), err
}

var isSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Make changes the code that came back with the browser into the App. A code is good once.
func Make(ctx context.Context, server, code string) (App, error) {
	a := App{Server: server}
	var made struct {
		ID    int64  `json:"id"`
		Slug  string `json:"slug"`
		Page  string `json:"html_url"`
		Key   string `json:"pem"`
		Owner struct {
			ID    int64  `json:"id"`
			Login string `json:"login"`
			Type  string `json:"type"`
		} `json:"owner"`
	}
	if err := a.send(ctx, http.MethodPost, "/app-manifests/"+url.PathEscape(code)+"/conversions", "", nil, &made); err != nil {
		return a, err
	}
	a.ID, a.Slug, a.Key, a.Owner, a.OwnerID, a.Organization = made.ID, made.Slug, made.Key, made.Owner.Login, made.Owner.ID, made.Owner.Type == "Organization"
	if _, err := a.key(); err != nil || a.ID == 0 || !isSlug.MatchString(a.Slug) || !isAccount.MatchString(a.Owner) {
		return a, &Trouble{Why: Strange, Err: fmt.Errorf("%w: it names no App with a key", discovery.ErrNoAnswer)}
	}
	// A company's own server has its Apps at another path. Nobody is led to another server.
	if a.Page = made.Page; discovery.Home(discovery.KindGitHub, a.Page) != server {
		a.Page = server + "/apps/" + a.Slug
	}
	return a, nil
}

// Install is the page of GitHub on which a person installs the App and chooses the repositories.
func (a App) Install() string { return a.Page + "/installations/new" }

// Settings is the page of GitHub with the App itself: its rights, its keys, and the way to delete it.
func (a App) Settings() string {
	if a.Organization {
		return a.Server + "/organizations/" + a.Owner + "/settings/apps/" + a.Slug
	}
	return a.Server + "/settings/apps/" + a.Slug
}

// Repository is one that the App may see.
type Repository struct {
	ID      int64     `json:"id"`
	Name    string    `json:"name"`
	Path    string    `json:"full_name"` // owner/name
	Address string    `json:"clone_url"`
	Branch  string    `json:"default_branch"`
	Private bool      `json:"private"`
	Updated time.Time `json:"updated_at"`
}

// Installation is an account of GitHub that has the App.
type Installation struct {
	ID           int64        `json:"id"`
	Account      string       `json:"account"`
	All          bool         `json:"all,omitzero"` // all its repositories, also those to come
	Page         string       `json:"page"`         // where the person changes that
	Rights       Rights       `json:"rights"`
	Suspended    bool         `json:"suspended,omitzero"`
	Repositories []Repository `json:"repositories"`
}

// Seen is what GitHub says about an App.
type Seen struct {
	Rights        Rights // that the App asks for
	Installations []Installation
}

const aPage = 100 // entries at once; GitHub gives no more

// Look asks GitHub what there is of the App now.
func (a App) Look(ctx context.Context) (seen Seen, err error) {
	var is struct {
		Rights Rights `json:"permissions"`
	}
	if err := a.ask(ctx, http.MethodGet, "/app", nil, &is); err != nil {
		return seen, err
	}
	seen.Rights = is.Rights
	for page := 1; ; page++ {
		var some []struct {
			ID      int64  `json:"id"`
			Page    string `json:"html_url"`
			Which   string `json:"repository_selection"`
			Rights  Rights `json:"permissions"`
			Account struct {
				Login string `json:"login"`
			} `json:"account"`
			Suspended *time.Time `json:"suspended_at"`
		}
		if err := a.ask(ctx, http.MethodGet, fmt.Sprintf("/app/installations?per_page=%d&page=%d", aPage, page), nil, &some); err != nil {
			return seen, err
		}
		for _, s := range some {
			one := Installation{ID: s.ID, Account: s.Account.Login, All: s.Which == "all", Page: s.Page, Rights: s.Rights, Suspended: s.Suspended != nil}
			if discovery.Home(discovery.KindGitHub, one.Page) != a.Server {
				one.Page = a.Install()
			}
			if !one.Suspended {
				if one.Repositories, err = a.repositories(ctx, one.ID); err != nil {
					return seen, err
				}
			}
			seen.Installations = append(seen.Installations, one)
		}
		if len(some) < aPage {
			return seen, nil
		}
	}
}

func (a App) repositories(ctx context.Context, installation int64) (all []Repository, err error) {
	list, err := a.token(ctx, installation, map[string]any{"permissions": Rights{"metadata": "read"}})
	if err != nil {
		return nil, err
	}
	defer a.End(context.WithoutCancel(ctx), list.Token)
	for page := 1; ; page++ {
		var some struct {
			Repositories []Repository `json:"repositories"`
		}
		at := fmt.Sprintf("/installation/repositories?per_page=%d&page=%d", aPage, page)
		if err := a.sendAs(ctx, installation, http.MethodGet, at, list.Token, nil, &some); err != nil {
			return nil, err
		}
		all = append(all, some.Repositories...)
		if len(some.Repositories) < aPage {
			return all, nil
		}
	}
}

// Login is for one repository, until its end.
type Login struct {
	Token string
	Ends  time.Time // by the clock of this computer
}

// User is the name that git sends with such a token.
const User = "x-access-token"

type given struct {
	Login
	Which        string       `json:"repository_selection"`
	Repositories []Repository `json:"repositories"`
	Rights       Rights       `json:"permissions"`
}

// Login gets one for a single repository with these rights and no others. An answer that is for
// anything else is given to nobody.
func (a App) Login(ctx context.Context, installation, repository int64, rights Rights) (Login, error) {
	got, err := a.token(ctx, installation, map[string]any{"repository_ids": []int64{repository}, "permissions": rights})
	if err != nil {
		return Login{}, err
	}
	if len(got.Repositories) != 1 || got.Repositories[0].ID != repository || got.Which == "all" || len(rights.Lacks(got.Rights)) > 0 {
		a.End(context.WithoutCancel(ctx), got.Token)
		return Login{}, &Trouble{Why: Strange, Err: errors.New("GitHub gave a login for something else than was asked for")}
	}
	return got.Login, nil
}

func (a App) token(ctx context.Context, installation int64, body map[string]any) (got given, err error) {
	began := time.Now()
	var said struct {
		Token string    `json:"token"`
		Ends  time.Time `json:"expires_at"`
		given
	}
	err = a.ask(ctx, http.MethodPost, "/app/installations/"+strconv.FormatInt(installation, 10)+"/access_tokens", body, &said)
	var t *Trouble
	if errors.As(err, &t) { // the App is known: this is about the installation
		var no *refused
		switch {
		case !errors.As(err, &no):
		case no.status == http.StatusNotFound:
			t.Why = Away
		case no.status == http.StatusForbidden && t.Why != Limit:
			t.Why = Suspended
		case no.status == http.StatusUnprocessableEntity && strings.Contains(strings.ToLower(no.said), "permission"):
			t.Why = Waits
		case no.status == http.StatusUnprocessableEntity:
			t.Why = NotReached
		}
		return got, err
	}
	if err != nil {
		return got, err
	}
	if said.Token == "" {
		return got, &Trouble{Why: Strange, Err: fmt.Errorf("%w: it has no token", discovery.ErrNoAnswer)}
	}
	got = said.given
	got.Token, got.Ends = said.Token, said.Ends.Add(-a.Off())
	if most := began.Add(time.Hour); got.Ends.After(most) || said.Ends.IsZero() {
		got.Ends = most
	}
	return got, nil
}

// End makes a token worthless before its time. When GitHub does not answer it ends by itself.
func (a App) End(ctx context.Context, token string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_ = a.send(ctx, http.MethodDelete, "/installation/token", token, nil, nil)
}

// What GitHubs say about their time and their limits, for all that ask here.
var (
	saidMu sync.Mutex
	clocks = map[string]time.Duration{} // by server: how far it is before the clock of this computer
	limits = map[string]time.Time{}     // by who asks: until then nothing is asked
)

// Off is how far GitHub's clock is before that of this computer. Below half a minute it is nothing.
func (a App) Off() time.Duration {
	saidMu.Lock()
	defer saidMu.Unlock()
	return clocks[a.Server]
}

func (a App) hears(h http.Header, at time.Time) {
	said, err := http.ParseTime(h.Get("Date"))
	if err != nil {
		return
	}
	off := said.Sub(at).Round(time.Second)
	if off.Abs() < 30*time.Second {
		off = 0
	}
	saidMu.Lock()
	defer saidMu.Unlock()
	clocks[a.Server] = off
}

func (a App) key() (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(a.Key))
	if block == nil {
		return nil, errors.New("the key of the App cannot be read")
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if one, is := k.(*rsa.PrivateKey); err == nil && is {
		return one, nil
	}
	return nil, errors.New("the key of the App cannot be read")
}

// signed is how the App shows who it is, for nine minutes.
// https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-json-web-token-jwt-for-a-github-app
func (a App) signed(now time.Time) (string, error) {
	key, err := a.key()
	if err != nil {
		return "", &Trouble{Why: Gone, Err: err}
	}
	claims, err := json.Marshal(map[string]any{"iat": now.Add(-time.Minute).Unix(), "exp": now.Add(9 * time.Minute).Unix(), "iss": strconv.FormatInt(a.ID, 10)})
	if err != nil {
		return "", err
	}
	text := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + base64.RawURLEncoding.EncodeToString(claims)
	sum := sha256.Sum256([]byte(text))
	sign, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return text + "." + base64.RawURLEncoding.EncodeToString(sign), nil
}

// ask is a question of the App itself. A signature that GitHub finds too old or too new is made
// once more with the time that it has just said.
func (a App) ask(ctx context.Context, method, path string, body, out any) error {
	for again := false; ; again = true {
		off := a.Off()
		word, err := a.signed(time.Now().Add(off))
		if err != nil {
			return err
		}
		err = a.sendAs(ctx, 0, method, path, word, body, out)
		var no *refused
		if errors.As(err, &no) && no.status == http.StatusUnauthorized && !again && a.Off() != off {
			continue
		}
		var t *Trouble
		if errors.As(err, &t) && no != nil && (no.status == http.StatusUnauthorized || no.status == http.StatusNotFound) {
			t.Why = Gone
		}
		return err
	}
}

func (a App) send(ctx context.Context, method, path, word string, body, out any) error {
	return a.sendAs(ctx, -1, method, path, word, body, out)
}

// refused is an answer of GitHub that says no.
type refused struct {
	status int
	path   string
	said   string
}

// Ended says whether GitHub does not take a login any more, although its time is not over. When GitHub says nothing, it is
// not ended. The question counts against no limit: https://docs.github.com/en/rest/rate-limit/rate-limit
func (a App) Ended(ctx context.Context, token string) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var no *refused
	return errors.As(a.sendAs(ctx, -2, http.MethodGet, "/rate_limit", token, nil, nil), &no) && no.status == http.StatusUnauthorized
}

func (r *refused) Error() string { return fmt.Sprintf("github %d on %s: %s", r.status, r.path, r.said) }

// inPath are the parts of a path that nobody may read in a log.
var inPath = regexp.MustCompile(`(/app-manifests/)[^/]+`)

// sendAs sends one request. of is the installation that asks, 0 for the App itself: each has a limit
// of its own at GitHub.
func (a App) sendAs(ctx context.Context, of int64, method, path, word string, body, out any) error {
	who := fmt.Sprintf("%s#%d#%d", a.Server, a.ID, of)
	saidMu.Lock()
	until := limits[who]
	saidMu.Unlock()
	if time.Now().Before(until) {
		return &Trouble{Why: Limit, Until: until, Err: errors.New("GitHub has said that it answers no more questions until then")}
	}
	var send io.Reader
	if body != nil {
		text, err := json.Marshal(body)
		if err != nil {
			return err
		}
		send = bytes.NewReader(text)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.api()+path, send)
	if err != nil {
		return &Trouble{Why: Strange, Err: errors.New("the address of the server cannot be read")}
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if word != "" {
		req.Header.Set("Authorization", "Bearer "+word)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	shown := inPath.ReplaceAllString(req.URL.Path, "$1…")
	resp, err := discovery.NewClient().Do(req)
	if err != nil {
		var u *url.Error // it has the whole address in it
		if errors.As(err, &u) {
			err = u.Err
		}
		why := Silent
		var bad x509.CertificateInvalidError
		if errors.As(err, &bad) && bad.Reason == x509.Expired {
			why = Clock
		}
		return &Trouble{Why: why, Err: fmt.Errorf("%s %s: %w", method, shown, err)}
	}
	defer resp.Body.Close()
	now := time.Now()
	a.hears(resp.Header, now)
	if resp.StatusCode/100 == 2 {
		if out == nil {
			return nil
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out); err != nil {
			return &Trouble{Why: Strange, Err: fmt.Errorf("%w on %s", discovery.ErrNoAnswer, shown)}
		}
		return nil
	}
	said, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	text := strings.TrimSpace(string(said))
	if shown != req.URL.Path { // whoever answers can write the hidden part in any form: the status has to be enough
		text = "(what it said is not written down, because the code may be in it)"
	}
	if word != "" {
		text = strings.ReplaceAll(text, word, "…")
	}
	no := &Trouble{Why: Strange, Err: &refused{resp.StatusCode, shown, text}}
	switch {
	case resp.StatusCode >= 500:
		no.Why = Silent
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		if until := waits(resp.Header, now, a.Off()); resp.StatusCode == http.StatusTooManyRequests || !until.IsZero() || strings.Contains(strings.ToLower(text), "rate limit") {
			no.Why, no.Until = Limit, until
			if until.IsZero() {
				no.Until = now.Add(time.Minute) // as GitHub asks for when it says nothing else
			}
			saidMu.Lock()
			limits[who] = no.Until
			saidMu.Unlock()
		}
	}
	return no
}

// waits is until when GitHub wants to hear nothing more, by the clock of this computer.
func waits(h http.Header, now time.Time, off time.Duration) (until time.Time) {
	if n, err := strconv.Atoi(h.Get("Retry-After")); err == nil && n > 0 {
		until = now.Add(time.Duration(n) * time.Second)
	} else if n, err := strconv.ParseInt(cmp.Or(h.Get("X-RateLimit-Reset"), "0"), 10, 64); err == nil && n > 0 && h.Get("X-RateLimit-Remaining") == "0" {
		until = time.Unix(n, 0).Add(-off)
	}
	if until.IsZero() {
		return until
	}
	// Whatever it says, after an hour Agenity asks again.
	if most := now.Add(time.Hour + time.Minute); until.After(most) {
		return most
	}
	if until.Before(now) {
		return now.Add(time.Second)
	}
	return until
}
