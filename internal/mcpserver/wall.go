package mcpserver

import (
	"fmt"

	"github.com/agenity-org/agenity/internal/runtime"
)

// The wall between projects (runtime.Reach, docs/adr/0014): what the tools that name another
// agent or a team name it for. refusal asks it for every call of an agent. A tool that names
// one and has no line here goes through the wall, and TestTheWallKnowsEveryTool says so. Each
// is named under the permission that a tool needs (docs/adr/0062): writes for rights.OrderWork,
// reads for rights.ReadHistory, sees and teams for rights.SeeProject.
type named struct{ writes, reads, sees, teams []string }

var wall = map[string]func(a asked) named{
	"send_to_session": func(a asked) named { return named{writes: []string{a.Name}} },
	"pause":           func(a asked) named { return named{writes: []string{a.Name}} },
	"stop_session":    func(a asked) named { return named{writes: []string{a.Name}} },
	"note":            func(a asked) named { return named{writes: []string{a.Target}} },
	"set_review_axis": func(a asked) named { return named{writes: []string{a.Target}} },
	"write_ticket":    func(a asked) named { return named{writes: []string{a.Agent}} },
	"prove":           func(a asked) named { return named{writes: []string{a.By}} },
	"change_checks":   func(a asked) named { return named{writes: []string{a.By}} },
	"spawn":           func(a asked) named { return named{writes: []string{a.Name}, teams: []string{a.Team}} },
	"spawn_worker":    func(a asked) named { return named{writes: []string{a.Name}} },
	"assign":          func(a asked) named { return named{writes: []string{a.Name}, teams: []string{a.Team}} },
	"join_team":       func(a asked) named { return named{writes: []string{a.Agent}, teams: []string{a.Team}} },
	"leave_team":      func(a asked) named { return named{writes: []string{a.Agent}, teams: []string{a.Team}} },

	"read_pane":        func(a asked) named { return named{reads: []string{a.Name}} },
	"peer_status":      func(a asked) named { return named{sees: []string{a.Name}} },
	"get_peer_card":    func(a asked) named { return named{sees: []string{a.Name}} },
	"list_reviews":     func(a asked) named { return named{sees: []string{a.Target}} },
	"list_memberships": func(a asked) named { return named{sees: []string{a.Agent}, teams: []string{a.Team}} },
	"list_peers":       func(a asked) named { return named{teams: []string{a.Team}} },
	"read_canon":       func(a asked) named { return named{teams: []string{a.Team}} },
}

// reach is whom the caller may see and write to.
func (s *Server) reach(w who) runtime.Reach {
	if !w.agent { // whoever has the token of the daemon
		return s.rt.ReachOfPerson("")
	}
	return s.rt.ReachOf(w.Caller)
}

// behindTheWall says what a call names of another project, "" when nothing.
func (s *Server) behindTheWall(tool string, a asked, w who) string {
	asks := wall[tool]
	if asks == nil {
		return ""
	}
	of, reach := asks(a), s.reach(w)
	for _, name := range of.writes {
		switch {
		case reach.OnlyLooks(name):
			return fmt.Sprintf("the person for whom you work looks at the project of %q, and orders no work there", name)
		case !reach.Writes(name):
			return fmt.Sprintf("%q works on another project", name)
		}
	}
	for _, name := range of.reads {
		if !reach.Reads(name) {
			return fmt.Sprintf("%q works on another project", name)
		}
	}
	for _, name := range of.sees {
		if !reach.Sees(name) {
			return fmt.Sprintf("%q works on another project", name)
		}
	}
	for _, name := range of.teams {
		if !reach.SeesTeam(name) {
			return fmt.Sprintf("the team %q works on another project", name)
		}
	}
	return ""
}
