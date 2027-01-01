package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Epics are what several tickets are together: the milestones of the repository (docs/adr/0067).

const mostEpicLines = 600 // characters of its text in a list

func epicsTool() map[string]any {
	text := map[string]any{"type": "string"}
	return map[string]any{"name": "agenity.epics", "description": "The epics of the repository that you work in: what several tickets are together, each with how many of them are proven. At the Git server they are its milestones. Without name it lists them. With name, for whoever leads: it makes the epic of that name, or changes the one that there is. Args: name (as a person would call it, in a few words), text (what a person has when it is done, one or two sentences), new_name, closed (true when nothing more comes into it, false opens it again). A ticket goes into an epic with agenity.write_ticket (epic), and there is nothing below a ticket. " + fromOthers, "inputSchema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name": text, "text": text, "new_name": text, "closed": map[string]any{"type": "boolean"},
		},
	}}
}

// mayEpics lets everybody of a team read them, and changes one only for whoever may make tickets.
func mayEpics(s *Server, me runtime.Standing, a asked) no {
	if a.Name == "" || me.Leads() || me.Answers("scrum-master", "product-owner") {
		return inATeam(s, me, a)
	}
	return no{why: names(leading) + " says which epics there are"}
}

func (s *Server) epicsCall(args json.RawMessage, w who) (any, *rpcErr) {
	var a struct {
		Name    string
		NewName string `json:"new_name"`
		Text    *string
		Closed  *bool
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	if a.Name = strings.TrimSpace(a.Name); a.Name == "" && (a.NewName != "" || a.Text != nil || a.Closed != nil) {
		return nil, &rpcErr{Code: -32602, Message: "name says which epic is to be made or changed"}
	}
	_, repo, no := s.ticketsOf(w)
	if no != nil {
		return nil, no
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	b, err := board.OpenForAgent(s.rt.StateDir(), repo)
	if err != nil {
		return nil, notNow(err)
	}
	all, err := b.Epics(ctx)
	if err != nil {
		return nil, notNow(err)
	}
	if a.Name == "" {
		return s.epicList(ctx, repo, all), nil
	}
	is, there := board.EpicOf(all, a.Name)
	to, did := board.EpicChange{Closed: a.Closed}, "changed"
	switch {
	case !there && (a.NewName != "" || a.Closed != nil):
		return nil, noEpic(a.Name, all)
	case !there:
		to.Name, did = &a.Name, "made"
	case a.NewName != "":
		to.Name = &a.NewName
	}
	if a.Text != nil {
		said := signed(*a.Text, w)
		to.Text = &said
	}
	if there && to == (board.EpicChange{}) {
		return map[string]any{"name": is.Name, "url": is.URL, "did": "nothing, it is there already"}, nil
	}
	e, err := b.WriteEpic(ctx, is.Number, to)
	if err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	s.Scribe.KnowsEpic(repo, e)
	s.changed(w, "ticket_changed", "%s: the epic “%s” in %s", did, e.Name, repo)
	return map[string]any{"name": e.Name, "url": e.URL, "did": did}, nil
}

func (s *Server) epicList(ctx context.Context, repo string, all []board.Epic) map[string]any {
	type row struct {
		Name   string `json:"name"`
		Text   string `json:"text,omitempty"`
		Closed bool   `json:"closed,omitempty"`
		*sums
		URL string `json:"url,omitempty"`
	}
	known := map[int]*sums{}
	if s.Scribe != nil {
		if table, err := s.Scribe.Table(ctx, repo, false); err == nil { // else the names have to do
			for _, e := range table.Epics {
				known[e.Number] = &sums{Tickets: e.Tickets, Points: e.Points}
				for _, p := range e.Parts {
					if p.ID == ledger.IsProven {
						known[e.Number].Proven, known[e.Number].ProvenPoints = p.Tickets, p.Points
					}
				}
			}
		}
	}
	rows := []row{}
	for _, e := range all {
		rows = append(rows, row{Name: e.Name, Text: cut(e.Text, mostEpicLines), Closed: e.Closed, sums: known[e.Number], URL: e.URL})
	}
	return map[string]any{"repository": repo, "epics": rows, "note": fromOthers}
}

type sums struct {
	Tickets      int `json:"tickets"`
	Proven       int `json:"proven"`
	Points       int `json:"points"`
	ProvenPoints int `json:"proven_points"`
}

// noEpic says which ones there are.
func noEpic(name string, all []board.Epic) *rpcErr {
	var open []string
	for _, e := range all {
		if !e.Closed && len(open) < 30 {
			open = append(open, "“"+e.Name+"”")
		}
	}
	has := "it has none yet"
	if len(open) > 0 {
		has = "it has " + strings.Join(open, ", ")
	}
	return &rpcErr{Code: -32000, Message: fmt.Sprintf("this repository has no epic “%s”: %s. Whoever leads makes one with agenity.epics (name). Nothing was changed", name, has)}
}
