package cmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/colleague"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/runtime"
)

// agentsOfOthers runs them on an agent that belongs to others, over A2A.
type agentsOfOthers struct {
	client *http.Client
	key    func(automation string) string // that opens the agent of an automation, "" when there is none
	each   time.Duration                  // the first wait between two looks
	// keeps puts what such an agent has made for a run into the library of the project, and returns what became of it, in words.
	keeps func(ctx context.Context, j automations.Job, from string, made []colleague.Made) []string
}

// asksAnother is a task there.
type asksAnother struct {
	agentsOfOthers
	agent *colleague.Agent
	job   automations.Job
}

func (o agentsOfOthers) Begin(ctx context.Context, j automations.Job) (automations.Worker, error) {
	agent, err := o.find(ctx, j.Automation)
	if err != nil {
		return nil, err
	}
	return &asksAnother{o, agent, j}, nil
}

// find looks for it with the key that the owner of the automation gave, else with the account of the connector whose agent
// it is. One of a connector that is switched off gets no work with either.
func (o agentsOfOthers) find(ctx context.Context, a automations.Automation) (*colleague.Agent, error) {
	card, key := a.On.Agent.Card, o.key(a.ID)
	if key == "" || connectors.Here.AgentOff(card) {
		if agent, is, err := connectors.Here.Agent(ctx, card); is {
			return agent, err
		}
	}
	return colleague.Find(ctx, o.client, card, key)
}

func (w *asksAnother) On() string {
	return cmp.Or(w.job.Automation.On.Agent.Name, w.agent.Name) + " over A2A"
}

// Used: what it has used is on the bill of somebody else, and A2A has no field for it.
func (w *asksAnother) Used() (int64, float64) { return 0, 0 }

func (w *asksAnother) End() {}

func (w *asksAnother) Ask(ctx context.Context, text string) (_ string, err error) {
	var is colleague.Answer
	id := w.job.Run.Task
	if id == "" { // else Agenity has ended while it worked there, and it goes on
		if id, is, err = w.agent.Send(ctx, w.job.Run.ID, w.job.Briefing+"\n\n"+text); err != nil {
			return "", err
		}
	}
	if id != "" {
		if w.job.Run.Task = id; w.job.Goes(id) != nil {
			fmt.Fprintf(os.Stderr, "[automations] the task %s of a run could not be noted\n", id)
		}
		w.job.Did("gave it the task " + id)
		if is, err = w.agent.Waits(ctx, id, w.each); err != nil {
			w.leaves(ctx, id)
			return "", err
		}
	}
	if w.keeps != nil && len(is.Made) > 0 {
		all := w.keeps(ctx, w.job, cmp.Or(w.job.Automation.On.Agent.Name, w.agent.Name), is.Made)
		for _, became := range all {
			w.job.Did(became)
		}
		is.Words = cmp.Or(is.Words, "It "+strings.Join(all, ". It ")+".")
	}
	return is.Words, w.job.Report(automations.InWords(w.job.Automation, is.Words))
}

// intoTheLibrary is the way of what agents of others make into the library of the project.
func intoTheLibrary(rt *runtime.Runtime) func(ctx context.Context, j automations.Job, from string, made []colleague.Made) []string {
	return func(ctx context.Context, j automations.Job, from string, made []colleague.Made) (became []string) {
		for _, m := range made {
			for _, name := range m.Elsewhere {
				became = append(became, "left “"+name+"” at another address, and nobody has fetched it")
			}
			if len(m.Files) == 0 {
				continue
			}
			b := runtime.Brought{Repo: j.Automation.Project, Person: j.Automation.Owner, By: "a2a-" + j.Automation.ID, From: from, Program: "a2a", How: artifacts.ByA2A, Title: m.Title, Says: m.Says}
			for _, f := range m.Files {
				b.Files = append(b.Files, artifacts.Incoming(f))
			}
			switch is, _, err := rt.Brings(ctx, b); {
			case err != nil:
				became = append(became, "made “"+cmp.Or(m.Title, m.Files[0].Name)+"”, and that is not in the Library: "+err.Error())
			case is.ID != "":
				became = append(became, "put “"+is.Title+"” into the Library")
			}
		}
		return became
	}
}

// leaves stops the task there, unless it is only Agenity that ends: then it goes on, and the next start asks for it.
func (w *asksAnother) leaves(ctx context.Context, id string) {
	if errors.Is(context.Cause(ctx), context.Canceled) {
		return
	}
	last, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	_ = w.agent.Stop(last, id) // it can be over already
}

// ticketWords is a ticket for an agent that cannot look into the project.
func ticketWords(stateDir string) func(ctx context.Context, project string, number int) (string, error) {
	return func(ctx context.Context, project string, number int) (string, error) {
		b, err := board.Open(stateDir, project)
		if err != nil {
			return "", err
		}
		is, err := b.Read(ctx, number)
		if err != nil {
			return "", err
		}
		return "Its title: " + is.Title + "\nIts text:\n" + is.Text, nil
	}
}
