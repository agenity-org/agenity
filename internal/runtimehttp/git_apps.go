package runtimehttp

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/githubapp"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// A person connects GitHub without a key (docs/adr/0053). The page asks here what to send
// (beginGitApp), the browser posts it to GitHub, the person says "Create" there, and GitHub sends the
// browser to gitAppMade with a code. Agenity changes it into an App of that account and leads on to
// where the person chooses the repositories; from there GitHub sends the browser to gitAppSeen.
//
// The browser alone carries it, so this works where GitHub cannot reach Agenity. The addresses to come
// back to begin with the one in the browser: it says it itself in Origin, and ownPageOnly has looked
// whether that is Agenity's own.

const (
	gitAppMade = "/api/v1/git-apps/made"
	gitAppSeen = "/api/v1/git-apps/seen"
)

// gitAppLasts is how long GitHub keeps the code, and so how long a person can take.
const gitAppLasts = time.Hour

func gitAppCookie(r *http.Request, value string, seconds int) *http.Cookie {
	c := &http.Cookie{Name: "agenity-github", Value: value, Path: "/api/v1/git-apps", MaxAge: seconds, HttpOnly: true, SameSite: http.SameSiteLaxMode}
	c.Secure = strings.HasPrefix(r.Header.Get("Origin"), "https:")
	return c
}

// beginGitApp answers with what the browser posts to GitHub, and where to.
func (s *Server) beginGitApp(w http.ResponseWriter, r *http.Request) {
	refuse := func(status int, words string) { writeJSON(w, status, map[string]any{"error": words}) }
	var req struct{ Server, Organization, From string }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		refuse(http.StatusBadRequest, err.Error())
		return
	}
	here, err := PublicAddress(r.Header.Get("Origin"))
	if err != nil || here == "" {
		refuse(http.StatusUnprocessableEntity, "Only a browser can connect GitHub so, because GitHub sends it back to Agenity.")
		return
	}
	server, err := githubapp.Server(req.Server)
	if err != nil {
		refuse(http.StatusUnprocessableEntity, err.Error())
		return
	}
	state, person := rand.Text(), s.me(r.Context())
	action, manifest, err := githubapp.Form(server, strings.TrimPrefix(strings.TrimSpace(req.Organization), "@"), here+gitAppMade, here+gitAppSeen)
	if err != nil {
		refuse(http.StatusUnprocessableEntity, err.Error())
		return
	}
	// A second window is a second beginning of the same browser: the first one is not to lose its own. A value of the
	// cookie that Agenity does not know is not taken over.
	browser := rand.Text()
	if c, err := r.Cookie("agenity-github"); err == nil {
		if before, _ := runtime.GitAppsBegun(s.rt.StateDir(), c.Value); len(before) > 0 {
			browser = c.Value
		}
	}
	// It is on the disk before the person leaves: at GitHub the App is made with one click.
	if err := runtime.BeginGitApp(s.rt.StateDir(), browser, state, runtime.GitAppBegun{Server: server, From: req.From, Person: person, Ends: time.Now().Add(gitAppLasts)}); err != nil {
		fmt.Fprintf(os.Stderr, "runtimehttp: the GitHub App: %v\n", err)
		refuse(http.StatusInternalServerError, trouble.NotKept(err))
		return
	}
	http.SetCookie(w, gitAppCookie(r, browser, int(gitAppLasts.Seconds())))
	writeJSON(w, http.StatusOK, map[string]any{"action": action + "?state=" + url.QueryEscape(state), "manifest": manifest})
}

// appBegun is what the browser of a request began: the one that GitHub names with state, and without a state the newest one
// that can go on.
func (s *Server) appBegun(r *http.Request, state string) (one runtime.GitAppBegun, is bool) {
	cookie, err := r.Cookie("agenity-github")
	if err != nil {
		return one, false
	}
	all, err := runtime.GitAppsBegun(s.rt.StateDir(), cookie.Value)
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtimehttp: the GitHub App: %v\n", err)
	}
	for _, b := range slices.Backward(all) {
		if b.Knows(state) || state == "" && (b.Code != "" || b.ID != "") {
			return b, true
		}
	}
	return one, false
}

// errNotTheirs is why no App is made: who began was taken out, or somebody else is signed in to the browser now.
var errNotTheirs = errors.New("somebody else has begun this, or they are not here any more")

// theirs says whether the browser of a request still speaks for the person who began there. Coming from GitHub it often shows
// no sign-in at all, and then the cookie is what it has.
func (s *Server) theirs(r *http.Request, began string) bool {
	if s.People == nil {
		return true
	}
	if !s.People.IsHere(began) {
		return false
	}
	v, err := s.comes(r)
	if err != nil {
		return !errors.Is(err, people.ErrOut)
	}
	now := time.Time{}
	return s.People.WhoIs(v.Person, now) == s.People.WhoIs(began, now)
}

