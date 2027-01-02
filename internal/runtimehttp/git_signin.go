package runtimehttp

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// A person connects a Git account by signing in at the server that the installation brings.
// The page asks here where to go (beginGitSignIn), the person agrees at the Git server, and
// that sends the browser to gitSignInBack with a code. The code alone is of no use: the
// verifier (internal/discovery/signin.go) stays here, and the browser has to be the one that
// began, which a cookie shows.

// gitSignInBack is the way back, behind the public address of this Agenity. The client at the
// Git server is registered with exactly this address.
const gitSignInBack = "/api/v1/git-accounts/callback"

// gitSignInLasts is how long a person can take for it.
const gitSignInLasts = 10 * time.Minute

// gitSignIn is one that has begun. Its key is the value of the cookie.
type gitSignIn struct {
	at              register.Git
	state, verifier string
	from            string // where on the page
	person          string // who began, see me
	ends            time.Time
}

// PublicAddress reads the address at which people open this Agenity, as a browser writes it.
func PublicAddress(text string) (string, error) {
	if text = strings.TrimRight(strings.TrimSpace(text), "/"); text == "" {
		return "", nil
	}
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || strings.ToLower(text) != u.Scheme+"://"+strings.ToLower(u.Host) {
		return "", errors.New("the public address begins with https:// or http://, and nothing comes after the name and the port, for example https://agents.example.com")
	}
	usual := map[string]string{"https": ":443", "http": ":80"}[u.Scheme]
	return u.Scheme + "://" + strings.TrimSuffix(strings.ToLower(u.Host), usual), nil
}

// canSignIn says whether a person can sign in at a server of the installation: it has a client
// there, and Agenity knows the address to which the server sends them back. No header of a
// request says that address, because a stranger can write those.
func (s *Server) canSignIn(g register.Git) bool {
	return s.PublicURL != "" && discovery.CanSignIn(discovery.Kind(g.Server)) && g.Client() != ""
}

func (s *Server) gitSignInCookie(value string, seconds int) *http.Cookie {
	c := &http.Cookie{Name: "agenity-git-sign-in", Value: value, Path: "/", MaxAge: seconds, HttpOnly: true, SameSite: http.SameSiteLaxMode}
	if strings.HasPrefix(s.PublicURL, "https:") { // a browser takes such a name over https only
		c.Name, c.Secure = "__Host-"+c.Name, true
	}
	return c
}

// beginGitSignIn answers with the page of the Git server that asks the person.
func (s *Server) beginGitSignIn(w http.ResponseWriter, r *http.Request) {
	refuse := func(status int, words string) { writeJSON(w, status, map[string]any{"error": words}) }
	var req struct{ Server, From string }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		refuse(http.StatusBadRequest, err.Error())
		return
	}
	servers := register.Current().Git
	i := slices.IndexFunc(servers, func(g register.Git) bool { return g.ID == req.Server && s.canSignIn(g) })
	if i < 0 {
		refuse(http.StatusUnprocessableEntity, "You cannot sign in at this server from here. Connect your account with a token.")
		return
	}
	if at := r.Header.Get("Origin"); at != "" && at != s.PublicURL {
		refuse(http.StatusUnprocessableEntity, "The Git server sends you back to "+s.PublicURL+", and you are at another address. Open Agenity there and press Connect again, or use a token.")
		return
	}
	client, err := runtime.GitClient(servers[i], s.PublicURL+gitSignInBack)
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtimehttp: the client at %s: %v\n", servers[i].Address, err)
		refuse(http.StatusInternalServerError, "The sign-in at this server is not set up right. "+trouble.InTheLog+" Until then, use a token.")
		return
	}
	browser, one := rand.Text(), gitSignIn{servers[i], rand.Text(), discovery.NewVerifier(), req.From, s.me(r.Context()), time.Now().Add(gitSignInLasts)}
	s.gitSignInsMu.Lock()
	if s.gitSignIns == nil {
		s.gitSignIns = map[string]gitSignIn{}
	}
	maps.DeleteFunc(s.gitSignIns, func(_ string, old gitSignIn) bool { return time.Now().After(old.ends) })
	s.gitSignIns[browser] = one
	s.gitSignInsMu.Unlock()
	http.SetCookie(w, s.gitSignInCookie(browser, int(gitSignInLasts.Seconds())))
	writeJSON(w, http.StatusOK, map[string]any{"address": client.Consent(one.state, one.verifier)})
}

// endGitSignIn is where the Git server sends the browser. Whatever comes, the browser goes on
// to the page, at an address that says in one word how it was, and has no code in it.
func (s *Server) endGitSignIn(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	cookie, _ := r.Cookie(s.gitSignInCookie("", 0).Name)
	s.gitSignInsMu.Lock()
	var one gitSignIn
	if cookie != nil {
		one = s.gitSignIns[cookie.Value]
	}
	its := one.state != "" && constantTimeEqualString(q.Get("state"), one.state)
	if its { // it is good once
		delete(s.gitSignIns, cookie.Value)
	}
	s.gitSignInsMu.Unlock()

	how := "failed"
	switch {
	case q.Get("state") == "" && q.Get("code") == "": // so an older server says no
		how = "refused"
	case !its || time.Now().After(one.ends) || !s.theirs(r, one.person):
		how = "again"
	case q.Get("error") == "access_denied":
		how = "refused"
	case q.Get("code") == "":
		fmt.Fprintf(os.Stderr, "runtimehttp: %s let nobody sign in: %.200q %.500q\n", one.at.Address, q.Get("error"), q.Get("error_description"))
	default:
		if err := s.connectSignedIn(r, one, q.Get("code")); err != nil {
			fmt.Fprintf(os.Stderr, "runtimehttp: the sign-in at %s: %v\n", one.at.Address, err)
		} else {
			how = "connected"
		}
	}
	if its {
		http.SetCookie(w, s.gitSignInCookie("", -1))
	}
	to := "/app/?settings=accounts&git="
	if one.from == "setup" {
		to = "/app/?setup=git&git="
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, to+how, http.StatusSeeOther)
}

func (s *Server) connectSignedIn(r *http.Request, one gitSignIn, code string) error {
	client, err := runtime.GitClient(one.at, s.PublicURL+gitSignInBack)
	if err != nil {
		return err
	}
	pair, err := client.Exchange(code, one.verifier)
	if err != nil {
		return err
	}
	p := &runtime.GitProvider{
		Kind: runtime.GitProviderKind(one.at.Server), RepoURL: one.at.Address, Token: pair.Token,
		SignIn: runtime.GitSignIn{Refresh: pair.Refresh, Back: client.Back, Ends: pair.Ends},
		Person: s.whoIs(one.person, time.Now()),
	}
	// The server gives the pair once, so it is kept also when the browser goes away now.
	if err := runtime.ConnectGitProvider(context.WithoutCancel(r.Context()), s.rt.StateDir(), p); err != nil {
		return err
	}
	s.discovery.Forget(p.ID)
	s.rt.RecordEvent(runtime.Event{
		Kind: "git_provider_registered", Actor: "operator", Person: one.person,
		Body: fmt.Sprintf("signed in at git provider %q (%s)", p.Name(), p.Kind),
	})
	return nil
}
