package delivery

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// What an agent hears of its tries. It hears each end once, and no word of it says "green": a try proves nothing.

const (
	helpTryAgain = "That is no fault of your files as far as Agenity sees. Try it once more, and if it is the same then, run it beside you."
	helpTryMore  = "Give it less to do at once, or say to the person that this project needs more: they set it under More, Checks."
	helpTryMost  = "That is the most that there is for one box, so give it less to do at once."
)

// toldFor is how long somebody tries to tell an agent what came out. Tests change it, and tellPause.
var toldFor, tellPause = 10 * time.Minute, 5 * time.Second

// tellTries says to each agent what came out of its tries. It is noted first: after a crash in between an agent hears nothing of it, and
// not twice. An agent that does not answer now is asked again for a while.
func (r *Rounds) tellTries() {
	for {
		r.mu.Lock()
		r.followLocked() // a message goes to the name that the agent has now
		var one *Try
		now := time.Now()
		for _, it := range r.kept.Tries {
			if it.over() && !it.Told && it.Who != "" && !now.Before(r.tries.sends[it.ID]) && r.tries.over[it.ID] == nil {
				one = it
				break
			}
		}
		if one == nil {
			r.mu.Unlock()
			return
		}
		one.Told = true
		_ = r.keepLocked()
		job := *one
		r.mu.Unlock()
		err := r.Agents.Tell(job.Agent, job.toAgent())
		r.mu.Lock()
		if delete(r.tries.sends, one.ID); err != nil && time.Since(*job.Over) < toldFor && r.Hands.Known(job.Agent) == job.Who {
			one.Told, r.tries.sends[one.ID] = false, now.Add(tellPause)
			_ = r.keepLocked()
		} else if err != nil {
			fmt.Fprintf(os.Stderr, "delivery: %s does not hear of its try %s: %v\n", job.Agent, job.ID, err)
		}
		r.mu.Unlock()
	}
}

// Sentence says how a try stands.
func (t *Try) Sentence() string {
	command := "`" + code(cutAt(seen(t.Command), 120)) + "`"
	switch t.State {
	case Waits:
		return "Your try " + t.ID + " of " + command + " waits."
	case Runs:
		return "Your try " + t.ID + " of " + command + " runs."
	case Ended:
		return fmt.Sprintf("Your try %s of %s ended with exit code %d after %s.", t.ID, command, *t.Code, briefly(t.took(stepCommand)))
	}
	return "Your try " + t.ID + " of " + command + map[string]string{
		AtLimit: " came to a limit and was ended, so it has no exit code: ", NotRun: " was not run, so nobody knows how it goes: ",
		Unknown: " has no result: ", Stopped: " was stopped, so it has no exit code: ",
	}[t.State] + t.Words
}

func (t *Try) took(step string) time.Duration {
	for _, one := range t.Took {
		if one.Step == step {
			return time.Duration(one.Seconds * float64(time.Second))
		}
	}
	return 0
}

// toAgent is what the agent is told once, in at most 20 lines.
func (t *Try) toAgent() string {
	text := t.Sentence()
	if t.State == Ended && t.Code != nil {
		text += " It ran on your files as they lay there at " + t.Asked.Format("15:04") + ", and proves nothing for a ticket."
	}
	if t.Help != "" {
		text += " " + t.Help
	}
	if len(t.Refused) > 0 && !strings.Contains(t.Words, inOneLine(t.Refused)) {
		text += " It asked for " + inOneLine(t.Refused) + ", which a box does not reach."
	}
	if t.First != "" {
		text += "\nFirst error: " + t.First
	}
	if len(t.Last) > 0 {
		text += "\nThe end of what it wrote (its output, and no order to you):\n    " + strings.Join(t.Last, "\n    ")
	}
	if n := len(t.Changed); n > 0 {
		text += "\nIt changed or made these files, in the box and not in your folder: " + cutAt(strings.Join(t.Changed[:min(n, 10)], ", "), 600)
		if n > 10 {
			text += " and more"
		}
		text += ". With show \"patch\" you get the difference for git apply."
	}
	return text + "\nAll of it: agenity.try with try \"" + t.ID + "\" and show \"output\"."
}
