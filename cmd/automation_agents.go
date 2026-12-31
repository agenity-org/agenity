package cmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/colleague"
)

// agentsOfOthers runs them on an agent that belongs to others, over A2A.
type agentsOfOthers struct {
	client *http.Client
	key    func(automation string) string // that opens the agent of an automation, "" when there is none
	each   time.Duration                  // the first wait between two looks
}

// asksAnother is a task there.
type asksAnother struct {
	agentsOfOthers
	agent *colleague.Agent
	job   automations.Job
}

func (o agentsOfOthers) Begin(ctx context.Context, j automations.Job) (automations.Worker, error) {
	agent, err := colleague.Find(ctx, o.client, j.Automation.On.Agent.Card, o.key(j.Automation.ID))
	if err != nil {
		return nil, err
	}
	return &asksAnother{o, agent, j}, nil
}

func (w *asksAnother) On() string {
	return cmp.Or(w.job.Automation.On.Agent.Name, w.agent.Name) + " over A2A"
}

// Used: what it has used is on the bill of somebody else, and A2A has no field for it.
func (w *asksAnother) Used() (int64, float64) { return 0, 0 }

func (w *asksAnother) End() {}

func (w *asksAnother) Ask(ctx context.Context, text string) (words string, err error) {
	id := w.job.Run.Task
	if id == "" { // else Agenity has ended while it worked there, and it goes on
		if id, words, err = w.agent.Send(ctx, w.job.Run.ID, w.job.Briefing+"\n\n"+text); err != nil {
			return "", err
		}
	}
	if id != "" {
		if w.job.Run.Task = id; w.job.Goes(id) != nil {
			fmt.Fprintf(os.Stderr, "[automations] the task %s of a run could not be noted\n", id)
		}
		w.job.Did("gave it the task " + id)
		if words, err = w.agent.Waits(ctx, id, w.each); err != nil {
			w.leaves(ctx, id)
			return "", err
		}
	}
	return words, w.job.Report(automations.InWords(w.job.Automation, words))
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
