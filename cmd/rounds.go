package cmd

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/runtime"
)

// openRounds opens the rounds of the projects. It is nil when they are switched off or their state
// cannot be read; the agents work without them then. listens are the addresses of Agenity here.
func openRounds(rt *runtime.Runtime, tell func(agent, text string) error, stateDir string, listens ...string) *delivery.Rounds {
	if os.Getenv("CHEPHERD_ROUNDS") == "off" { // AGENITY_ROUNDS
		return nil
	}
	self, err := os.Executable()
	if err != nil {
		self = os.Args[0]
	}
	dir := filepath.Join(stateDir, "rounds")
	boxes, noBox := rt.Boxes()
	var computer delivery.Computer
	if boxes != nil {
		computer = boxes
	}
	r, err := delivery.New(delivery.Options{
		Computer: computer, NoComputer: noBox,
		Dir: dir, Self: []string{self}, Mise: &delivery.Mise{Dir: filepath.Join(dir, "mise")},
		Server: board.Rounds{StateDir: stateDir}, Agents: roundAgents{rt, tell}, Git: roundGit{rt}, Log: roundLog{rt},
		Ports: func() []int { return portsHere(append(slices.Clone(listens), rt.BuiltInGit())...) },
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: Agenity checks no work of its agents: %v\n", err)
		return nil
	}
	return r
}

// portsHere are the ports of those addresses that are on this computer: "127.0.0.1:9090", ":8080"
// or "http://localhost:3000".
func portsHere(addresses ...string) (ports []int) {
	for _, address := range addresses {
		if u, err := url.Parse(address); err == nil && u.Host != "" {
			if ip := net.ParseIP(u.Hostname()); u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
				continue
			}
			address = u.Host
		}
		if _, port, err := net.SplitHostPort(address); err == nil {
			if n, err := strconv.Atoi(port); err == nil && n > 0 && !slices.Contains(ports, n) {
				ports = append(ports, n)
			}
		}
	}
	return ports
}

// roundAgents are the agents of this Agenity for the rounds.
type roundAgents struct {
	rt   *runtime.Runtime
	tell func(agent, text string) error
}

func (a roundAgents) Repos() []string { return a.rt.ReposInWork() }

func (a roundAgents) Pushed(ctx context.Context, repo, branch, commit string) (delivery.Pusher, bool, error) {
	name, line, err := a.rt.WhoPushed(ctx, repo, branch, commit, delivery.CommandsFile)
	return delivery.Pusher{Agent: name, Line: line}, name != "", err
}

func (a roundAgents) Tickets(agent, repo string) []int { return a.rt.TicketsIn(agent, repo) }
func (a roundAgents) Lead(agent string) string         { return a.rt.LeadOf(agent) }
func (a roundAgents) Tell(agent, text string) error    { return a.tell(agent, text) }
func (a roundAgents) Contained() bool                  { return a.rt.AgentsAreContained() }

// Person is a quiet line in the talk with the team: Agenity itself says it, and no agent.
func (a roundAgents) Person(agent, text string) {
	a.rt.HumanInbox(cmp.Or(a.rt.LeadOf(agent), agent), "[shift] "+text)
}

type roundGit struct{ rt *runtime.Runtime }

func (g roundGit) Heads(ctx context.Context, repo string) (map[string]string, string, error) {
	return g.rt.BranchesOf(ctx, repo)
}

func (g roundGit) Fetch(ctx context.Context, repo, into string, branches ...string) error {
	return g.rt.FetchBranches(ctx, repo, into, branches...)
}

// roundLog writes how a round ended to the events of the runtime, with its words, and to the one
// log of the project, without them. A round that Agenity could not run says nothing about the work.
type roundLog struct{ rt *runtime.Runtime }

func (l roundLog) Event(e delivery.Event) {
	meta := map[string]any{"repo": e.Repo}
	for k, v := range e.Facts {
		meta[k] = v
	}
	if e.Ticket > 0 {
		meta["ticket"] = e.Ticket
	}
	l.rt.RecordEvent(runtime.Event{Kind: e.Kind, Actor: e.Agent, Body: e.Words, Meta: meta})
	switch e.Kind {
	case "round." + delivery.Green:
		l.rt.Checked(e.Agent, e.Repo, e.Ticket, "")
	case "round." + delivery.Red:
		step, _ := e.Facts["step"].(string)
		l.rt.Checked(e.Agent, e.Repo, e.Ticket, cmp.Or(step, "check"))
	}
}
