package delivery

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/forge/forgetest"
)

// gitServer is a stand-in for the tickets and statuses of a Git server.
type gitServer struct {
	mu       sync.Mutex
	name     string
	tickets  []string // title, a line end, and the text
	points   []int
	kinds    []string // their types
	comments []string // "7 text"
	statuses []string // "commit state sentence"
	guarded  []string // "main true"
	down     error
}

func (g *gitServer) Name(string) (string, error) { return g.name, nil }

func (g *gitServer) Untouched(context.Context, string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.tickets) == 0, g.down
}

func (g *gitServer) Ticket(_ context.Context, _, title, text, kind string, points int) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.down != nil {
		return 0, g.down
	}
	g.tickets, g.points, g.kinds = append(g.tickets, title+"\n"+text), append(g.points, points), append(g.kinds, kind)
	return len(g.tickets), nil
}

func (g *gitServer) Comment(_ context.Context, _ string, ticket int, text string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.comments = append(g.comments, fmt.Sprint(ticket, " ", text))
	return g.down
}

func (g *gitServer) Say(_ context.Context, _, commit, state, sentence string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.statuses = append(g.statuses, commit+" "+state+" "+sentence)
	return g.down
}

func (g *gitServer) Guard(_ context.Context, _, main string, green bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.guarded = append(g.guarded, fmt.Sprint(main, " ", green))
	return g.down
}

func TestTheFirstTicket(t *testing.T) {
	forgetest.Needs(t, "gitlab")
	for server, want := range map[string]string{"GitHub": "`\nagenity commands web", "GitLab at git.example.org": "agenity commands --gitlab web"} {
		g := &gitServer{name: server}
		number, err := firstTicket(t.Context(), g, "https://git.example.org/ada/shop")
		if err != nil || number != 1 || len(g.tickets) != 1 {
			t.Fatalf("%s: %d, %v, %q", server, number, err, g.tickets)
		}
		if !strings.HasPrefix(g.tickets[0], LineTitle+"\n") || !strings.Contains(g.tickets[0], want) || !strings.Contains(g.tickets[0], "**The check:**") || !strings.Contains(g.tickets[0], "\n**Why this comes first:** ") ||
			board.ProvenWhen(g.tickets[0]) == "" || g.points[0] == 0 {
			t.Errorf("%s: %d points, %s", server, g.points[0], g.tickets[0])
		}
		if number, err := firstTicket(t.Context(), g, "https://git.example.org/ada/shop"); number != 0 || err != nil || len(g.tickets) != 1 {
			t.Errorf("%s: a project with tickets got another one: %d, %v", server, number, err)
		}
	}
	if _, err := firstTicket(t.Context(), &gitServer{name: "GitHub", down: errors.New("down")}, "x"); err == nil {
		t.Error("nobody hears that the server is down")
	}
}
