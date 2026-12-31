package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Agents and automations (docs/adr/0060). An agent of a project can propose one, and a person switches it on.
// The agent of a run has the tools that read its project, and agenity.report.

func proposeTool() map[string]any {
	text := func(what string) map[string]any { return map[string]any{"type": "string", "description": what} }
	var events []string
	var said strings.Builder
	for _, e := range automations.Events {
		events = append(events, string(e.Event))
		fmt.Fprintf(&said, "%s: %s; ", e.Event, e.Words)
	}
	var ways []string
	for _, k := range automations.Ways {
		ways = append(ways, string(k))
	}
	return map[string]any{"name": "agenity.propose_automation", "description": "Propose an automation for your project: an agent that comes by the clock or with an event, does one thing and is gone. It can read the memory and the tickets of the project, and has no files, no shell and no web. Nothing runs until a person has switched it on: it is theirs then, on their subscription and within their limits. Propose one only for what comes again and again, and never for work that is done once. Args: name, does (its task, in words that are enough without you), clock or event (one of them), may (what can come out of it; without one its words stand only in its log).",
		"inputSchema": map[string]any{"type": "object", "required": []string{"name", "does"}, "properties": map[string]any{
			"name": text("short, for a person"), "does": text("what it looks at, what it decides, and when there is nothing worth telling"),
			"clock": map[string]any{"type": "object", "required": []string{"at"}, "properties": map[string]any{
				"at": text("08:00, on the clock of the person"), "every": map[string]any{"type": "integer", "enum": []int{1, 2, 3, 4, 6, 8, 12}, "description": "hours, counted from at. Leave it out for once a day"},
				"days": map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}}, "description": "leave them out for every day"},
			}},
			"zone":  text("the time zone of the person, such as Europe/Berlin"),
			"event": map[string]any{"type": "string", "enum": events, "description": strings.TrimSuffix(said.String(), "; ")},
			"may":   map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": ways}},
		}}}
}

// proposes keeps an automation that an agent wants.
func (s *Server) proposes(args json.RawMessage, w who) (any, *rpcErr) {
	if s.Automations == nil {
		return nil, &rpcErr{Code: -32000, Message: "there are no automations here"}
	}
	var a struct {
		Name, Does, Zone, Event string
		Clock                   *automations.Clock
		May                     []automations.Kind
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	_, repo, not := s.ticketsOf(w)
	if not != nil {
		return nil, not
	}
	ctx, end := context.WithTimeout(context.Background(), 20*time.Second)
	defer end()
	v, err := s.Automations.Propose(ctx, automations.Automation{Name: a.Name, Does: a.Does, Project: runtime.RepoAddress(repo), May: a.May,
		When: automations.When{Clock: a.Clock, Event: automations.Event(a.Event), Zone: a.Zone}}, w.Name, s.rt.OrderOf(w.Caller).Person)
	if err != nil {
		code := -32000
		if errors.As(err, new(automations.ErrNo)) {
			code = -32602
		}
		return nil, &rpcErr{Code: code, Message: err.Error()}
	}
	s.changed(w, "automation_proposed", "proposed the automation %q, which waits for a person", v.Name)
	return map[string]any{"ok": true, "id": v.ID, "starts": v.Starts, "note": "It is off, and stands among the automations of the project. A person switches it on. Tell the person in one sentence what it is good for."}, nil
}

// toolsOf are those that a seat sees, of all.
func toolsOf(me runtime.Standing, all []map[string]any) []map[string]any {
	has := []map[string]any{}
	for _, t := range all {
		if name, _ := t["name"].(string); slices.Contains(me.Tools(), strings.TrimPrefix(name, "agenity.")) {
			has = append(has, t)
		}
	}
	if len(me.Tools()) == 0 {
		return has
	}
	return append(has, map[string]any{"name": "agenity.report", "description": "Say what came out of your task, exactly once, at the end. The kind \"nothing\" is for when there is nothing worth telling: then text is one line about what you looked at, and it stands only in the log.",
		"inputSchema": map[string]any{"type": "object", "required": []string{"kind", "text"}, "properties": map[string]any{
			"kind":    map[string]any{"type": "string", "enum": append(slices.Clone(me.Says()), string(automations.Nothing))},
			"title":   map[string]any{"type": "string", "description": "of a ticket or a page"},
			"text":    map[string]any{"type": "string", "description": "what is to be known, in short and plain sentences"},
			"choices": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "of a question, what there is to choose from"},
		}}})
}

// reports takes what came out of a run.
func (s *Server) reports(args json.RawMessage, w who) (any, *rpcErr) {
	var a runtime.Reported
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	if err := s.rt.Reports(w.Caller, a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: err.Error()}
	}
	return map[string]any{"ok": true, "note": "It is noted. You are done."}, nil
}

// stepOf is a call in one line for the log of a run.
func stepOf(tool string, args json.RawMessage) string {
	var a struct {
		Query, ID, Text string
		Number          int
	}
	_ = json.Unmarshal(args, &a)
	switch {
	case a.Number > 0:
		return fmt.Sprintf("%s #%d", tool, a.Number)
	case a.Query != "":
		return tool + " “" + a.Query + "”"
	}
	return strings.TrimSpace(tool + " " + a.ID + a.Text)
}