// madeGitApp is where GitHub sends the browser with the code. Whatever comes, the browser goes on: to
// GitHub, where the person chooses the repositories, or to the page, at an address that says in one word
// how it was. Without a code it is "Try again" on the page, with the code that is still good.
func (s *Server) madeGitApp(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	q := r.URL.Query()
	code, state := q.Get("code"), q.Get("state")
	one, is := s.appBegun(r, state)
	if !is || code != "" && state == "" {
		s.backToAccounts(w, r, one.From, "again")
		return
	}
	// One browser comes twice when a person presses a key again: only one of them uses the code.
	id, err, _ := s.makingApps.Do(one.State, func() (any, error) { return s.makeGitApp(r, one, code) })
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtimehttp: the GitHub App: %v\n", err)
		how := "failed"
		switch {
		case errors.Is(err, errNotTheirs):
			how = "other"
		case stillGood(err):
			how = "silent"
		case githubapp.WhyNot(err) == githubapp.Strange: // it does not know the code any more
			how = "again"
		}
		s.backToAccounts(w, r, one.From, how)
		return
	}
	apps, err := runtime.GitApps(s.rt.StateDir())
	i := slices.IndexFunc(apps, func(a runtime.AppSeen) bool { return a.ID == id })
	if err != nil || i < 0 {
		s.backToAccounts(w, r, one.From, "github")
		return
	}
	http.Redirect(w, r, apps[i].Choose, http.StatusSeeOther)
}

// makeGitApp changes the code into the App of who began. It is the only one that does so for this beginning now.
func (s *Server) makeGitApp(r *http.Request, one runtime.GitAppBegun, code string) (id string, err error) {
	all, err := runtime.GitAppsBegun(s.rt.StateDir(), cookieOf(r))
	i := slices.IndexFunc(all, func(b runtime.GitAppBegun) bool { return b.State == one.State })
	if err != nil || i < 0 {
		return "", cmp.Or(err, errNotTheirs)
	}
	if one = all[i]; one.ID != "" {
		return one.ID, nil
	}
	one.Code = cmp.Or(code, one.Code)
	keep := func() {
		if err := one.Keep(s.rt.StateDir()); err != nil {
			fmt.Fprintf(os.Stderr, "runtimehttp: how far the GitHub App is: %v\n", err)
		}
	}
	if !s.theirs(r, one.Person) {
		keep() // it is there when the person signs in again
		return "", errNotTheirs
	}
	// GitHub gives the key once, so it is kept also when the browser goes away now.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
	defer cancel()
	one.ID, err = runtime.ConnectGitApp(ctx, s.rt.StateDir(), one.Server, one.Code, func(id string) error {
		if s.People == nil {
			return nil
		}
		if !s.People.IsHere(one.Person) { // taken out in this second
			return errNotTheirs
		}
		return s.People.Own(people.GitAccount, id, one.Person)
	})
	// The code is good for a second try when GitHub did not hear it, or nothing was asked yet.
	if err == nil || !stillGood(err) {
		one.Code = ""
	}
	keep()
	if err == nil {
		s.rt.RecordEvent(runtime.Event{Kind: "git_provider_registered", Actor: "operator", Person: one.Person, Body: fmt.Sprintf("connected GitHub with the App %q", one.ID)})
	}
	return one.ID, err
}

func cookieOf(r *http.Request) string {
	if c, err := r.Cookie("agenity-github"); err == nil {
		return c.Value
	}
	return ""
}

// stillGood says whether a code can be used once more.
func stillGood(err error) bool {
	why := githubapp.WhyNot(err)
	return why == githubapp.Silent || why == githubapp.Limit || why == githubapp.Clock
}

// seenGitApp is where GitHub sends the browser when the person has chosen the repositories. What stands
// in that address anybody can write, so it is not read: the page has Agenity ask GitHub.
func (s *Server) seenGitApp(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	one, _ := s.appBegun(r, "")
	s.backToAccounts(w, r, one.From, "github")
}

func (s *Server) backToAccounts(w http.ResponseWriter, r *http.Request, from, how string) {
	to := "/app/?settings=accounts&git="
	if from == "setup" {
		to = "/app/?setup=git&git="
	}
	http.Redirect(w, r, to+how, http.StatusSeeOther)
}

