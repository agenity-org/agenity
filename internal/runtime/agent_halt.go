package runtime

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Why an agent that runs does not answer, as claude-code itself reports it.
//
// claude-code writes each answer into the file of the conversation, also the one it makes
// up when the service refused the request: with the kind of the error, and for the limit of
// a plan the time when it ends. The daemon reads the end of that file anyway. A hook for
// this (StopFailure) names the kind but not the time, says nothing when the agent goes on,
// and is lost when the daemon does not run at that moment.
//
// An agent of another type tells nothing, and then nothing is said about it.

const (
	HaltSignIn = "sign_in" // its Claude sign-in has ended, and claude-code could not renew it
	HaltLimit  = "limit"   // the limit of its Claude plan is reached
)

// Halt says why an agent does not answer. It goes away by itself: with the next real
// answer, with a new sign-in, and when the time of a limit has come.
type Halt struct {
	Kind  string     `json:"kind"`
	Until *time.Time `json:"until,omitempty"` // when the limit ends
	// Answered is when the agent answered last, nil when it never did. What it was told
	// later has no answer yet.
	Answered *time.Time `json:"answered,omitempty"`

	at time.Time // when the service refused
}

// latestLimit is how far away the end of a limit can be. The longest one is that of a week.
const latestLimit = 32 * 24 * time.Hour

// stillHalted is h while it holds. A new sign-in does not end a limit: claude-code renews
// its own all the time.
func (r *Runtime) stillHalted(info *SessionInfo, h *Halt) *Halt {
	if h == nil || h.Kind == HaltLimit && !h.Until.After(time.Now()) || h.Kind == HaltSignIn && r.signedInSince(info, h.at) {
		return nil
	}
	return h
}

// lastHalt says why the last request in lines, the end of the conversation of info, was
// refused; nil when it was not.
func lastHalt(info *SessionInfo, lines []string) (h *Halt) {
	type limit struct {
		ResetsAt int64 `json:"resetsAt"` // in seconds
	}
	var at time.Time
	for i := len(lines) - 1; i >= 0; i-- {
		var line struct {
			Type      string    `json:"type"`
			Timestamp time.Time `json:"timestamp"`
			Message   struct {
				Model string `json:"model"`
			} `json:"message"`
			Refused bool   `json:"isApiErrorMessage"`
			Error   string `json:"error"`
			Status  int    `json:"apiErrorStatus"`
			Params  struct {
				LoginExpired bool  `json:"login_expired"`
				Limit        limit `json:"rate_limit_info"`
			} `json:"apiErrorParams"`
			Limit limit `json:"quotaLimits"`
		}
		// A line of another kind may have something else under these names. What fits is read.
		if err := json.Unmarshal([]byte(lines[i]), &line); err != nil && !errors.As(err, new(*json.UnmarshalTypeError)) {
			continue
		}
		if !line.Timestamp.IsZero() {
			at = line.Timestamp
		}
		if len(lines)-i > 200 {
			if h != nil {
				h.Answered = &at // it cannot be told; so nothing older counts as without an answer
			}
			return h
		}
		switch {
		case line.Type != "assistant":
		case !line.Refused && line.Message.Model != "<synthetic>": // a real answer
			if h != nil {
				h.Answered = &line.Timestamp
			}
			return h
		case !line.Refused || h != nil:
		// A key of a person's own is refused in the same way, but no sign-in helps there.
		// Only one whose sign-in the daemon gave has an account.
		case line.Error == "authentication_failed" && (line.Params.LoginExpired || line.Status == 401 && info.ClaudeAccount != ""):
			h = &Halt{Kind: HaltSignIn, at: line.Timestamp}
		case line.Error == "rate_limit":
			end := time.Unix(max(line.Limit.ResetsAt, line.Params.Limit.ResetsAt), 0)
			if left := end.Sub(line.Timestamp); left <= 0 || left > latestLimit {
				return nil // too many requests in a moment, or a time that says nothing
			}
			h = &Halt{Kind: HaltLimit, Until: &end, at: line.Timestamp}
		default:
			return nil
		}
	}
	return h
}

