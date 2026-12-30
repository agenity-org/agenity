package runtimehttp

import (
	"cmp"
	"net/http"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/runtime"
)

// progressTicket is a ticket as the charts of a project need it.
type progressTicket struct {
	Number  int        `json:"number"`
	Title   string     `json:"title"`
	URL     string     `json:"url,omitempty"`
	Points  int        `json:"points,omitempty"`
	Column  string     `json:"column"`
	Created time.Time  `json:"created"`
	Closed  *time.Time `json:"closed_at,omitempty"`
	Dropped bool       `json:"dropped,omitempty"`
}

// teamProgress answers GET /api/v1/teams/{name}/progress: the tickets of the project's
// repository with their points and times, and what the work has cost. The page draws the
// burn-down and the velocity from that, so both are what stands at the Git server.
func (s *Server) teamProgress(w http.ResponseWriter, r *http.Request, team string) {
	who := s.rt.Raci(team)
	in, repo := map[string]bool{}, ""
	var names []string
	for _, a := range who.Who[1:] {
		in[a.Name] = true
		names = append(names, a.Name)
		if is, runs := s.rt.Standing(a.Name); runs && repo == "" { // the lead is the first
			repo = s.rt.TicketRepo(is)
		}
	}
	answer := struct {
		Repo    string              `json:"repo,omitempty"`
		Server  string              `json:"server,omitempty"`
		Tickets []progressTicket    `json:"tickets"`
		More    bool                `json:"more,omitempty"` // there are older ones than these
		Error   string              `json:"error,omitempty"`
		Agents  []runtime.AgentCost `json:"agents"`
		Undone  []string            `json:"undone,omitempty"` // see runtime.Undone
		Checks  *checks.Shown       `json:"checks,omitempty"` // of the repository, after each push
	}{Repo: repo, Tickets: []progressTicket{}, Agents: []runtime.AgentCost{}, Undone: s.rt.Undone(r.Context(), names)}
	for _, a := range s.rt.Economy(runtime.Everybody()).Agents {
		if in[a.Name] {
			answer.Agents = append(answer.Agents, a)
		}
	}
	if repo != "" && s.Rounds != nil {
		its := s.Rounds.Show(repo)
		answer.Checks = &its
	}
	if repo != "" {
		b, err := board.Open(s.rt.StateDir(), repo)
		if err == nil {
			var found []board.Issue
			answer.Server = b.Server
			found, answer.More, err = b.List(r.Context(), "all")
			for _, i := range found {
				answer.Tickets = append(answer.Tickets, progressTicket{i.Number, i.Title, i.URL, i.Points, i.Column, i.Created, i.Ended, i.Dropped})
			}
		}
		if err != nil { // the costs are there all the same
			answer.Error = cmp.Or(err.Error(), "The tickets cannot be read now.")
		}
	}
	writeJSON(w, http.StatusOK, answer)
}
