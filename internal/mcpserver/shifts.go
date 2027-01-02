package mcpserver

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The tools with which the agents of one subscription hand over to those of another one; see
// internal/runtime/shifts.go.

func shiftTools() []map[string]any {
	none := map[string]any{"type": "object", "properties": map[string]any{}}
	one := func(name string) map[string]any {
		return map[string]any{"type": "object", "required": []string{name}, "properties": map[string]any{name: map[string]any{"type": "string"}}}
	}
	return []map[string]any{
		{"name": "agenity.hand_over", "description": "Give your work to the agent that goes on with it, when Agenity told you to hand over. Args: note (at most one page, for somebody who knows nothing: what stands in no ticket and in no commit).", "inputSchema": one("note")},
		{"name": "agenity.take_over", "description": "Become the lead, when your briefing says that you take over from one. Call it once you know enough. The answer says what came meanwhile.", "inputSchema": none},
		{"name": "agenity.look_back", "description": "Look for words in the conversation of the agent whose work you go on with, or in your own ones about earlier tickets. It returns at most eight short parts, the newest first. Args: find (a few words that stand together in one message).", "inputSchema": one("find")},
	}
}

func (s *Server) shiftCall(tool string, args json.RawMessage, w who) (any, *rpcErr) {
	var a struct{ Note, Find string }
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	var result any
	var err error
	switch tool {
	case "hand_over":
		result, err = "Noted. End your turn.", s.rt.HandOver(w.Caller, a.Note)
	case "take_over":
		result, err = s.rt.TakeOver(w.Caller)
	default:
		var found []string
		if found, err = s.rt.LookBack(w.Caller, a.Find); err == nil {
			result = map[string]any{"found": found}
		}
	}
	if err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	return result, nil
}

// What the next lead may do before it leads: read, ask, and take over.
var beforeItLeads = []string{
	"get_task", "send_to_session", "take_over", "look_back", "list", "choices", "list_peers", "get_peer_card", "peer_status", "read_pane", "read_canon",
	"list_teams", "list_memberships", "list_reviews", "graph_explain", "graph_path", "tickets", "ticket", "economy", "search", "fetch", "related", "find_tools", history.Door,
}

// notTheLead is why an agent may not use a tool because it does not lead yet or any more, "" when
// it may. For the person there is one lead at any time, and only that one tells and starts
// something.
func notTheLead(tool string, args json.RawMessage, me runtime.Standing) string {
	var a asked
	_ = json.Unmarshal(args, &a) // the tool itself says what is wrong with them
	switch {
	case tool == "said": // Claude Code calls it at each end of a turn, and EndsTurn knows who leads
		return ""
	case me.Led != "":
		if tool == "get_task" || tool == "send_to_session" && a.Name == me.Led {
			return ""
		}
		return fmt.Sprintf("%s leads this work now, in your place. You only answer what it asks you, with agenity.send_to_session. Everything else is its work, so end your turn", me.Led)
	case me.Takes != "":
		if slices.Contains(beforeItLeads, tool) && (tool != "send_to_session" || !runtime.IsPerson(a.Name)) {
			return ""
		}
		return fmt.Sprintf("%s still leads this work. Call agenity.take_over first", me.Takes)
	}
	return ""
}