// signInOf is the file that claude-code reads the sign-in of info from.
func (r *Runtime) signInOf(info *SessionInfo) string {
	fs := oauthCredsSpecFor("claude-code")
	if r.sharedHome() {
		return hostOAuthCredsPath(*fs)
	}
	return filepath.Join(info.AgentHomeDir, ".claude", ".credentials.json")
}

// signedInSince says whether info got a sign-in that works after at. claude-code empties
// the file when the service refuses to renew it.
func (r *Runtime) signedInSince(info *SessionInfo, at time.Time) bool {
	path := r.signInOf(info)
	files, _ := r.ReadDir(filepath.Dir(path))
	return slices.ContainsFunc(files, func(f os.FileInfo) bool {
		if f.Name() != filepath.Base(path) || !f.ModTime().After(at) {
			return false
		}
		payload, err := r.ReadFile(path)
		return err == nil && workingClaudeCreds(string(payload))
	})
}

// halted are the agents whose last request was refused, each with why, also those that got
// a new sign-in since: they do not know yet.
func (r *Runtime) halted() map[*SessionInfo]*Halt {
	r.mu.Lock()
	var all []*SessionInfo
	for _, info := range r.info {
		if info.AgentSlug == "claude-code" && !info.Exited {
			c := *info
			all = append(all, &c)
		}
	}
	r.mu.Unlock()
	is := map[*SessionInfo]*Halt{}
	for _, info := range all {
		if h := r.claudeRuntimeExtras(info).halt; h != nil {
			is[info] = h
		}
	}
	return is
}

