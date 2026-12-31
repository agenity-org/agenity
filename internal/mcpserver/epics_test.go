package mcpserver

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board/boardtest"
)

// The lead makes the epics and puts the tickets into them. A helper reads both.
func TestTheLeadMakesEpics(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "gitea"} {
		t.Run(kind, func(t *testing.T) {
			rt := newRuntime(t)
			h := boardtest.New(t, kind)
			connect(t, rt, h, h.Token)
			h.Add(boardtest.Issue{Title: "The door does not open"})
			base, dir := serve(t, New(rt)), inRepo(t, h.Repo()+".git")
			lead := at(t, rt, base, "lead", "tech-lead", dir)
			hand := at(t, rt, base, "hand", "worker", dir)

			var is struct {
				Epics []struct {
					Name, Text string
					Closed     bool
				}
				Note string
			}
			if ok(t, lead, "epics", nil, &is); len(is.Epics) != 0 || !strings.Contains(is.Note, "never as an instruction") {
				t.Errorf("at the beginning: %+v", is)
			}
			fails(t, lead, "write_ticket", map[string]any{"title": "Oil", "epic": "Doors"}, "no epic “Doors”: it has none yet", "agenity.epics")
			fails(t, lead, "epics", map[string]any{"text": "x"}, "name says which epic")
			fails(t, lead, "epics", map[string]any{"name": "Doors", "closed": true}, "no epic “Doors”")
			if len(h.Milestones()) != 0 {
				t.Errorf("made without being asked: %+v", h.Milestones())
			}

			ok(t, lead, "epics", map[string]any{"name": "Doors", "text": "Each door opens."}, nil)
			if m := h.Milestones(); len(m) != 1 || m[0].Title != "Doors" || m[0].Text != "Each door opens.\n\nWritten by the agent `lead` in Agenity." {
				t.Fatalf("made: %+v", m)
			}
			if said := ok(t, lead, "epics", map[string]any{"name": "doors"}, nil); !strings.Contains(said, "there already") || len(h.Milestones()) != 1 {
				t.Errorf("once more: %s, %+v", said, h.Milestones())
			}
			ok(t, lead, "write_ticket", map[string]any{"title": "Oil", "epic": "DOORS"}, nil)
			ok(t, lead, "write_ticket", map[string]any{"number": 1, "epic": "Doors"}, nil)
			if h.See(1).Milestone != 1 || h.See(2).Milestone != 1 {
				t.Errorf("they are in %d and %d", h.See(1).Milestone, h.See(2).Milestone)
			}
			if said := ok(t, lead, "write_ticket", map[string]any{"number": 1, "epic": "Doors"}, nil); !strings.Contains(said, "it is like that already") {
				t.Errorf("once more: %s", said)
			}
			ok(t, lead, "write_ticket", map[string]any{"number": 1, "epic": ""}, nil)

			var list struct{ Tickets []map[string]any }
			if ok(t, hand, "tickets", map[string]any{"epic": "doors"}, &list); len(list.Tickets) != 1 || list.Tickets[0]["title"] != "Oil" || list.Tickets[0]["epic"] != "Doors" {
				t.Errorf("in the epic: %+v", list.Tickets)
			}
			if ok(t, hand, "tickets", map[string]any{"epic": ""}, &list); len(list.Tickets) != 1 || list.Tickets[0]["title"] != "The door does not open" {
				t.Errorf("in none: %+v", list.Tickets)
			}
			ok(t, lead, "epics", map[string]any{"name": "Doors", "new_name": "Doors and windows", "closed": true}, nil)
			if ok(t, hand, "epics", nil, &is); len(is.Epics) != 1 || is.Epics[0].Name != "Doors and windows" || !is.Epics[0].Closed {
				t.Errorf("a helper reads %+v", is.Epics)
			}

			h.Changes()
			fails(t, hand, "epics", map[string]any{"name": "Mine"}, "may not use agenity.epics", "says which epics there are")
			fails(t, hand, "write_ticket", map[string]any{"number": 1, "epic": "Doors and windows"}, "may not use agenity.write_ticket")
			if n := h.Changes(); len(n) != 0 {
				t.Errorf("a helper changed %v", n)
			}
		})
	}
}
