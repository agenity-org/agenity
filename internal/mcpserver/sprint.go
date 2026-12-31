package mcpserver

import (
	"context"
	"encoding/json"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/runtime"
)

// A sprint is a stretch of the clock, and no work waits for it (docs/adr/0035, 20 to 26).

func sprintTool() map[string]any {
	number := map[string]any{"type": "integer"}
	return map[string]any{"name": "agenity.sprint", "description": "The sprint of the project that you lead: a stretch of the clock, four hours unless the person chose another length. It starts nothing, stops nothing and nothing waits for it; what is not proven at its end goes on in the next one, and urgent work goes in at once. Agenity writes it down by itself and promises what the last ones brought. Without arguments this says what the one that runs promises and has kept, and how the last ones ended. In its first quarter of an hour you can promise other open tickets of about the same points: promise (their numbers) and goal (the one of them that matters most). After one that kept less than it promised, or in which something came back, say the one thing that is done in another way from now on: change (the number of the ticket that you made for it, 0 for nothing).", "inputSchema": map[string]any{
		"type":       "object",
		"properties": map[string]any{"promise": map[string]any{"type": "array", "items": number}, "goal": number, "change": number},
	}}
}

// maySprint is for whoever leads: a helper has its piece, and the clock is nothing to it.
func maySprint(_ *Server, me runtime.Standing, _ asked) no {
	if me.Leads() || me.Answers("scrum-master", "product-owner") {
		return no{}
	}
	return no{why: names(leading) + " says what a sprint promises, and your piece does not wait for it"}
}

const sprintsTold = 4 // the one that runs, and those before it

func (s *Server) sprintCall(args json.RawMessage, w who) (any, *rpcErr) {
	var a struct {
		Promise []int
		Goal    int
		Change  *int
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	if len(a.Promise) == 0 && a.Goal != 0 {
		return nil, &rpcErr{Code: -32602, Message: "the goal is one of the tickets that you promise: name them too"}
	}
	_, repo, no := s.ticketsOf(w)
	if no != nil {
		return nil, no
	}
	if s.Scribe == nil {
		return nil, &rpcErr{Code: -32000, Message: "this Agenity keeps no log, so it has no sprints"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	is, err := s.Scribe.LeadSays(ctx, repo, s.by(w), board.Leads{Promise: a.Promise, Goal: a.Goal, Change: a.Change})
	if err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error() + ". Nothing was changed."}
	}
	if len(a.Promise) > 0 || a.Change != nil {
		s.changed(w, "sprint_changed", "said what a sprint of %s promises, or what is done in another way", repo)
	}
	is.All = is.All[max(0, len(is.All)-sprintsTold):]
	return is, nil
}
