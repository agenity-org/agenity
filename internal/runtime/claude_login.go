package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// loginLimit is how long a window for a sign-in stays open. A person has to find a password,
// maybe on another device.
const loginLimit = 15 * time.Minute

// ClaudeLogin is a window in which a person signs in to an account: the terminal of the command
// with which its program signs in, such as `claude auth login`. There is no shell behind it. When the command ends,
// the window is over.
type ClaudeLogin struct {
	Session *session.Session
	Account string
	There   bool // the account in the cluster, see signs_in_there.go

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

// StartClaudeLogin opens the window for an account of Claude, or for a new one when account is
// "". See StartLogin.
func (r *Runtime) StartClaudeLogin(account string) (*ClaudeLogin, error) {
	return r.StartLogin(claudeAccountKind, account)
}

// StartLogin opens the window for an account, or for a new one of a kind of the registers when
// account is "". A second one for the same account ends the first.
func (r *Runtime) StartLogin(kind, account string) (*ClaudeLogin, error) {
	if account != "" && !r.hasAccount(account) {
		return nil, ErrNoSuchAccount
	}
	was, of := account, signerOf(account)
	if account == "" {
		if of = signerOfKind(cmp.Or(kind, claudeAccountKind)); of == nil {
			return nil, ErrNoSuchAccount
		}
		account = of.prefix + uuid.NewString()[:8]
	}
	// From here to the entry in logins one at a time: the next one ends this window first.
	defer r.claude.window(account)()
	r.endLoginsOf(account) // it may remove the folder
	if was != "" && !r.hasAccount(account) {
		return nil, ErrNoSuchAccount // somebody removed it meanwhile
	}
	if account != hostAccount {
		if !isAccount.MatchString(account) {
			return nil, ErrNoSuchAccount
		}
		if err := os.MkdirAll(r.signInFolder(account), 0o700); err != nil {
			return nil, err
		}
	}
	in, remove, err := r.foldersFor(account)
	var s *session.Session
	var stop func()
	if err == nil && of == codexSigns { // it would sign out first what the link leads to
		err = os.Remove(filepath.Join(in.home, of.folder, of.file))
	}
	if err == nil {
		s, stop, err = r.startClaude(in, of.login...)
	}
	if err != nil {
		remove()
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
	go r.finishLogin(l, in, stop, remove)
	return l, nil
}

// finishLogin waits for the end of a window in the folders in, and keeps what came of it. stop
// ends its program, and remove takes its folders away.
func (r *Runtime) finishLogin(l *ClaudeLogin, in claudeFolders, stop, remove func()) {
	ended := false
	select {
	case <-l.Session.Done():
		ended = true
	case <-l.stop:
	case <-time.After(r.loginLimit):
		fmt.Fprintf(os.Stderr, "[agenity] the window for a sign-in ended: nobody signed in for %s\n", r.loginLimit)
	}
	stop()
	is := signInState{}
	if ended && l.Session.ExitCode() == 0 {
		done := r.claude.turn(l.Account)
		var err error
		if in.of == codexSigns {
			err = in.takeSignIn()
		}
		r.claude.mu.Lock()
		delete(r.claude.said, l.Account) // whoever that was
		r.claude.mu.Unlock()
		// In the same folders, because the address of the account is with the settings.
		is = r.askState(l.Account, in, errors.Join(err, r.signInIsHere(l.Account)))
		is.signedIn = is.signedIn && err == nil // else that is the one before
		done()
	}
	remove()
	if l.done = is.signedIn; l.done {
		if err := r.keepAccount(l.Account, is.email); err != nil {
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

// keepAccount notes an account with the address of its new sign-in, and removes what a version
// before 0.18 kept of it.
func (r *Runtime) keepAccount(id, email string) error {
	if id == hostAccount {
		return nil
	}
	a, ok := r.accountNote(id)
	if !ok {
		a = ClaudeAccount{ID: id, Added: time.Now().UTC()}
		for _, was := range r.earlierAccounts() {
			if was.ID == id {
				a.Name = was.Name
			}
		}
	}
	a.Email = email
	return errors.Join(r.writeAccountNote(a), r.forgetEarlier(id))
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
	r.endLogins(func(l *ClaudeLogin) bool { return account == "" || l.Account == account })()
}

// endLoginsBy ends those of a person who is not here any more, and wait is as with endLogins.
func (r *Runtime) endLoginsBy(person string) (wait func()) {
	return r.endLogins(func(l *ClaudeLogin) bool {
		whose := r.ownerOf
		if l.There {
			whose = r.WhoseThere
		}
		who, _ := whose(l.Account)
		return who == person
	})
}

// endLogins ends some of the open windows. wait returns when nothing of them is left.
func (r *Runtime) endLogins(which func(*ClaudeLogin) bool) (wait func()) {
	r.claude.mu.Lock()
	open := slices.Collect(maps.Values(r.claude.logins))
	r.claude.mu.Unlock()
	var all sync.WaitGroup
	for _, l := range open {
		if which(l) {
			all.Go(l.End)
		}
	}
	return all.Wait
}

// EndClaudeLogins ends the open windows and returns when they are gone. The daemon calls it
// when it stops: they are no agents, so Shutdown knows nothing of them.
func (r *Runtime) EndClaudeLogins() { r.endLoginsOf("") }

// signedIn is told that an account has a new sign-in. The agents on it that could not go on do
// so. When a person signed in, it can be another subscription, whose limit is not reached.
func (r *Runtime) signedIn(account string, person bool) {
	if person {
		r.isGoodAgain(account)
	}
	r.claude.mu.Lock()
	if is, ok := r.claude.said[account]; ok {
		is.since = time.Now()
		r.claude.said[account] = is
	}
	r.claude.mu.Unlock()
	if signerOf(account) == codexSigns {
		r.tellCodex(account)
		r.askPlan(account, time.Now(), askEvery, false)
	}
	for info, h := range r.halted() {
		if info.ClaudeAccount == account && (person || h.Kind == HaltSignIn) {
			r.typeTo(info.ID, claudeIsBack)
		}
	}
	// Those that could not start without a sign-in are tried now.
	r.TriesWaiting()
}
