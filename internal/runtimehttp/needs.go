package runtimehttp

import (
	"context"
	"slices"

	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/runtime"
)

// needsOf says for what an agent stands still until whoever reads this does it: a new sign-in (runtime.HaltSignIn), or a
// subscription that is refused (runtime.HaltPlan). Team has a red dot for it. A limit ends by itself, of a model that is not
// there its lead hears, and a question waits on Home. With several people only the one who has connected the subscription is
// told, because nobody else can sign in to it.
func (s *Server) needsOf(ctx context.Context, is *runtime.SessionInfo) string {
	kind := whichSignIn(is)
	if kind == "" || !s.mine(ctx, people.Subscription, is.ClaudeAccount) {
		return ""
	}
	return kind
}

// needThem is how many of those who rest do so until whoever asks does something. Another model anybody can choose.
func (s *Server) needThem(ctx context.Context, rest []restsNow) (n int) {
	halted := map[string]bool{}
	for _, r := range rest {
		if r.Why == isHalted {
			halted[r.Who] = true
		}
	}
	if len(halted) == 0 {
		return 0
	}
	runs, waits := s.rt.Agents()
	for _, is := range slices.Concat(waits, runs) {
		if halted[is.Name] && (whichSignIn(is) == "" || s.needsOf(ctx, is) != "") {
			n++
		}
	}
	return n
}

// whichSignIn is that without whose it is, "" for every other agent. whyNot asks it first, so that Home and State say it
// wherever Team has its red dot.
func whichSignIn(is *runtime.SessionInfo) string {
	switch {
	case is.Exited || is.Continues != nil: // with another model, and that one takes calls
	case is.Far != nil && is.Far.State == "sign_in":
		return runtime.HaltSignIn
	case is.Halt != nil && (is.Halt.Kind == runtime.HaltSignIn || is.Halt.Kind == runtime.HaltPlan):
		return is.Halt.Kind
	}
	return ""
}
