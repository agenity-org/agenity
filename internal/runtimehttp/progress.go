package runtimehttp

import (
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

// teamProgress answers GET /api/v1/teams/{name}/progress: the tickets of the project's repository
// as its Git server showed them last, what the work has cost, and what was left undone. How far the
// project is stands in /course; phones of before that count it from these tickets.
func (s *Server) teamProgress(w http.ResponseWriter, r *http.Request, team string) {
	repo, names, unknown := s.repoOf(team)
	in := map[string]bool{}
	for _, name := range names {
		in[name] = true
	}
	answer := struct {
		Repo    string              `json:"repo,omitempty"`
		Server  string              `json:"server,omitempty"`
		Tickets []progressTicket    `json:"tickets"`
		Error   string              `json:"error,omitempty"`
		Agents  []runtime.AgentCost `json:"agents"`
		Undone  []string            `json:"undone,omitempty"` // see runtime.Undone
		Checks  *checks.Shown       `json:"checks,omitempty"` // of the repository, after each push
	}{Repo: repo, Tickets: []progressTicket{}, Agents: []runtime.AgentCost{}, Undone: s.rt.Undone(r.Context(), names)}
	for _, a := range s.rt.Economy(runtime.Everybody(), nil).Agents {
		if in[a.Name] {
			answer.Agents = append(answer.Agents, a)
		}
	}
	if unknown != nil {
		answer.Error = plain(unknown)
	}
	if repo != "" && s.Rounds != nil {
		its := s.Rounds.Show(repo)
		answer.Checks = &its
	}
	if repo != "" {
		if b, err := board.Open(s.rt.StateDir(), repo); err == nil {
			answer.Server = b.Server
		}
		is, err := s.Scribe.Known(r.Context(), repo, true, time.Now())
		for _, i := range is.Issues {
			answer.Tickets = append(answer.Tickets, progressTicket{i.Number, i.Title, i.URL, i.Points, i.Column, i.Created, i.Ended, i.Dropped})
		}
		if err != nil {
			answer.Error = "The tickets cannot be read now."
		} else if len(is.Issues) == 0 { // the costs are there all the same
			answer.Error = is.Said
		}
	}
	writeJSON(w, http.StatusOK, answer)
}

// zone is where the person is whose days the page shows ("Europe/Paris"), else where the daemon is.
func zone(r *http.Request) *time.Location {
	if name := r.URL.Query().Get("zone"); name != "" {
		if at, err := time.LoadLocation(name); err == nil {
			return at
		}
	}
	return time.Local
}
