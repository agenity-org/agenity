package runtimehttp

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/agenity-org/agenity/internal/board"
)

// crewMember is an agent as its project sees it: what it is for there, and the ticket that it is on.
type crewMember struct {
	Name   string      `json:"name"`
	Team   string      `json:"team"`
	Roles  []string    `json:"roles"` // as a person reads them: "Frontend Developer"
	Ticket *homeTicket `json:"ticket,omitempty"`
}

// crew answers GET /api/v1/crew with the agents of all projects, also those that are quiet or stopped. The ticket is the one
// that Home names.
func (s *Server) crew(w http.ResponseWriter, r *http.Request) {
	if !s.keepsChats(w) {
		return
	}
	in, roles := s.whoIsWhere(), s.rt.NamesOfRoles()
	list := []crewMember{}
	var asks sync.WaitGroup
	var mu sync.Mutex
	for team, agents := range in {
		asks.Go(func() { // one of them can wait for its Git server
			of := s.crewOf(r.Context(), team, agents, roles)
			mu.Lock()
			defer mu.Unlock()
			list = append(list, of...)
		})
	}
	asks.Wait()
	slices.SortFunc(list, func(a, b crewMember) int {
		return cmp.Or(strings.Compare(a.Team, b.Team), strings.Compare(a.Name, b.Name))
	})
	writeJSON(w, http.StatusOK, map[string]any{"agents": list})
}

func (s *Server) crewOf(ctx context.Context, team string, agents []anAgent, roles map[string][]string) (all []crewMember) {
	var issues []board.Issue
	var holds map[int]string
	if repo := s.repoOfProject(agents, s.rt.Raci(team).Lead); repo != "" {
		known, _ := s.Scribe.Known(ctx, repo, false, s.rt.PersonsClock(s.who(ctx))) // a ticket that cannot be read now is not named
		issues, holds = known.Issues, s.rt.TicketHolders(repo)
	}
	for _, a := range agents {
		all = append(all, crewMember{Name: a.name, Team: team, Roles: append([]string{}, roles[a.name]...), Ticket: ticketOf(a.name, issues, holds)})
	}
	return all
}

// repoOfProject is the repository whose tickets a project works with: the lead has it first, else whoever does.
func (s *Server) repoOfProject(agents []anAgent, lead string) (repo string) {
	for _, is := range agents {
		if its := s.rt.TicketRepo(is.Standing); its != "" && (repo == "" || is.name == lead) {
			repo = its
		}
	}
	return repo
}

// ticketOf is the open ticket that an agent is on: of several the one that is in work.
func ticketOf(agent string, issues []board.Issue, holds map[int]string) (on *homeTicket) {
	for _, i := range issues {
		if holds[i.Number] == agent && !i.Closed && (on == nil || i.Column == "in-progress") {
			on = &homeTicket{i.Number, i.Title, i.URL}
		}
	}
	return on
}
