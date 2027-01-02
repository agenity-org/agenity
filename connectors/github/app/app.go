// Package app speaks with a GitHub as a GitHub App that belongs to a person or to their
// organization (docs/adr/0053): it makes the App with the manifest flow, looks which repositories
// it reaches, and gets logins for one of them, which end after an hour. It keeps nothing but what
// GitHub has said about its time and its limits.
//
//	https://docs.github.com/en/apps/sharing-github-apps/registering-a-github-app-from-a-manifest
//	https://docs.github.com/en/rest/apps/apps
package app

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
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/forge/gitapp"
)

// Service is what a GitHub does with Apps.
type Service struct{}

type (
	Rights       = gitapp.Rights
	Trouble      = gitapp.Trouble
	Installation = gitapp.Installation
	Repository   = gitapp.Repository
	Login        = gitapp.Login
)

// one is an App of the person or of their organization.
type one gitapp.App

func (Service) Install(a gitapp.App) string                                 { return one(a).install() }
func (Service) Settings(a gitapp.App) string                                { return one(a).settings() }
func (Service) Permissions(a gitapp.App) string                             { return one(a).settings() + "/permissions" }
func (Service) Off(a gitapp.App) time.Duration                              { return one(a).off() }
func (Service) New(a gitapp.App) string                                     { return a.Server + "/new?owner=" + a.Owner }
func (Service) Rules(page string) string                                    { return page + "/settings/rules" }
func (Service) Tokens(a gitapp.App) string                                  { return a.Server + "/settings/tokens" }
func (Service) Look(ctx context.Context, a gitapp.App) (gitapp.Seen, error) { return one(a).look(ctx) }

// NoRules is so at github.com. A server of a company has them for all.
func (Service) NoRules(a gitapp.App) string {
	if a.Server != "https://github.com" {
		return ""
	}
	return "On its free plan GitHub has no such rules for a private repository."
}

func (Service) Login(ctx context.Context, a gitapp.App, installation, repository int64, rights Rights) (Login, error) {
	return one(a).login(ctx, installation, repository, rights)
}
func (Service) End(ctx context.Context, a gitapp.App, token string) { one(a).end(ctx, token) }
func (Service) Ended(ctx context.Context, a gitapp.App, token string) bool {
	return one(a).ended(ctx, token)
}

// Agenitys is what Agenity itself does at a repository, and so all that an App is made with. It
// has nothing to administer: so whoever administers a repository can install the App alone.
func (Service) Agenitys() Rights {
	return Rights{"metadata": "read", "contents": "write", "pull_requests": "write", "issues": "write", "statuses": "write",
		"checks": "read", "actions": "read", "workflows": "write"}
}

// Agents is what an agent gets of it. The state at a commit is Agenity's word alone. Who writes a
// workflow can read the secrets of the repository, so that is only where the person allows it.
func (s Service) Agents(workflows bool) Rights {
	r := s.Agenitys()
	r["statuses"] = "read"
	if !workflows {
		delete(r, "workflows")
	}
	return r
}

// Kind is the Git service that has Apps.
const Kind forge.Kind = "github"

