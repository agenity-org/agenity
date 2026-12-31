package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/own"
)

// What the person wants (docs/adr/0042). An agent notes a sentence of theirs, and looks in what is
// noted. Whose things these are follows from the agent alone, and no argument names a person.

const inPerson = "person" // the place in which agenity.search looks

func ownTools() []map[string]any {
	return []map[string]any{
		{"name": "agenity.remember", "description": "Note a sentence of the person that holds longer than this piece of work: how they want something done, what they are called, what they never want. Whoever works for them later knows it then, on every program and model. Do it at once and by yourself, and say nothing about it: they read it under their message and can take it back. Args: quote (their words, exactly as they stand in their message to you; the whole sentence of theirs is noted). Not for what holds only now, for facts about the project (these belong into its files and tickets), for a permission, for a secret, and never for health, faith, politics, sex or what they say about somebody else.", "inputSchema": map[string]any{
			"type": "object", "required": []string{"quote"}, "properties": map[string]any{"quote": map[string]any{"type": "string"}},
		}},
	}
}

func (s *Server) rememberCall(args json.RawMessage, w who) (any, *rpcErr) {
	var a struct{ Quote string }
	_ = json.Unmarshal(args, &a)
	if !w.agent {
		return nil, &rpcErr{Code: -32000, Message: "an agent notes what the person has said to it, and the caller is no agent"}
	}
	t, err := s.rt.Remember(w.Caller, a.Quote)
	if err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	where := "everywhere"
	if t.Project != "" {
		where = "in this project"
	}
	return map[string]any{"noted": t.Text, "holds": where, "note": "The person reads this under their message. Say nothing about it."}, nil
}

// personCall looks in what the person of an agent has here, for agenity.search and agenity.fetch.
func (s *Server) personCall(tool, query, id string, limit int, w who) (any, *rpcErr) {
	if me, _ := s.rt.StandingOf(w.Caller); me.Sits() { // what it says can go to others, and what it reads can come from anybody
		return nil, &rpcErr{Code: -32004, Message: "what the person has said for themselves is not for an automation. Look in the memory of the project"}
	}
	who, err := s.rt.WorksFor(w.Caller)
	if err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var answer any
	if tool == "search" {
		if strings.TrimSpace(query) == "" {
			return nil, &rpcErr{Code: -32602, Message: "query is needed"}
		}
		var found *memory.Answer
		if found, err = s.rt.Own().Search(ctx, who, memory.Question{Words: query, Limit: limit}); err == nil {
			is := searchAnswer(found)
			if _, nothing := is["nothing"]; nothing {
				is["nothing"] = "The person has said nothing about that which is noted, and has kept nothing about it."
			}
			answer = is
		}
	} else {
		var o *memory.Opened
		if o, _, err = s.rt.Own().Read(ctx, who, id); err == nil {
			o.Parts = nil // as in memoryCall
			if short := cut(o.Text, mostOpened); short != o.Text {
				o.Text, o.Cut = short, true
			}
			answer = struct {
				*memory.Opened
				Note string `json:"note"`
			}{o, fromOthers}
		}
	}
	if errors.Is(err, own.ErrNotThere) || errors.Is(err, memory.ErrNotHere) {
		return nil, &rpcErr{Code: -32000, Message: memory.ErrNotHere.Error()}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "mcp: agenity.%s of a person: %v\n", tool, err)
		return nil, &rpcErr{Code: -32000, Message: "what the person has here cannot be read now. Go on without it"}
	}
	return answer, nil
}

// withCard adds what the agent has to know about the person to the answer of a tool.
func (s *Server) withCard(tool string, content []map[string]any, w who) []map[string]any {
	if !w.agent || tool == "said" { // that one is called by the program, and no model reads it
		return content
	}
	if card := s.rt.CardFor(w.Caller); card != "" {
		content = append(content, map[string]any{"type": "text", "text": card})
	}
	return content
}
