package mcpserver

import (
	"context"
	"testing"

	"github.com/agenity-org/agenity/internal/board/boardtest"
)

// notDone says no to one ticket.
type notDone struct {
	Rounds
	ticket int
	asked  int
}

func (n *notDone) MayClose(_ context.Context, _ string, ticket int) string {
	n.asked++
	if ticket == n.ticket {
		return "Ticket #1 is not done: the round of feat/x (9f3c1ab0) is red at check: main.go:3: no."
	}
	return ""
}

func TestATicketWithARedRoundIsNotDoneByTheWordOfAnAgent(t *testing.T) {
	h := boardtest.New(t, "github")
	red, green := h.Add(boardtest.Issue{Title: "red"}), h.Add(boardtest.Issue{Title: "green"})
	rt := newRuntime(t)
	connect(t, rt, h, h.Token)
	s := New(rt)
	lead := at(t, rt, serve(t, s), "lead", "tech-lead", inRepo(t, h.Repo()+".git"))
	checks := &notDone{ticket: red.Number}
	s.Rounds = checks

	for _, args := range []map[string]any{{"closed": true}, {"column": "completed"}, {"closed": true, "comment": "all fine", "column": "uat"}} {
		args["number"] = red.Number
		fails(t, lead, "write_ticket", args, "Ticket #1 is not done", "red at check")
	}
	if is := h.See(red.Number); is.Closed || len(is.Comments) != 0 || len(is.Labels) != 0 {
		t.Errorf("something was changed all the same: %+v", is)
	}
	// All else goes on, and a ticket without a red round is closed.
	asked := checks.asked
	ok(t, lead, "write_ticket", map[string]any{"number": red.Number, "column": "in-progress", "comment": "at it"}, nil)
	if checks.asked != asked {
		t.Error("the rounds are asked for what closes nothing")
	}
	ok(t, lead, "write_ticket", map[string]any{"number": green.Number, "closed": true, "column": "completed"}, nil)
	if !h.See(green.Number).Closed {
		t.Error("a ticket without a red round stays open")
	}
	s.Rounds = nil
	ok(t, lead, "write_ticket", map[string]any{"number": red.Number, "closed": true}, nil)
}
