package runtimehttp

import (
	"cmp"
	"net/http"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/ledger"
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
// burn-down and the velocity from that, so both are what stands at the Git server. Beside it are
// the days out of the log, where yesterday stays as it was; ?zone= says where a day ends.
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
		Series  *ledger.State       `json:"series,omitempty"` // each day as it was, out of the log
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
		var both sync.WaitGroup
		defer func() { // the log beside it, which asks the same server
			both.Wait()
			writeJSON(w, http.StatusOK, answer)
		}()
		both.Go(func() {
			if is, err := s.Scribe.State(r.Context(), repo, time.Now().In(zone(r))); err == nil && len(is.Days) > 0 {
				answer.Series = &is
			}
		})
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
		return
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
