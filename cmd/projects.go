package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/project"
	"github.com/agenity-org/agenity/internal/rooms"
	"github.com/agenity-org/agenity/internal/runtime"
)

// hubFromStart is the hub without a flag, where Agenities find each other. It cannot read what they say to each other.
// Whoever sets the variable to nothing has none, and without the variable it is the one that a connector names.
func hubFromStart() string {
	if hub, set := os.LookupEnv("CHEPHERD_HUB_URL"); set {
		return hub
	}
	return connectors.Here.Settings().Hub
}

// openProjects opens the projects that this Agenity shares with others. home is how a hub
// knows it that lets only some of them in, "" for one that asks nobody for it. front and address
// are where others come straight to this Agenity, if they can.
func openProjects(rt *runtime.Runtime, to a2a.Deliverer, tasks persistence.TaskRepository, stateDir, hub, home string, front *rooms.Front, address string) (*project.Projects, error) {
	if hub != "" {
		if err := rooms.CheckHub(hub); err != nil {
			return nil, fmt.Errorf("--hub-url: %w", err)
		}
	}
	p, err := project.New(project.Options{
		Limits: rt.LimitAt,
		Dir:    filepath.Join(stateDir, "projects"), Hub: hub, Home: home, Here: here{rt, to, tasks},
		Front: front, Address: address,
		Board: func(repo string) (*board.Board, error) { return board.Open(stateDir, repo) },
	})
	if err != nil {
		// The agents of this Agenity go on without the others.
		fmt.Fprintf(os.Stderr, "warning: the projects with other Agenities are off: %v\n", err)
		return nil, nil
	}
	return p, nil
}

// here is this Agenity for its projects.
type here struct {
	rt    *runtime.Runtime
	to    a2a.Deliverer
	tasks persistence.TaskRepository
}

// Lead is the orchestrator that is the longest in the team.
func (h here) Lead(team string) (name string, runs bool) {
	var first *runtime.SessionInfo
	in := h.rt.ListMemberships("", team)
	for _, one := range h.rt.List() {
		leads := one.Team == team && runtime.KindOf(one.Role) == runtime.RoleMemberOrchestrator ||
			slices.ContainsFunc(in, func(m *runtime.Membership) bool {
				return m.AgentName == one.Name && runtime.KindOf(runtime.Role(m.Role)) == runtime.RoleMemberOrchestrator
			})
		if leads && (first == nil || one.CreatedAt.Before(first.CreatedAt)) {
			first = one
		}
	}
	if first == nil {
		return "", false
	}
	return first.Name, true
}

// Tell gives an agent a message as one from another agent. The task has the id of the message,
// so one that the agent has is not there a second time.
func (h here) Tell(ctx context.Context, agent, id, from, text string) error {
	if had, err := h.tasks.Get(ctx, id); err == nil && had != nil && had.State != string(a2a.TaskStateWorking) && had.State != string(a2a.TaskStateFailed) {
		return nil
	}
	_, err := h.to.Deliver(ctx, a2a.Message{Role: "user", Kind: "message", ContextID: agent, TaskID: id, From: from, Parts: []a2a.Part{{Kind: "text", Text: text}}})
	return err
}

func (h here) Record(team, kind, actor, text string) {
	h.rt.RecordEvent(runtime.Event{Kind: kind, Actor: actor, Body: text, Meta: map[string]any{"team": team}})
	if kind == project.Wished { // the person has to decide
		h.rt.HumanInbox(actor, text)
	}
}

func (h here) Holder(repo string, number int) string { return h.rt.TicketHolders(repo)[number] }
