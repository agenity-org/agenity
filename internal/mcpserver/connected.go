package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/toolcalls"
)

// The tools of connected services (docs/adr/0086). Two tools of Agenity stand for all of them: what the others take is read when it
// is needed, and not by every agent in every turn. Who works where none is used sees neither of the two.

func connectedTools() []map[string]any {
	text := map[string]any{"type": "string"}
	return []map[string]any{
		{"name": "agenity.find_tools", "description": "The tools of the services that a person has connected to your project. Say in a few words what you want to do, or the exact name of a tool: you get at most eight, each with what it takes. Then call agenity.use_tool.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"words": text}}},
		{"name": "agenity.use_tool", "description": "Use a tool that agenity.find_tools has shown, with arguments as it says. One that only reads answers at once. For any other one a person is asked first: then end your turn, and a message brings you what came of it. why is one sentence for that person.",
			"inputSchema": map[string]any{"type": "object", "required": []string{"connector", "tool"}, "properties": map[string]any{
				"connector": text, "tool": text, "arguments": map[string]any{"type": "object"}, "why": text}}},
	}
}

// withConnected is the list for this caller, without the two where nothing is behind them.
func (s *Server) withConnected(all []map[string]any, w who) []map[string]any {
	if s.Calls != nil && s.rt != nil && w.agent {
		if me, _ := s.rt.StandingOf(w.Caller); s.Calls.Any(me.Team) {
			return all
		}
	}
	return slices.DeleteFunc(all, func(t map[string]any) bool {
		return t["name"] == "agenity.find_tools" || t["name"] == "agenity.use_tool"
	})
}

// asker is the agent that calls. Nobody else uses these tools: they go with the project in which an agent is.
func (s *Server) asker(w who) (by toolcalls.Asker, no *rpcErr) {
	me, known := s.rt.StandingOf(w.Caller)
	if !w.agent || !known || me.Team == "" || me.Itself() {
		return by, &rpcErr{Code: -32000, Message: "the tools of connected services are for the agents of a project"}
	}
	if s.Calls == nil || !s.Calls.Any(me.Team) {
		return by, &rpcErr{Code: -32000, Message: "no service with tools is used in this project. A person connects one under Connectors and says there where it is used"}
	}
	return toolcalls.Asker{ID: s.rt.By(w.Name).ID, Name: w.Name, Project: me.Team}, nil
}

func (s *Server) findsTools(args json.RawMessage, w who) (any, *rpcErr) {
	var a struct{ Words string }
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	by, no := s.asker(w)
	if no != nil {
		return nil, no
	}
	found := s.Calls.Find(context.Background(), by.Project, a.Words)
	is := map[string]any{"note": toolcalls.Outside, "tools": found.Tools}
	if len(found.Tools) > 0 {
		is["next"] = "Call agenity.use_tool with connector, tool and arguments as they stand here."
		if slices.ContainsFunc(found.Tools, func(t toolcalls.Found) bool { return t.Asks }) {
			is["next"] = "Call agenity.use_tool with connector, tool and arguments as they stand here, also where asks_a_person stands: " +
				"Agenity then asks the person by itself, and nobody else has to be asked."
		}
	}
	if len(found.Others) > 0 {
		is["others"] = found.Others
		if len(found.Tools) == 0 {
			is["none"] = "No tool fits these words. others are the names of all that there are: search for one of them, or go on without."
		}
	} else if len(found.Tools) == 0 && len(found.Silent) == 0 {
		is["none"] = "The connected services have no tool now."
	}
	if len(found.Silent) > 0 {
		is["do_not_answer"] = found.Silent
	}
	return is, nil
}

func (s *Server) usesTool(args json.RawMessage, w who) (any, *rpcErr) {
	var a struct {
		Connector, Tool, Why string
		Arguments            json.RawMessage
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	by, no := s.asker(w)
	if no != nil {
		return nil, no
	}
	came, err := s.Calls.Use(context.Background(), by, a.Connector, a.Tool, a.Arguments, a.Why)
	ours, theirs := toolcalls.Apart(err)
	switch {
	case errors.As(err, new(connectors.Unsure)):
		return nil, &rpcErr{Code: -32000, Message: strings.TrimSuffix(ours.Error(), ".") + ". The call went out, and nobody knows whether it was done: look there before you make it again." + theirs}
	case err != nil:
		return nil, &rpcErr{Code: -32000, Message: strings.TrimSuffix(ours.Error(), ".") + ". Nothing was done." + theirs}
	case came.Asked:
		return map[string]any{"state": "asked", "next": "This tool can change something, so the person is asked first. You get a message with what came of it. Go on with something else or end your turn, and do not ask again."}, nil
	}
	is := map[string]any{"note": toolcalls.Outside, "answer": came.Text}
	if came.Files != "" {
		is["files"] = came.Files
	}
	if came.Failed {
		is["failed"] = "The service says that it did not work."
	}
	return is, nil
}
