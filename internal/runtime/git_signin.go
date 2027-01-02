package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/trouble"
)

// An account that a person connected by signing in at its server has a token that ends after
// an hour or two, and a second one that gets the next pair. Neither leaves the daemon for an
// agent's environment: git in the clone asks for the token each time that it needs one
// (GitLoginFor), and the daemon renews it before it ends (Fresh).

// GitSignIn is what such an account has beside its token. An earlier version of Agenity reads
// the account as one with a token.
type GitSignIn struct {
	Refresh       string    `json:"-"`
	RefreshCipher string    `json:"refresh_cipher,omitempty"`
	Back          string    `json:"back"`           // the way back that it began with; some services want to hear it again
	Ends          time.Time `json:"ends,omitzero"`  // of the token; zero is never
	Ended         bool      `json:"ended,omitzero"` // the server renews it no more
}

// SignedIn says whether the person signed in at the server, and gave no token of their own.
func (p *GitProvider) SignedIn() bool { return p.SignIn.Back != "" }

func (s GitSignIn) lasts(longer time.Duration) bool {
	return s.Ends.IsZero() || time.Until(s.Ends) >= longer
}

// GitClient is the registration that the installation has at a git server. Its secret is read
// each time, so that a new one counts at once.
func GitClient(g register.Git, back string) (c discovery.Client, err error) {
	c = discovery.Client{Kind: discovery.Kind(g.Server), Address: g.Address, ID: g.Client(), Back: back}
	if g.ClientSecretFile != "" {
		text, err := os.ReadFile(g.ClientSecretFile)
		if c.Secret = strings.TrimSpace(string(text)); c.Secret == "" {
			return c, cmp.Or(err, fmt.Errorf("%s is empty", g.ClientSecretFile))
		}
	}
	return c, nil
}

func (p *GitProvider) client() (discovery.Client, error) {
	kind := discovery.Kind(p.Kind)
	for _, g := range register.Current().Git {
		if g.Server == string(p.Kind) && discovery.Home(kind, g.Address) == discovery.Home(kind, p.RepoURL) && g.Client() != "" {
			return GitClient(g, p.SignIn.Back)
		}
	}
	return discovery.Client{}, errors.New("the installation has no client for it any more")
}

// renewBefore is how long a token has to last for what begins with it, such as a clone.
const renewBefore = 5 * time.Minute

var renewals singleflight.Group

// Fresh sees to it that the token of the account is one that can be used now. Everything that
// is about to use a stored token goes through here; for a token that a person gave there is
// nothing to do, and with one of an account that rests nobody goes on. An error is a *GitRefusal.
func (p *GitProvider) Fresh(stateDir string) error {
	if err := p.resting(); err != nil {
		return err
	}
	if !p.SignedIn() || !p.SignIn.Ended && p.SignIn.lasts(renewBefore) {
		return nil
	}
	got, err, _ := renewals.Do(stateDir+"\n"+p.ID, func() (any, error) { return renewed(stateDir, p.ID) })
	if now := got.(GitProvider); now.ID != "" {
		*p = now
	}
	_, host, _ := strings.Cut(discovery.Home(discovery.Kind(p.Kind), p.RepoURL), "://")
	switch {
	case p.SignIn.Ended:
		return &GitRefusal{Private: true, Words: "Your sign-in at " + host + " has ended. Sign in there again, under Connectors."}
	case err == nil:
		return nil
	}
	fmt.Fprintf(os.Stderr, "runtime: the sign-in at %s could not be renewed: %v\n", host, err)
	if p.SignIn.lasts(0) {
		return nil
	}
	return &GitRefusal{Words: "Agenity could not renew your sign-in at " + host + ". Try again in a few minutes. " + trouble.InTheLog}
}