// theGitApps answers with all of them, as they are known here.
func (s *Server) theGitApps(w http.ResponseWriter, r *http.Request) {
	apps, err := runtime.GitApps(s.rt.StateDir())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	for _, a := range apps {
		for i, t := range a.Tokens {
			a.Tokens[i].Agents = s.rt.WithToken(t.ID)
		}
	}
	for i := range apps {
		apps[i].Mine = s.mayChangeGitApp(r.Context(), apps[i].ID)
		if s.People != nil && s.People.Several() {
			apps[i].Person = s.People.NameOf(s.People.OwnerOf(people.GitAccount, apps[i].ID))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": apps})
}

// lookAtGitApps asks GitHub first. The page does so when it is opened, and when the person wants it.
func (s *Server) lookAtGitApps(w http.ResponseWriter, r *http.Request) {
	var req struct{ Wanted bool }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := runtime.LookAtGitApps(r.Context(), s.rt.StateDir(), "", req.Wanted); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	if apps, err := runtime.GitApps(s.rt.StateDir()); err == nil {
		for _, a := range apps {
			s.discovery.Forget(a.ID)
		}
	}
	s.theGitApps(w, r)
}

// mayChangeGitApp says whether who asks may say what agents do with an App, or take it out: its key has no end and opens what the
// account of somebody has at GitHub. So only who connected it may, and the first person, who runs this Agenity.
func (s *Server) mayChangeGitApp(ctx context.Context, id string) bool {
	return s.People == nil || askedBy(ctx).first || s.People.OwnerOf(people.GitAccount, id) == s.me(ctx)
}

func (s *Server) notTheirApp(w http.ResponseWriter, id string) {
	writeJSON(w, http.StatusForbidden, map[string]any{"error": fmt.Sprintf("Only %s, who connected it, or the person whose Agenity this is can do that.", s.People.NameOf(s.People.OwnerOf(people.GitAccount, id)))})
}

// ownsGit notes who has connected an account with a token.
func (s *Server) ownsGit(person, id string) {
	if s.People == nil {
		return
	}
	if err := s.People.Own(people.GitAccount, runtime.WithoutUser(id), person); err != nil {
		fmt.Fprintf(os.Stderr, "[people] whose Git account this is cannot be noted: %v\n", err)
	}
}

// changeGitApp is the word of the person on what agents may do with it.
func (s *Server) changeGitApp(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID        string
		Workflows *bool
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Workflows == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Say of which App, and whether agents may change its workflows."})
		return
	}
	if !s.mayChangeGitApp(r.Context(), req.ID) {
		s.notTheirApp(w, req.ID)
		return
	}
	var no *runtime.GitRefusal
	if err := runtime.LetAgentsChangeWorkflows(s.rt.StateDir(), req.ID, *req.Workflows); errors.As(err, &no) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": no.Words})
		return
	} else if err != nil {
		fmt.Fprintf(os.Stderr, "runtimehttp: the GitHub App: %v\n", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.NotKept(err)})
		return
	}
	may := "may not"
	if *req.Workflows {
		may = "may"
	}
	s.record(r.Context(), runtime.Event{Kind: "git_provider_changed", Body: fmt.Sprintf("agents %s change workflows with %q", may, req.ID)})
	s.theGitApps(w, r)
}

// appRepositories is what an App reaches, for the choice of a project.
type appRepositories struct {
	stateDir, id string
}

func (appRepositories) Name() discovery.Kind { return discovery.KindGitHub }

func (a appRepositories) Discover(ctx context.Context, _ string) (*discovery.DiscoveryResult, error) {
	if err := runtime.LookAtGitApps(ctx, a.stateDir, a.id, false); err != nil {
		return nil, err
	}
	accounts, err := runtime.LoadGitProviders(a.stateDir)
	if err != nil {
		return nil, err
	}
	res := &discovery.DiscoveryResult{Orgs: []discovery.Org{}}
	for _, p := range accounts {
		if p.ID != a.id {
			continue
		}
		for _, r := range runtime.AppRepositories(p) {
			owner, _, _ := strings.Cut(r.Path, "/")
			i := slices.IndexFunc(res.Orgs, func(o discovery.Org) bool { return o.Name == owner })
			if i < 0 {
				i, res.Orgs = len(res.Orgs), append(res.Orgs, discovery.Org{Name: owner})
			}
			seen := "public"
			if r.Private {
				seen = "private"
			}
			res.Orgs[i].Repos = append(res.Orgs[i].Repos, discovery.Repo{Name: r.Name, FullName: r.Path, DefaultBranch: r.Branch, Visibility: seen, CloneURL: r.Address, UpdatedAt: r.Updated})
		}
	}
	return res, nil
}
