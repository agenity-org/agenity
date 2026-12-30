package runtime

import (
	"cmp"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
)

// When the program of an agent ends by itself, the person reads why in the chat with that
// agent, and starts it there. What they wrote and it never got goes out by itself to the
// next program: nobody says a thing twice because a program ended.

// Ended says to a person why an agent does not run that nobody stopped, "" for every other
// one, and since when they may have written what it never got.
func (r *Runtime) Ended(name string) (why string, since time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil || d.halt != nil { // the halt says it
		return "", time.Time{}
	}
	switch d.state {
	case stateQueued, stateStarting:
		return "", time.Time{}
	case stateWaiting:
		return cmp.Or(d.ended, "It does not run: "+sayLocked(d)) + " Agenity starts it again by itself.", d.missing
	case stateFailed:
		return cmp.Or(d.ended, "It does not run: "+sayLocked(d)), d.missing
	}
	if d.ended == "" {
		return "", time.Time{}
	}
	return d.ended, d.missing
}

func sayLocked(d *desired) string { return strings.TrimSuffix(d.lastError, ".") + "." }

// endedLocked notes that the program of d ended by itself. why is for a person, and is not
// saved: it can hold what the program printed. since is the start of that program, unless
// an earlier one left something open. The caller holds mu, and saves d.
func (d *desired) endedLocked(why string, since time.Time) {
	if d.ended = why; d.missing.IsZero() {
		d.missing = since
	}
}

// endsWith is what Claude Code prints when it cannot begin, and what whyNoAnswer calls that.
var endsWith = []struct {
	reason string
	says   *regexp.Regexp
}{
	{"authentication_failed", regexp.MustCompile(`(?i)/login\b|not logged in|oauth token (has expired|revoked)`)},
	{"rate_limit", regexp.MustCompile(`(?i)hit your .*limit`)},
	{"oauth_org_not_allowed", regexp.MustCompile(`(?i)organization has been disabled|does not have access to claude`)},
}

// howItEnded says it to a person: in the words that Agenity itself has for it, else in those
// of the program. Once claude-code takes messages, what stands on its screen is no reason.
func (r *Runtime) howItEnded(info *SessionInfo, sess *session.Session, lived time.Duration) string {
	what, said := "Its program has ended.", ""
	early := lived < r.pace.steady
	if early {
		what = "Its program ended soon after it was started."
	}
	if early && sess != nil && register.IsClaude(info.AgentSlug) {
		if _, _, _, ready := look(sess); !ready {
			said = lastLine(info.LastOutput)
		}
	}
	for _, one := range endsWith {
		if one.says.MatchString(said) {
			what, helps, _ := r.whyNoAnswer(info.ClaudeAccount, one.reason)
			return strings.TrimSpace(strings.Replace(what, " let me use ", " let it use ", 1) + " " + helps)
		}
	}
	if said != "" {
		what += fmt.Sprintf(" It said: “%s”", said)
	}
	return what
}

// OnStartedAgain says what gives an agent that runs again the messages of the person that it
// never got since a time.
func (r *Runtime) OnStartedAgain(send func(name string, since time.Time)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sendMissed = send
}

func (r *Runtime) giveMissed(d *desired) {
	r.mu.Lock()
	send, name, since := r.sendMissed, d.spec.Name, d.missing
	r.mu.Unlock()
	if send != nil && !since.IsZero() {
		send(name, since)
	}
}
