package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/project"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The projects on which other Agenities work too (internal/project). Their people are in
// agenity.list as name@project, and agenity.send_to_session writes to them.

// SetProjects gives the server the projects, nil when there can be none.
func (s *Server) SetProjects(p *project.Projects) { s.projects = p }

func projectTool() map[string]any {
	text := map[string]any{"type": "string"}
	return map[string]any{"name": "agenity.project_ticket", "description": "A ticket of a project on which several Agenities work; agenity.list shows their people as name@project. When another Agenity leads the project: do 'take' asks for a ticket with the label " + board.Free + " and says where to push the work, 'hand_in' opens the pull request with the Git account of your person once the branch is pushed, 'give_back' gives the ticket up. When you lead the project: 'accept' merges the pull request as it was at the commit that you have looked at, into the branch that you were told, and closes the ticket, 'send_back' says in text what is missing, 'free' takes the ticket back from the one who has it. To let others take a ticket of yours, use agenity.write_ticket with free. Args: do, number, project (its name, needed only when you are in more than one), branch (for hand_in, ticket-<number> when left out), commit (for accept: the whole one, all 40 characters) and into (for accept: the branch), both as the message about the work names them, text (goes to the other side). A ticket that nobody says a word about is free again after a while, so write to the lead how it goes.", "inputSchema": map[string]any{
		"type": "object", "required": []string{"do", "number"},
		"properties": map[string]any{
			"do":     map[string]any{"type": "string", "enum": []string{"take", "hand_in", "give_back", "accept", "send_back", "free"}},
			"number": map[string]any{"type": "integer"}, "project": text, "branch": text, "commit": text, "into": text, "text": text,
		},
	}}
}

func (s *Server) writer(w who) project.Writer {
	if !w.agent {
		return project.Writer{}
	}
	me, _ := s.rt.StandingOf(w.Caller)
	return project.Writer{Agent: w.Name, Teams: me.Teams}
}

// peers are the people of other Agenities in the projects of a caller, for agenity.list.
func (s *Server) peers(w who) (all []map[string]any) {
	if s.projects == nil {
		return nil
	}
	for _, p := range s.projects.Peers(s.writer(w)) {
		all = append(all, map[string]any{"name": p.Name, "agent": "another Agenity", "project": p.Project, "leads_the_project": p.Lead, "there_now": p.Here, "external": true})
	}
	return all
}

// sendToProject writes to somebody in a project. is says whether there is one with this name.
func (s *Server) sendToProject(w who, to, text string) (result map[string]any, is bool, no *rpcErr) {
	if _, only := s.rt.OnlyFor(w.Name); only && strings.Contains(to, "@") {
		return nil, true, &rpcErr{Code: -32000, Message: "you have read documents that not everybody may open, so nothing that you write goes to another Agenity. Tell your person with agenity.alert_human what it needs to know, and they decide"}
	}
	if s.projects == nil {
		return nil, false, nil
	}
	waits, is, err := s.projects.Send(s.writer(w), to, strings.TrimRight(text, "\r\n"))
	if err != nil {
		return nil, is, &rpcErr{Code: -32000, Message: err.Error()}
	}
	result = map[string]any{"ok": true}
	if waits {
		result["note"] = "Their Agenity is not there at the moment. They get the message by itself when it is back. Do not send it again."
	}
	return result, is, nil
}

func (s *Server) projectTicket(args json.RawMessage, w who) (any, *rpcErr) {
	var a struct {
		Do, Project, Branch, Commit, Into, Text string
		Number                                  int
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	if a.Number < 1 {
		return nil, &rpcErr{Code: -32602, Message: "number is needed"}
	}
	if s.projects == nil {
		return nil, &rpcErr{Code: -32000, Message: "there are no projects here"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	by := s.writer(w)
	var result any = map[string]any{"ok": true}
	var err error
	switch a.Do {
	case "take":
		result, err = s.projects.Take(ctx, by, a.Project, a.Number)
	case "hand_in":
		var p board.Pull
		if p, err = s.projects.HandIn(ctx, by, a.Project, a.Number, a.Branch, a.Text); err == nil {
			result = map[string]any{"ok": true, "pull_request": p.Number, "url": p.URL, "commit": p.Commit, "note": "The lead hears it. You get a message when they have looked at it."}
		}
	case "give_back":
		err = s.projects.GiveBack(by, a.Project, a.Number, a.Text)
	case "accept":
		err = s.projects.Accept(ctx, by, a.Project, a.Number, a.Commit, a.Into, a.Text)
	case "send_back":
		err = s.projects.SendBack(ctx, by, a.Project, a.Number, a.Text)
	case "free":
		err = s.projects.Release(by, a.Project, a.Number, a.Text)
	default:
		return nil, &rpcErr{Code: -32602, Message: "do is one of take, hand_in, give_back, accept, send_back, free"}
	}
	if err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	s.changed(w, "project_ticket", "%s: ticket #%d", a.Do, a.Number)
	return result, nil
}

// giveTicket gives a ticket to an agent here, unless somebody of another Agenity has it.
func (s *Server) giveTicket(agent string, t runtime.Ticket) error {
	give := func() error { return s.rt.GiveTicket(agent, t) }
	if s.projects == nil {
		return give()
	}
	return s.projects.Keep(t.Repo, t.Number, give)
}

// holders are all who have tickets of a repository: agents here, and members of a project.
func (s *Server) holders(repo string) map[int]string {
	who := s.rt.TicketHolders(repo)
	if s.projects != nil {
		for number, name := range s.projects.Holders(repo) {
			if who[number] == "" {
				who[number] = name
			}
		}
	}
	return who
}

// mayChangeHands says why a ticket cannot go to an agent here, or to nobody so that others
// can take it.
func (s *Server) mayChangeHands(t runtime.Ticket, to string) error {
	if name := s.rt.TicketHolders(t.Repo)[t.Number]; name != "" && to == "" {
		return fmt.Errorf("the agent %q has ticket #%d, so nobody else can take it. Stop that agent first", name, t.Number)
	}
	if s.projects != nil {
		return s.projects.Keep(t.Repo, t.Number, func() error { return nil })
	}
	return nil
}
