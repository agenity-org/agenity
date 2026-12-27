package runtime

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// loginLimit is how long a window for a sign-in stays open. A person has to find a password,
// maybe on another device.
const loginLimit = 15 * time.Minute

// ClaudeLogin is a window in which a person signs in to an account: the terminal of Claude
// Code's own command `claude auth login`. There is no shell behind it. When the command ends,
// the window is over.
type ClaudeLogin struct {
	Session *session.Session
	Account string

	cancel sync.Once
	stop   chan struct{} // somebody ends it
	over   chan struct{} // it has ended, and what came of it is known
	done   bool          // a person signed in
}

// Over says whether the window has ended, and whether somebody signed in.
func (l *ClaudeLogin) Over() (over, signedIn bool) {
	select {
	case <-l.over:
		return true, l.done
	default:
		return false, false
	}
}

// End ends the window, and returns when nothing of it is left.
func (l *ClaudeLogin) End() {
	l.cancel.Do(func() { close(l.stop) })
	<-l.over
}

// StartClaudeLogin opens the window for an account, or for a new one when account is "". A
// second one for the same account ends the first.
func (r *Runtime) StartClaudeLogin(account string) (*ClaudeLogin, error) {
	if account != "" && !r.hasAccount(account) {
		return nil, ErrNoSuchAccount
	}
	home := ""
	if account == "" {
		account = "claude-" + uuid.NewString()[:8]
	}
	r.endLoginsOf(account) // it may remove the folder
	if account != hostAccount {
		if !isAccount.MatchString(account) {
			return nil, ErrNoSuchAccount
		}
		home = r.accountFolder(account)
		if err := os.MkdirAll(r.signInFolder(account), 0o700); err != nil {
			return nil, err
		}
	}
	s, stop, err := r.startClaude(home, "", "auth", "login")
	if err != nil {
		r.forgetUnfinished(account)
		return nil, fmt.Errorf("the window for the sign-in: %w", err)
	}
	l := &ClaudeLogin{Session: s, Account: account, stop: make(chan struct{}), over: make(chan struct{})}
	r.claude.mu.Lock()
	if r.claude.logins == nil {
		r.claude.logins = map[string]*ClaudeLogin{}
	}
	r.claude.logins[s.ID] = l
	r.claude.mu.Unlock()
	go r.finishLogin(l, stop)
	return l, nil
}

func (r *Runtime) finishLogin(l *ClaudeLogin, stop func()) {
	ended := false
	select {
	case <-l.Session.Done():
		ended = true
	case <-l.stop:
	case <-time.After(r.loginLimit):
		fmt.Fprintf(os.Stderr, "[agenity] the window for a Claude sign-in ended: nobody signed in for %s\n", r.loginLimit)
	}
	stop()
	if ended && l.Session.ExitCode() == 0 {
		r.claude.mu.Lock()
		delete(r.claude.said, l.Account) // ask again, whatever the file looks like
		r.claude.mu.Unlock()
		l.done = r.signInOf(l.Account, true).signedIn
	}
	if l.done {
		if err := r.keepAccount(l.Account); err != nil {
			fmt.Fprintf(os.Stderr, "[agenity] %s: %v\n", r.accountName(l.Account), err)
		}
		r.signedIn(l.Account, true)
	} else {
		r.forgetUnfinished(l.Account)
	}
	close(l.over)
	// The page asks what came of it. After a while nobody does.
	time.AfterFunc(10*time.Minute, func() {
		r.claude.mu.Lock()
		defer r.claude.mu.Unlock()
		delete(r.claude.logins, l.Session.ID)
	})
}

// keepAccount notes a new account, and removes what a version before 0.18 kept of it.
func (r *Runtime) keepAccount(id string) error {
	if id == hostAccount {
		return nil
	}
	var err error
	if _, ok := r.accountNote(id); !ok {
		a := ClaudeAccount{ID: id, Added: time.Now().UTC()}
		for _, was := range r.earlierAccounts() {
			if was.ID == id {
				a.Name = was.Name
			}
		}
		err = r.writeAccountNote(a)
	}
	return errors.Join(err, r.forgetEarlier(id))
}

// forgetUnfinished removes the folder of an account that nobody has signed in to.
func (r *Runtime) forgetUnfinished(id string) {
	if _, ok := r.accountNote(id); ok || id == hostAccount {
		return
	}
	if err := r.forgetAccount(id); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity] the folder of a sign-in that did not work is still there: %v\n", err)
	}
}

// ClaudeLogin is the window with this ID, nil when there is none.
func (r *Runtime) ClaudeLogin(id string) *ClaudeLogin {
	r.claude.mu.Lock()
	defer r.claude.mu.Unlock()
	return r.claude.logins[id]
}

// endLoginsOf ends the open windows of an account, all of them for "".
func (r *Runtime) endLoginsOf(account string) {
	r.claude.mu.Lock()
	var open []*ClaudeLogin
	for _, l := range r.claude.logins {
		if account == "" || l.Account == account {
			open = append(open, l)
		}
	}
	r.claude.mu.Unlock()
	var all sync.WaitGroup
	for _, l := range open {
		all.Go(l.End)
	}
	all.Wait()
}

// EndClaudeLogins ends the open windows and returns when they are gone. The daemon calls it
// when it stops: they are no agents, so Shutdown knows nothing of them.
func (r *Runtime) EndClaudeLogins() { r.endLoginsOf("") }

// signedIn is told that an account has a new sign-in. The agents on it that could not go on do
// so. When a person signed in, it can be another subscription, whose limit is not reached.
func (r *Runtime) signedIn(account string, person bool) {
	r.claude.mu.Lock()
	if is, ok := r.claude.said[account]; ok {
		is.since = time.Now()
		r.claude.said[account] = is
	}
	r.claude.mu.Unlock()
	for info, h := range r.halted() {
		if info.ClaudeAccount == account && (person || h.Kind == HaltSignIn) {
			r.typeTo(info.ID, claudeIsBack)
		}
	}
	// Those that could not start without a sign-in are tried now.
	r.mu.Lock()
	for _, d := range r.desired {
		if d.state == stateWaiting {
			d.next = time.Now()
		}
	}
	r.mu.Unlock()
	select {
	case r.wake <- struct{}{}:
	default:
	}
}
