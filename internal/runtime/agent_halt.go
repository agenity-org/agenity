package runtime

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// Why an agent that runs does not answer, as claude-code itself reports it.
//
// claude-code writes each answer into the file of the conversation, also the one it makes
// up when the service refused the request: with the kind of the error, and for the limit of
// a plan the time when it ends. The daemon reads the end of that file anyway. A hook for
// this (StopFailure) names the kind but not the time, says nothing when the agent goes on,
// and is lost when the daemon does not run at that moment.
//
// Of an agent on ChatGPT the daemon knows it from the account, which it asks anyway; see
// codexHalt. Of one that pays for each call it knows it best, because it refuses the calls itself; see
// used_up.go. One of another type tells nothing, and then nothing is said about it.

const (
	HaltSignIn = "sign_in" // its sign-in has ended, and its program could not renew it
	HaltLimit  = "limit"   // the limit of its plan is reached
	HaltModel  = "model"   // the service has no such model, or not for this account
	HaltPlan   = "plan"    // the subscription has ended, is not paid, or may not be used with this program
	HaltDay    = "day"     // all that its source of models may cost in a day is used up, for all agents
	HaltMoney  = "money"   // its money is used up, or that of the agent above it
)

// Halt says why an agent does not answer. It goes away by itself: with the next real
// answer, with a new sign-in, when the time of a limit has come, and when there is money again.
type Halt struct {
	Kind  string     `json:"kind"`
	Until *time.Time `json:"until,omitempty"` // when the limit ends, or the day
	Of    string     `json:"of,omitempty"`    // HaltDay: the name of the source. HaltMoney: the agent whose money it is
	Most  float64    `json:"most,omitempty"`  // and how much that was, in US dollars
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
	if h == nil || h.Kind == HaltLimit && !h.Until.After(time.Now()) || h.Kind == HaltSignIn && r.signedInSince(info.ClaudeAccount, h.at) {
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
		// Without containers an agent can have one from the environment.
		case line.Error == "authentication_failed" && (line.Params.LoginExpired || line.Status == 401 && info.ClaudeAccount != "" && info.ContainerRuntime != "bare"):
			h = &Halt{Kind: HaltSignIn, at: line.Timestamp}
		case line.Error == "rate_limit":
			end := time.Unix(max(line.Limit.ResetsAt, line.Params.Limit.ResetsAt), 0)
			if left := end.Sub(line.Timestamp); left <= 0 || left > latestLimit {
				return nil // too many requests in a moment, or a time that says nothing
			}
			h = &Halt{Kind: HaltLimit, Until: &end, at: line.Timestamp}
		case line.Error == "oauth_org_not_allowed", line.Error == "account_on_hold", line.Error == "billing_error" && info.ClaudeAccount != "":
			h = &Halt{Kind: HaltPlan, at: line.Timestamp}
		case line.Error == "model_not_found":
			h = &Halt{Kind: HaltModel, at: line.Timestamp}
		default:
			return nil
		}
	}
	return h
}

// halted are the agents whose last request was refused, each with why, also those that got
// a new sign-in since: they do not know yet.
func (r *Runtime) halted() map[*SessionInfo]*Halt {
	r.mu.Lock()
	var all []*SessionInfo
	for _, info := range r.info {
		if register.IsClaude(info.AgentSlug) && !info.Exited && info.Where == "" { // elsewhere its terminal says it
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

// sayWhoHasNoModel tells whoever started an agent, once, that it cannot answer: its model is not
// there for its account. Nothing else would end the wait for it.
func (r *Runtime) sayWhoHasNoModel(halted map[string]*Halt) {
	type word struct {
		to   *desired
		text string
	}
	var words []word
	r.mu.Lock()
	for id, h := range halted {
		d := r.desired[id]
		if d == nil || h.Kind != HaltModel || d.saidNoModel == r.byName[d.spec.Name] || d.took != nil && d.took.Back != nil && d.took.Anew == nil { // that one goes back by itself
			continue
		}
		d.saidNoModel = r.byName[d.spec.Name]
		if by := r.desired[d.spec.startedBy]; by != nil && by.state == stateRuns {
			words = append(words, word{by, fmt.Sprintf("%s cannot work: its account has no model %q. Stop it, and start one on a model that agenity.choices names.",
				d.spec.Name, cmp.Or(d.runsOn, d.spec.StatSheet.ModelTier))})
		}
	}
	r.mu.Unlock()
	for _, w := range words {
		r.sayTo(w.to, w.text)
	}
}

// refusedAccounts are the accounts whose sign-in or subscription the service refused, as agents
// report it, and that nobody signed in to again since.
func (r *Runtime) refusedAccounts() (ids []string) {
	for info, h := range r.halted() {
		if id := info.ClaudeAccount; (h.Kind == HaltSignIn || h.Kind == HaltPlan) && id != "" && !slices.Contains(ids, id) && !r.signedInSince(id, h.at) {
			ids = append(ids, id)
		}
	}
	return ids
}

// claudeIsBack is what an agent is told, so that it goes on by itself: claude-code sends
// what had no answer along with the next message, and asks nothing on its own.
const claudeIsBack = "Claude is connected again. Answer the messages above that have no answer yet, and go on with your work."

// waitsForSignIn notes why d, which could not start, does not answer: the page then says
// the same about it as about one whose sign-in ended while it ran. The last answer is read
// from the conversation it goes on with; without one nothing is open.
func (r *Runtime) waitsForSignIn(d *desired, home string, spec SpawnSpec) {
	r.mu.Lock()
	info := &SessionInfo{AgentSlug: spec.AgentSlug, AgentHomeDir: home, claudeHome: r.claudeHome(d, home), Cwd: spec.Cwd, folder: spec.folder,
		ClaudeUUID: d.conversation, ClaudeAccount: spec.storedAccount(), ContainerRuntime: r.containerRuntime.Name()}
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
// when its conversation ends with a request that was refused for want of a sign-in. It is said
// only to one that is not told to go on anyway (goes_on.go). before is the account that it had then.
func (r *Runtime) tellWhatIsOpen(info *SessionInfo, before string) {
	if !info.Resumed {
		return
	}
	h := r.claudeRuntimeExtras(info).halt
	if h != nil && h.Kind == HaltSignIn && (info.ClaudeAccount != before || r.signedInSince(info.ClaudeAccount, h.at)) {
		r.typeTo(info.ID, claudeIsBack)
	}
}

// typeTo types text into the terminal of an agent, behind what waits to be typed there. In a project that is paused it waits with the messages.
func (r *Runtime) typeTo(id, text string) {
	if r.waitsToHear(id, text) {
		return
	}
	r.mu.Lock()
	sess := r.sessions[id]
	r.mu.Unlock()
	if sess != nil && !r.saysOver(id, text) {
		_, _ = r.afterStart(sess, text, func() error { sess.Tell(); typeAndEnter(sess, text); return nil }, nil)
	}
}
