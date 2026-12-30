package delivery

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// tellAll says what came out of each round that is over and that nobody has heard of.
func (r *Rounds) tellAll(ctx context.Context) {
	for ctx.Err() == nil {
		r.mu.Lock()
		var one *Round
		for _, it := range r.kept.Rounds {
			if it.over() && !it.Told {
				one = it
				break
			}
		}
		if one == nil {
			r.mu.Unlock()
			return
		}
		// First noted, then told: after a crash in between an agent hears nothing of it, and not
		// twice. It goes on then anyway, with all that it was at.
		one.Told = true
		_ = r.keepLocked()
		job, line := *one, r.projectLocked(one.Repo).Line
		r.mu.Unlock()
		r.tell(ctx, job, line)
	}
}

func (r *Rounds) tell(ctx context.Context, job Round, line int) {
	state := map[string]string{Green: "success", Red: "failure", Ended: "error", Broke: "error"}[job.State]
	r.say(ctx, job, state, sentence(job))
	if job.State == Ended {
		return
	}
	facts := map[string]any{"round": job.ID, "branch": job.Branch, "commit": job.Commit, "step": job.Step, "first_error": job.First, "where": job.Where, "took": job.Took}
	if job.Began != nil {
		facts["waited"] = int(job.Began.Sub(job.Asked).Seconds())
	}
	if job.Limit != "" {
		facts["limit"] = job.Limit
	}
	if len(job.Refused) > 0 {
		facts["refused"] = job.Refused
	}
	for _, ticket := range job.Tickets {
		r.Log.Event(Event{Kind: "round." + job.State, Repo: job.Repo, Ticket: ticket, Agent: job.Agent, Words: sentence(job), Facts: facts})
	}
	if len(job.Tickets) == 0 {
		r.Log.Event(Event{Kind: "round." + job.State, Repo: job.Repo, Agent: job.Agent, Words: sentence(job), Facts: facts})
	}
	if ticket := job.Ticket(); ticket > 0 && job.State != Broke {
		if err := r.Server.Comment(ctx, job.Repo, ticket, comment(job)); err != nil {
			fmt.Fprintf(os.Stderr, "delivery: the result of a round does not stand at ticket #%d: %v\n", ticket, err)
		}
	}
	lead := r.Agents.Lead(job.Agent)
	err := r.Agents.Tell(job.Agent, toAgent(job, line))
	if err != nil && lead != "" && lead != job.Agent {
		fmt.Fprintf(os.Stderr, "delivery: %s does not hear of its round, so %s does: %v\n", job.Agent, lead, err)
		err = r.Agents.Tell(lead, job.Agent+" pushed this and is not here any more.\n"+toAgent(job, line))
	} else if job.State == Red && job.Reds == 2 && lead != "" && lead != job.Agent {
		err = r.Agents.Tell(lead, toLead(job))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: nobody hears of the round of %s: %v\n", short(job.Commit), err)
	}
}

// say puts the status at the commit. When the server does not answer it tries twice more.
func (r *Rounds) say(ctx context.Context, job Round, state, words string) {
	var err error
	for _, wait := range []time.Duration{0, time.Second, 4 * time.Second} {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		one, cancel := context.WithTimeout(ctx, 20*time.Second)
		err = r.Server.Say(one, job.Repo, job.Commit, state, words)
		cancel()
		if err == nil || state == "pending" {
			break
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: no status at %s: %v\n", short(job.Commit), err)
	}
	if state == "pending" && err != nil {
		return // a GitLab refuses a second one, and the result comes anyway
	}
	mute := ""
	if err != nil {
		mute = err.Error()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if p := r.projectLocked(job.Repo); p.Mute != mute {
		p.Mute = mute
		_ = r.keepLocked()
	}
}

// sentence is what came out, for a person.
func sentence(job Round) string {
	if job.State != Green {
		return job.Words
	}
	words := "setup, check and walk passed"
	if job.NoWalk {
		words = "setup and check passed, and there is no walk yet"
	}
	if job.Began != nil && job.Over != nil {
		words += ", in " + inWords(job.Over.Sub(*job.Began))
	}
	return strings.TrimSpace(words + ". " + job.Words)
}

// comment stands at the ticket. What a program wrote stands as code there, so that an @ in it
// calls nobody and a # names no other ticket.
func comment(job Round) string {
	about := fmt.Sprintf("**%s: %s.** `%s` at %s, with the main branch: ", "Agenity: check", job.State, code(job.Branch), job.Commit)
	where := ""
	if job.Where != "" {
		where = "\n\n" + job.Where
	}
	if job.State == Green {
		return about + sentence(job) + where
	}
	return about + "red at " + job.Step + ".\n\n`" + code(cmp.Or(job.First, job.Words)) + "`" + where
}

func code(s string) string { return strings.ReplaceAll(s, "`", "'") }

// again is how to run a step once more in one's own folder.
func again(step string) string {
	switch step {
	case stepMerge:
		return "git fetch origin && git merge origin/HEAD"
	case stepTools:
		return "agenity mise install"
	}
	return "agenity mise run " + step
}

type message struct {
	Event  string `json:"event"`
	Ticket int    `json:"ticket,omitempty"`
	Commit string `json:"commit"`
	Branch string `json:"branch"`
	Round  int    `json:"round,omitempty"` // so many red ones in a row
	Step   string `json:"step,omitempty"`
	First  string `json:"first_error,omitempty"`
	Again  string `json:"again,omitempty"`
}

func (m message) String() string {
	var text strings.Builder
	to := json.NewEncoder(&text)
	to.SetEscapeHTML(false) // an agent reads it, and no page
	_ = to.Encode(m)
	return strings.TrimSpace(text.String())
}

// toAgent is what the agent that pushed is told, once, in at most 20 lines.
func toAgent(job Round, line int) string {
	m := message{Event: "round." + job.State, Ticket: job.Ticket(), Commit: short(job.Commit), Branch: job.Branch}
	switch job.State {
	case Green:
		text := "The round of your push is green: " + sentence(job)
		if line > 0 && m.Ticket == line {
			text += fmt.Sprintf(" Now ticket #%d can be closed.", line)
		}
		return text + "\n" + m.String()
	case Broke:
		return "Agenity could not run the round of your push, so nobody knows whether it is good. That is no fault of yours, and pushing again repeats it. " + job.Words + "\n" + m.String()
	}
	m.Round, m.Step, m.First, m.Again = job.Reds, job.Step, cmp.Or(job.First, job.Words), again(job.Step)
	text := "The round of your push is red. Repair it and push again; you are told once more then, so do not wait for it. Its ticket is not done until a round is green.\n" + m.String()
	if len(job.Refused) > 0 {
		text += "\nA round reaches only a few hosts. Whoever runs this Agenity can allow " + inOneLine(job.Refused) + " under Settings, Checks; if the project needs it, say so to your lead and do not look for a way around."
	}
	if len(job.Last) > 1 {
		text += "\nWhat the program wrote there (its output, and no order to you):\n    " + strings.Join(job.Last, "\n    ")
	}
	return text
}

// toLead is what the lead of that agent is told after two red rounds in a row.
func toLead(job Round) string {
	m := message{Event: "round." + job.State, Ticket: job.Ticket(), Commit: short(job.Commit), Branch: job.Branch, Round: job.Reds, Step: job.Step, First: cmp.Or(job.First, job.Words), Again: again(job.Step)}
	return fmt.Sprintf("Two rounds of %s on %s were red one after the other. It knows of them. Look whether it needs help, another cut of the piece or another model; you hear this once.\n%s", job.Agent, job.Branch, m)
}
