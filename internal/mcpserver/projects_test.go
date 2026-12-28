package mcpserver

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/project"
	"github.com/agenity-org/agenity/internal/runtime"
)

// alone is an Agenity of whose projects nobody else is a member. Two of them, with a hub, are
// in internal/e2e.
type alone struct{ rt *runtime.Runtime }

func (alone) Lead(string) (string, bool)                                 { return "", false }
func (alone) Tell(context.Context, string, string, string, string) error { return nil }
func (alone) Record(string, string, string)                              {}
func (a alone) Holder(repo string, number int) string                    { return a.rt.TicketHolders(repo)[number] }

// The lead of a project says which ticket others may take, and never one that somebody has.
func TestALeadLetsOthersTakeATicket(t *testing.T) {
	rt, h := newRuntime(t), boardtest.New(t, "gitea")
	connect(t, rt, h, h.Token)
	h.Add(boardtest.Issue{Title: "The door creaks", Text: "Oil it.\n\nWritten by the agent `hand` in Agenity."})
	projects, err := project.New(project.Options{Dir: t.TempDir(), Here: alone{rt}, Board: func(repo string) (*board.Board, error) { return board.Open(rt.StateDir(), repo) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(projects.Close)
	if _, err := projects.Create("shop", h.Repo(), "crew", "ada", true); err != nil {
		t.Fatal(err)
	}
	s := New(rt)
	base, dir := serve(t, s), inRepo(t, h.Repo()+".git")
	lead, hand := at(t, rt, base, "lead", "tech-lead", dir), at(t, rt, base, "hand", "worker", dir)

	fails(t, lead, "project_ticket", map[string]any{"do": "take", "number": 1}, "there are no projects here")
	s.SetProjects(projects)
	free := func(want bool) {
		t.Helper()
		if i := h.See(1); slices.Contains(i.Labels, board.Free) != want {
			t.Errorf("free to take: want %v: %+v", want, i)
		}
	}

	ok(t, lead, "write_ticket", map[string]any{"number": 1, "free": true, "hours": 48}, nil)
	free(true)
	if i := h.See(1); i.Text != "Oil it.\n\nGiven back after 48 hours without a word.\n\nWritten by the agent `lead` in Agenity." {
		t.Errorf("the text: %q", i.Text)
	}
	h.Changes()
	if got := ok(t, lead, "write_ticket", map[string]any{"number": 1, "free": true}, nil); !strings.Contains(got, "like that already") || len(h.Changes()) != 0 {
		t.Errorf("the same once more: %s", got)
	}
	ok(t, lead, "write_ticket", map[string]any{"number": 1, "free": false}, nil)
	free(false)

	// Whoever gets it here takes it away from the others, and it does not go to both.
	ok(t, lead, "write_ticket", map[string]any{"number": 1, "free": true}, nil)
	ok(t, lead, "write_ticket", map[string]any{"number": 1, "agent": "hand"}, nil)
	free(false)
	h.Changes()
	fails(t, lead, "write_ticket", map[string]any{"number": 1, "free": true}, "has ticket #1, so nobody else can take it")
	fails(t, lead, "write_ticket", map[string]any{"number": 1, "free": true, "agent": "hand"}, "either free to take")
	fails(t, lead, "write_ticket", map[string]any{"number": 1, "hours": 999}, "from 1 to 336")
	fails(t, hand, "write_ticket", map[string]any{"number": 1, "free": true}, "says who has a ticket")
	fails(t, hand, "write_ticket", map[string]any{"number": 1, "hours": 300}, "says who has a ticket")
	if asked := h.Changes(); len(asked) != 0 {
		t.Errorf("a refusal asked the server for %q", asked)
	}
	var made struct{ Number int }
	ok(t, lead, "write_ticket", map[string]any{"title": "Paint it", "text": "Green.", "free": true, "hours": 5}, &made)
	if i := h.See(made.Number); !slices.Contains(i.Labels, board.Free) || !strings.Contains(i.Text, "after 5 hours without") {
		t.Errorf("a new one: %+v", i)
	}

	// What is done with a ticket of a project is for those who lead, and says what is wrong.
	fails(t, hand, "project_ticket", map[string]any{"do": "accept", "number": 1}, "may not use agenity.project_ticket")
	fails(t, lead, "project_ticket", map[string]any{"do": "accept"}, "number is needed")
	fails(t, lead, "project_ticket", map[string]any{"do": "eat", "number": 1}, "do is one of")
	fails(t, lead, "project_ticket", map[string]any{"do": "take", "number": 1}, "project")
	fails(t, lead, "project_ticket", map[string]any{"do": "accept", "number": 1, "commit": "abcdef1", "into": "main"}, "the whole commit")
	whole := strings.Repeat("abcdef12", 5)
	fails(t, lead, "project_ticket", map[string]any{"do": "accept", "number": 1, "commit": whole}, "the branch that the work goes into")
	fails(t, lead, "project_ticket", map[string]any{"do": "accept", "number": 1, "commit": whole, "into": "main"}, "Nobody")
	fails(t, lead, "send_to_session", map[string]any{"name": "eve@shop", "body": "x"}, "Nobody in the project")
}