// Server is the address of a GitHub out of what a person typed, "" for github.com. The private key
// comes over it, so it has to be https; only a program on this computer may do without.
func (Service) Server(typed string) (string, error) {
	if typed = strings.TrimSpace(typed); typed == "" {
		return "https://github.com", nil
	}
	if !strings.Contains(typed, "://") {
		typed = "https://" + typed
	}
	at := discovery.Home(Kind, typed)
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

func (a one) api() string { return discovery.API(Kind, a.Server) }

var isAccount = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$`)

// Form is what the browser of the person posts to GitHub to make an App: where to, and the text of
// the field "manifest". organization is "" for the person themselves. back is where GitHub sends the
// browser with the code, seen where it goes after each choice of repositories.
func (s Service) Form(server, organization, back, seen string) (action, manifest string, err error) {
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
		"default_permissions": s.Agenitys(),
	})
	return action, string(text), err
}

var isSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Make changes the code that came back with the browser into the App. A code is good once.
func (Service) Make(ctx context.Context, server, code string) (gitapp.App, error) {
	a := one{Kind: Kind, Server: server}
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
		return gitapp.App(a), err
	}
	a.ID, a.Slug, a.Key, a.Owner, a.OwnerID, a.Organization = made.ID, made.Slug, made.Key, made.Owner.Login, made.Owner.ID, made.Owner.Type == "Organization"
	if _, err := a.key(); err != nil || a.ID == 0 || !isSlug.MatchString(a.Slug) || !isAccount.MatchString(a.Owner) {
		return gitapp.App(a), &Trouble{Why: gitapp.Strange, Err: fmt.Errorf("%w: it names no App with a key", discovery.ErrNoAnswer)}
	}
	// A company's own server has its Apps at another path. Nobody is led to another server.
	if a.Page = made.Page; discovery.Home(Kind, a.Page) != server {
		a.Page = server + "/apps/" + a.Slug
	}
	return gitapp.App(a), nil
}

// install is the page of GitHub on which a person installs the App and chooses the repositories.
func (a one) install() string { return a.Page + "/installations/new" }

// settings is the page of GitHub with the App itself: its rights, its keys, and the way to delete it.
func (a one) settings() string {
	if a.Organization {
		return a.Server + "/organizations/" + a.Owner + "/settings/apps/" + a.Slug
	}
	return a.Server + "/settings/apps/" + a.Slug
}

const aPage = 100 // entries at once; GitHub gives no more

// look asks GitHub what there is of the App now.
func (a one) look(ctx context.Context) (seen gitapp.Seen, err error) {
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
			if discovery.Home(Kind, one.Page) != a.Server {
				one.Page = a.install()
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

func (a one) repositories(ctx context.Context, installation int64) (all []Repository, err error) {
	list, err := a.token(ctx, installation, map[string]any{"permissions": Rights{"metadata": "read"}})
	if err != nil {
		return nil, err
	}
	defer a.end(context.WithoutCancel(ctx), list.Token)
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

// User is the name that git sends with such a token.
func (Service) User() string { return "x-access-token" }

// Commits is the address that GitHub gives to people who publish none.
func (Service) Commits(a gitapp.App) string {
	host := strings.TrimPrefix(a.Server, "https://")
	host, _, _ = strings.Cut(strings.TrimPrefix(host, "http://"), ":")
	return fmt.Sprintf("%d+%s@users.noreply.%s", a.OwnerID, a.Owner, host)
}

type given struct {
	Login
	Which        string       `json:"repository_selection"`
	Repositories []Repository `json:"repositories"`
	Rights       Rights       `json:"permissions"`
}

// login gets one for a single repository with these rights and no others. An answer that is for
// anything else is given to nobody.
func (a one) login(ctx context.Context, installation, repository int64, rights Rights) (Login, error) {
	got, err := a.token(ctx, installation, map[string]any{"repository_ids": []int64{repository}, "permissions": rights})
	if err != nil {
		return Login{}, err
	}
	if len(got.Repositories) != 1 || got.Repositories[0].ID != repository || got.Which == "all" || len(rights.Lacks(got.Rights)) > 0 {
		a.end(context.WithoutCancel(ctx), got.Token)
		return Login{}, &Trouble{Why: gitapp.Strange, Err: errors.New("GitHub gave a login for something else than was asked for")}
	}
	return got.Login, nil
}

func (a one) token(ctx context.Context, installation int64, body map[string]any) (got given, err error) {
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
			t.Why = gitapp.Away
		case no.status == http.StatusForbidden && t.Why != gitapp.Limit:
			t.Why = gitapp.Suspended
		case no.status == http.StatusUnprocessableEntity && strings.Contains(strings.ToLower(no.said), "permission"):
			t.Why = gitapp.Waits
		case no.status == http.StatusUnprocessableEntity:
			t.Why = gitapp.NotReached
		}
		return got, err
	}
	if err != nil {
		return got, err
	}
	if said.Token == "" {
		return got, &Trouble{Why: gitapp.Strange, Err: fmt.Errorf("%w: it has no token", discovery.ErrNoAnswer)}
	}
	got = said.given
	got.Token, got.Ends = said.Token, said.Ends.Add(-a.off())
	if most := began.Add(time.Hour); got.Ends.After(most) || said.Ends.IsZero() {
		got.Ends = most
	}
	return got, nil
}

// end makes a token worthless before its time. When GitHub does not answer it ends by itself.
func (a one) end(ctx context.Context, token string) {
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

// off is how far GitHub's clock is before that of this computer. Below half a minute it is nothing.
func (a one) off() time.Duration {
	saidMu.Lock()
	defer saidMu.Unlock()
	return clocks[a.Server]
}

func (a one) hears(h http.Header, at time.Time) {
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

func (a one) key() (*rsa.PrivateKey, error) {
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
func (a one) signed(now time.Time) (string, error) {
	key, err := a.key()
	if err != nil {
		return "", &Trouble{Why: gitapp.Gone, Err: err}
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
func (a one) ask(ctx context.Context, method, path string, body, out any) error {
	for again := false; ; again = true {
		ahead := a.off()
		word, err := a.signed(time.Now().Add(ahead))
		if err != nil {
			return err
		}
		err = a.sendAs(ctx, 0, method, path, word, body, out)
		var no *refused
		if errors.As(err, &no) && no.status == http.StatusUnauthorized && !again && a.off() != ahead {
			continue
		}
		var t *Trouble
		if errors.As(err, &t) && no != nil && (no.status == http.StatusUnauthorized || no.status == http.StatusNotFound) {
			t.Why = gitapp.Gone
		}
		return err
	}
}

func (a one) send(ctx context.Context, method, path, word string, body, out any) error {
	return a.sendAs(ctx, -1, method, path, word, body, out)
}

// refused is an answer of GitHub that says no.
type refused struct {
	status int
	path   string
	said   string
}

// ended says whether GitHub does not take a login any more, although its time is not over. When GitHub says nothing, it is
// not ended. The question counts against no limit: https://docs.github.com/en/rest/rate-limit/rate-limit
func (a one) ended(ctx context.Context, token string) bool {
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
func (a one) sendAs(ctx context.Context, of int64, method, path, word string, body, out any) error {
	who := fmt.Sprintf("%s#%d#%d", a.Server, a.ID, of)
	saidMu.Lock()
	until := limits[who]
	saidMu.Unlock()
	if time.Now().Before(until) {
		return &Trouble{Why: gitapp.Limit, Until: until, Err: errors.New("GitHub has said that it answers no more questions until then")}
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
		return &Trouble{Why: gitapp.Strange, Err: errors.New("the address of the server cannot be read")}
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
		why := gitapp.Silent
		var bad x509.CertificateInvalidError
		if errors.As(err, &bad) && bad.Reason == x509.Expired {
			why = gitapp.Clock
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
			return &Trouble{Why: gitapp.Strange, Err: fmt.Errorf("%w on %s", discovery.ErrNoAnswer, shown)}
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
	no := &Trouble{Why: gitapp.Strange, Err: &refused{resp.StatusCode, shown, text}}
	switch {
	case resp.StatusCode >= 500:
		no.Why = gitapp.Silent
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		if until := waits(resp.Header, now, a.off()); resp.StatusCode == http.StatusTooManyRequests || !until.IsZero() || strings.Contains(strings.ToLower(text), "rate limit") {
			no.Why, no.Until = gitapp.Limit, until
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