// EndedAccounts are the Claude accounts whose sign-in has ended, as agents report it:
// the id of a vault entry, or "host" for the sign-in of this machine.
func (r *Runtime) EndedAccounts() (ids []string) {
	if r.sharedHome() {
		// claude-code leaves an empty sign-in behind.
		if b, err := r.ReadFile(hostOAuthCredsPath(*oauthCredsSpecFor("claude-code"))); err == nil && strings.Contains(string(b), "claudeAiOauth") && !signInLeft(string(b)) {
			return []string{hostAccount}
		}
	}
	for info, h := range r.halted() {
		id := info.ClaudeAccount
		if r.sharedHome() {
			id = hostAccount
		}
		if h.Kind == HaltSignIn && id != "" && !slices.Contains(ids, id) && !r.signedInSince(info, h.at) {
			ids = append(ids, id)
		}
	}
	for _, id := range r.awaited() {
		if !slices.Contains(ids, id) && !workingClaudeCreds(r.storedClaudeCreds(id, *oauthCredsSpecFor("claude-code"))) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// awaited are the accounts of the agents that wait for a sign-in to start.
func (r *Runtime) awaited() (ids []string) {
	if r.sharedHome() {
		return nil // there is only the one of this machine
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range r.desired {
		if d.halt != nil && d.state != stateStopped && d.spec.ClaudeAccount != "" && !slices.Contains(ids, d.spec.ClaudeAccount) {
			ids = append(ids, d.spec.ClaudeAccount)
		}
	}
	return ids
}

// signInLeft says whether there is a token in payload at all.
func signInLeft(payload string) bool {
	var doc struct {
		ClaudeAiOauth struct {
			AccessToken string `json:"accessToken"`
		} `json:"claudeAiOauth"`
	}
	return json.Unmarshal([]byte(payload), &doc) == nil && doc.ClaudeAiOauth.AccessToken != ""
}

// claudeIsBack is what an agent is told, so that it goes on by itself: claude-code sends
// what had no answer along with the next message, and asks nothing on its own.
const claudeIsBack = "Claude is connected again. Answer the messages above that have no answer yet, and go on with your work."

// SignedInAgain lets agents go on with a new Claude sign-in. account is the one that has it,
// and before the one whose place it takes, "" for none; they are the same when its sign-in was
// replaced. Without containers there is only the one of this machine.
func (r *Runtime) SignedInAgain(before, account string) {
	halted := r.halted()
	if !r.sharedHome() && before != "" {
		r.handOver(before, account)
	}
	for info := range halted {
		if r.sharedHome() || before != "" && info.ClaudeAccount == before {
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

// handOver gives every agent on the account before the sign-in of account. All of them, not
// only those that asked something since: the next question of the others would fail.
func (r *Runtime) handOver(before, account string) {
	payload := blankClaudeRefreshToken(r.storedClaudeCreds(account, *oauthCredsSpecFor("claude-code")))
	r.mu.Lock()
	var on []SessionInfo
	for _, info := range r.info {
		if info.AgentSlug == "claude-code" && !info.Exited && info.ClaudeAccount == before {
			on = append(on, *info)
		}
	}
	for _, d := range r.desired { // one that does not run starts with it later
		if before != account && d.state != stateRuns && d.spec.ClaudeAccount == before {
			d.spec.ClaudeTokenID, d.spec.ClaudeAccount = "", account
			_ = r.saveLocked(d)
		}
	}
	r.mu.Unlock()
	for _, info := range on {
		container := containerNamePrefix(r.instanceUUID) + cmp.Or(info.container, info.Name)
		if err := r.credPusher(info.Name, container, payload); err != nil {
			fmt.Fprintf(os.Stderr, "[chepherd-cred-refresh] %s: the new sign-in did not reach it: %v\n", info.Name, err)
			continue
		}
		if before == account {
			continue
		}
		r.mu.Lock()
		if now := r.info[info.ID]; now != nil {
			now.ClaudeTokenID, now.ClaudeAccount = "", account
			_ = r.persistInfoLocked(now)
			if d := r.desired[now.AgentID]; d != nil {
				d.spec.ClaudeTokenID, d.spec.ClaudeAccount = "", account
				_ = r.saveLocked(d)
			}
		}
		r.mu.Unlock()
	}
}

// waitsForSignIn notes why d, which could not start, does not answer: the page then says
// the same about it as about one whose sign-in ended while it ran. The last answer is read
// from the conversation it goes on with; without one nothing is open.
func (r *Runtime) waitsForSignIn(d *desired, home string, spec SpawnSpec) {
	r.mu.Lock()
	info := &SessionInfo{AgentSlug: "claude-code", AgentHomeDir: home, Cwd: spec.Cwd, folder: spec.folder, ClaudeUUID: d.conversation, ClaudeAccount: spec.storedAccount()}
	r.mu.Unlock()
	now := time.Now()
	h := &Halt{Kind: HaltSignIn, Answered: &now, at: now}
	if info.ClaudeUUID != "" && spec.goesOn {
		if last := r.claudeRuntimeExtras(info).halt; last != nil {
			h.Answered = last.Answered
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	d.halt = h
}

// tellWhatIsOpen tells an agent that goes on after a start that Claude is connected again,
// when its conversation ends with a request that was refused for want of a sign-in. Nothing
// else is typed into one that came back.
func (r *Runtime) tellWhatIsOpen(info *SessionInfo) {
	if !info.Resumed {
		return
	}
	h := r.claudeRuntimeExtras(info).halt
	if h != nil && h.Kind == HaltSignIn && (!r.sharedHome() || r.signedInSince(info, h.at)) {
		r.typeTo(info.ID, claudeIsBack)
	}
}

// typeTo types text into the terminal of an agent, behind what waits to be typed there.
func (r *Runtime) typeTo(id, text string) {
	r.mu.Lock()
	sess := r.sessions[id]
	r.mu.Unlock()
	if sess != nil {
		_, _ = r.afterStart(sess, text, func() error { sess.Tell(); typeAndEnter(sess, text); return nil }, nil)
	}
}