// renewed is the stored account after a renewal that it needed. Only one runs at a time for an
// account: many servers accept each refresh token once, and a second use can end the sign-in.
func renewed(stateDir, id string) (now GitProvider, err error) {
	change := func(do func(*GitProvider) bool) error {
		gitProvidersMu.Lock()
		defer gitProvidersMu.Unlock()
		all, err := LoadGitProviders(stateDir)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(all, func(p *GitProvider) bool { return p.ID == id })
		if i < 0 {
			return errors.New("the account is not connected any more")
		}
		if do(all[i]) {
			if err := SaveGitProviders(stateDir, all); err != nil {
				return err
			}
		}
		now = *all[i]
		return nil
	}
	due := func(p *GitProvider) bool { return p.SignedIn() && !p.SignIn.Ended && !p.SignIn.lasts(renewBefore) }
	// The list is written once before: a disk that is full must not cost the next pair.
	if err := change(due); err != nil || !due(&now) {
		return now, err
	}
	client, err := now.client()
	if err != nil {
		return now, err
	}
	old := now.SignIn.Refresh
	next, err := client.Renew(old)
	refused := old == "" || errors.Is(err, discovery.ErrSignInEnded)
	if err != nil && !refused {
		return now, err // nobody said no: the next one who needs it tries again
	}
	if refused {
		fmt.Fprintf(os.Stderr, "runtime: the sign-in of %s has ended: %v\n", now.Name(), err)
	}
	err = change(func(p *GitProvider) bool {
		switch {
		case p.SignIn.Refresh != old: // the person has signed in again meanwhile
			return false
		case refused:
			p.SignIn.Ended = true
		default:
			p.Token, p.SignIn.Refresh, p.SignIn.Ends = next.Token, next.Refresh, next.Ends
		}
		return true
	})
	return now, err
}

// GitLoginCommand is what git in a clone runs to get the login of an account that a person
// signed in to, or that of its project at the built-in Git server: `agenity git-login`.
const GitLoginCommand = "git-login"

// GitLoginFor is the login that git gets for an agent at a server: only that of the account
// that the agent's own project is bound to, and at the built-in Git server that of this one
// project. An agent on another computer gets none.
func (r *Runtime) GitLoginFor(by Caller, server string) (user, password string, err error) {
	r.mu.Lock()
	folder := ""
	if d := r.desired[by.ID]; d != nil && d.far == nil {
		folder = d.spec.folder.real
	}
	r.mu.Unlock()
	server = GitServer(server)
	none := &GitRefusal{Words: "Agenity has no login at " + server + " for the project that this agent works in."}
	clone, ok := r.cloneOf(folder)
	if by.ID == "" || server == "" || !ok {
		return "", "", none
	}
	projects, err := readProjects(r.stateDir)
	if err != nil {
		return "", "", err
	}
	// Which account a clone uses is known when its settings could be read once. At the built-in Git server
	// the project has its login all the same.
	login := builtInLogin(r.stateDir)
	if its := projects[filepath.Base(clone)]; its != nil {
		if i := slices.IndexFunc(its.Accounts, func(b boundAccount) bool { return b.Server == server }); i >= 0 {
			var has bool
			if login, has = its.loginOf(gitLogins(r.stateDir), server, "", nil); !has || !its.Accounts[i].is(login) {
				return "", "", none
			}
		}
	}
	if GitServer(login.address) != server {
		return "", "", none
	}
	repository := ""
	if login.builtIn {
		if repository, err = r.builtInRepository(clone); err != nil {
			return "", "", err
		}
		if repository == "" {
			return "", "", none
		}
	} else if login.short != nil {
		if repository, err = r.shortRepository(clone); err != nil {
			return "", "", err
		}
		if repository == "" || GitServer(repository) != server {
			return "", "", none
		}
	}
	if err := login.fresh(r.stateDir, repository); err != nil {
		return "", "", err
	}
	if err := discovery.Shows(context.Background(), server); err != nil { // git takes it there itself
		fmt.Fprintf(os.Stderr, "runtime: no login at %s for %s: %v\n", server, by.Name, err)
		return "", "", &GitRefusal{Words: cmp.Or(BuiltInGitSilent(server), server+" does not answer now.")}
	}
	user, password = login.pair()
	return user, password, nil
}
