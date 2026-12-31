package runtimehttp

import (
	"context"

	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/runtime"
)

// needsOf says for what an agent stands still until whoever reads this does it: a new sign-in (runtime.HaltSignIn), or a
// subscription that is refused (runtime.HaltPlan). Team has a red dot for it. A limit ends by itself, of a model that is not
// there its lead hears, and a question waits on Home. With several people only the one who has connected the subscription is
// told, because nobody else can sign in to it.
func (s *Server) needsOf(ctx context.Context, is *runtime.SessionInfo) string {
	kind := ""
	switch {
	case is.Exited:
		return ""
	case is.Far != nil && is.Far.State == "sign_in":
		kind = runtime.HaltSignIn
	case is.Halt != nil && (is.Halt.Kind == runtime.HaltSignIn || is.Halt.Kind == runtime.HaltPlan):
		kind = is.Halt.Kind
	}
	if kind == "" || !s.mine(ctx, people.Subscription, is.ClaudeAccount) {
		return ""
	}
	return kind
}
