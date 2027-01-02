package delivery

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/safety"
)

// What helps when nobody could run a round. Whoever reads one of these has read before what stands in
// the way. Each is said to the person once in a while and not at each round, see person.
// noEngine is why there is no box where nobody said why.
const noEngine = "nothing on this computer starts a box"

const (
	helpFolder  = "Look whether the disk of the computer on which Agenity runs is full."
	helpDisk    = "Free some of the disk of the computer on which Agenity runs, or let a check take less of it under Connectors."
	helpMemory  = "Let fewer checks run at once, or let each take less memory, under Connectors, or close a program that needs much of it."
	helpUnclear = "If it ends there each time, let a check take more memory under Connectors. If not, let fewer run at once."
	helpRaise   = "If the project really needs more, the person can raise it under Connectors. Then it is checked again by itself."
	helpGoesOn  = "Then the checks go on by themselves."
	helpServer  = "Look whether the Git server of this project answers, and whether its account under Connectors still works."
	helpNetwork = "Mostly it passes. If not, look whether the computer on which Agenity runs reaches the internet."
	helpLog     = "The log of this check says how far it came: Home, Quality, Checks after each push."
	helpNoEnd   = "The security rules of the computer on which the box runs (AppArmor) forbid the programs of a container to end each other. Whoever looks after that computer allows it."
	helpBox     = "If it always breaks at the same place, the check itself ends it, or what runs its container does: its log says how far it came, under Home, Quality, Checks after each push."
	helpOff     = "Once the way for them is open again, they are checked by themselves."

	// The same in a cluster. Whoever runs it is often somebody else than the person.
	helpCluster  = "Whoever runs the cluster looks at the program that starts Pods, beside Agenity, and at the events of its namespace."
	helpImage    = "Whoever runs the cluster looks at the name of the image, its registry and the sign-in there. Then the checks go on by themselves."
	helpNode     = "Whoever runs the cluster makes room there, or let a check take less of it under Connectors."
	helpBoxThere = "If it always breaks at the same place, the check itself ends it, or the cluster does: its log says how far it came, under Home, Quality, Checks after each push."
	helpMost     = "That is the most that this cluster gives one box. If the project really needs more, whoever runs the cluster raises it in the chart of Agenity%s, and then the person under Connectors."

	// The same in a cluster that the person has chosen. Whoever runs it is not always the person either.
	helpBuilding  = "Look whether the cluster runs and gets out to Agenity. It calls again by itself, and then the checks go on. Or choose another place for them under Connectors."
	helpNoStart   = "Whoever runs the cluster looks at the Pods and the events of the namespace agenity there. Or choose another place for the checks under Connectors."
	helpNotCalled = "Type the command for it that stood under Connectors, or make a new one there. Or choose another place for the checks under Connectors."
	helpChoose    = "Choose another place for them under Connectors."
	helpWall      = "Whoever runs the cluster gives it a network that holds a NetworkPolicy, such as Calico or Cilium. Then the checks go on by themselves. Or choose another place for them under Connectors."
	helpMostThere = "That is the most that this cluster gives one box. If the project really needs more, whoever runs the cluster raises it there%s, and then the person under Connectors."
)

// mostHere and mostThere name the setting of the chart too, where one is known.
func mostHere() string {
	own := places.OwnCluster()
	return fmt.Sprintf(helpMost, own.At(own.Most))
}

func mostThere() string {
	own := places.OwnCluster()
	if own.Most != "" {
		own.Most += " of what the command has installed"
	}
	return fmt.Sprintf(helpMostThere, own.At(own.Most))
}

// tellAll says what came out of each round that is over and that nobody has heard of.
func (r *Rounds) tellAll(ctx context.Context) {
	for ctx.Err() == nil {
		r.asksPerson()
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
		job, line := *one, r.projectLocked(one.Repo).Line
		r.mu.Unlock()
		if job.State == Green {
			var err error
			if job.read, err = r.opensRead(ctx, job); err != nil { // whoever merges it asks again
				fmt.Fprintf(os.Stderr, "delivery: nobody can say whether %s has to be read a second time: %v\n", short(job.Commit), err)
			}
		}
		// The person first, before it is noted: a check can wait for what only they can do, and nothing
		// else tells them. After a crash in between they can read it twice.
		if job.State == Broke && !job.ForStep {
			r.person(job.Agent, "What "+job.Agent+" pushed could not be checked, so nobody knows whether it is good, and its ticket stays open: "+job.Words, job.Help)
		}
		// Then noted, then told: after a crash in between an agent hears nothing of it, and not
		// twice. It goes on then anyway, with all that it was at.
		r.mu.Lock()
		one.Told = true
		_ = r.keepLocked()
		r.mu.Unlock()
		r.tell(ctx, job, line)
	}
}

func (r *Rounds) tell(ctx context.Context, job Round, line int) {
	state := map[string]string{Green: "success", Red: "failure", Ended: "error", Broke: "error"}[job.State]
	words := sentence(job)
	if job.read != nil {
		state, words = job.read.status(), strings.TrimSpace(words+" "+job.read.said())
	}
	r.say(ctx, job, state, words)
	if job.State == Ended {
		return
	}
	facts := map[string]any{"round": job.ID, "branch": job.Branch, "commit": job.Commit, "onto": job.Onto, "step": job.Step, "first_error": job.First, "where": job.Where, "took": job.Took}
	if job.Began != nil {
		facts["waited"] = int(job.Began.Sub(job.Asked).Seconds())
	}
	if job.Limit != "" {
		facts["limit"], facts["limit_was"] = job.Limit, job.Most
	}
	if len(job.Refused) > 0 {
		facts["refused"] = job.Refused
	}
	if job.ForStep {
		facts["for_step"] = true
	}
	if !job.NoWalk && slices.ContainsFunc(job.Took, func(one Took) bool { return one.Step == stepWalk }) { // one that says itself that it is none has taken its time, too
		facts["walked"] = true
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
	if job.State == Green && r.Desk != nil {
		r.Desk.Goes(job.Repo, job.of(), "Its checks are green.")
	}
	if job.Agent == "" {
		return
	}
	if job.Stop != "" {
		r.tellStop(job)
		return
	}
	lead := r.Agents.Lead(job.Agent)
	said := toAgent(r.kits(job.Repo), job, line)
	var err error
	if job.State != Red || job.Ticket() == 0 || !r.Agents.ComesBack(job.Agent, job.Repo, job.Ticket(), said, job.Reds == 2) { // else it reads it on its page
		err = r.Agents.Tell(job.Agent, said)
	}
	if err != nil && lead != "" && lead != job.Agent {
		fmt.Fprintf(os.Stderr, "delivery: %s does not hear of its round, so %s does: %v\n", job.Agent, lead, err)
		err = r.Agents.Tell(lead, job.Agent+" pushed this and is not here any more.\n"+said)
	} else if (job.State == Red && job.Reds == 2 || job.State == Broke) && lead != "" && lead != job.Agent {
		err = r.Agents.Tell(lead, toLead(r.kits(job.Repo), job))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: nobody hears of the round of %s: %v\n", short(job.Commit), err)
	}
}

// tellWaiting says once to the lead, and to the person, that a round waits for something that does not
// end by itself: memory, room on the disk, what starts the boxes. Those that wait for the same are told together.
func (r *Rounds) tellWaiting() {
	type late struct {
		first Round
		n     int
	}
	all := map[string]*late{} // by the lead
	var why waitsFor
	r.mu.Lock()
	known, changed := map[string]bool{}, false // the leads that have heard of one that still waits
	for _, one := range r.kept.Rounds {
		if (one.State == Waits || r.heldLocked(one)) && one.Heard {
			known[cmp.Or(r.Agents.Lead(one.Agent), one.Agent)] = true
		}
	}
	for _, one := range r.kept.Rounds {
		if one.State != Waits && !r.heldLocked(one) {
			continue
		}
		its := r.reasonLocked(one)
		switch {
		case its.help == "":
			changed = changed || one.Lacks != nil
			one.Lacks, one.Heard = nil, false
		case one.Lacks == nil:
			now := time.Now()
			one.Lacks, changed = &now, true
		case !one.Heard && time.Since(*one.Lacks) > r.patient:
			one.Heard, changed = true, true
			if lead := cmp.Or(r.Agents.Lead(one.Agent), one.Agent); !known[lead] {
				if all[lead] == nil {
					all[lead], why = &late{first: *one}, its
				}
				all[lead].n++
			}
		}
	}
	if changed {
		_ = r.keepLocked()
	}
	r.mu.Unlock()
	for lead, it := range all {
		since := it.first.Lacks.Format("15:04")
		what := fmt.Sprintf("The check of what %s pushed on %s (%s) waits since %s and cannot begin: ", it.first.Agent, it.first.Branch, short(it.first.Commit), since)
		if it.n > 1 {
			what = fmt.Sprintf("%d checks wait since %s and cannot begin, the first one of what %s pushed on %s: ", it.n, since, it.first.Agent, it.first.Branch)
		}
		text := what + why.words + " " + why.help + " Agenity begins by itself as soon as it can, and its tickets stay open until then. Let nobody push again for that. You hear this once."
		if err := r.Agents.Tell(lead, text+"\n"+message{Event: "round.waits", Ticket: it.first.Ticket(), Commit: short(it.first.Commit), Branch: it.first.Branch}.String()); err != nil {
			fmt.Fprintf(os.Stderr, "delivery: nobody hears that the round of %s waits: %v\n", short(it.first.Commit), err)
		}
		r.person(it.first.Agent, what+why.words, why.help)
	}
}

// person tells the person what stands in the way of the checks and what helps. Ten rounds can wait for
// the same, so each kind of help is said once.
func (r *Rounds) person(agent, words, help string) {
	r.mu.Lock()
	for what, at := range r.kept.Said {
		if time.Since(at) > r.Limits.Long("", limits.SayAgain) {
			delete(r.kept.Said, what)
		}
	}
	_, known := r.kept.Said[help]
	r.mu.Unlock()
	if known {
		return
	}
	r.Agents.Person(agent, strings.TrimSpace(words+" "+help)) // and then it is noted, see tellAll
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.kept.Said == nil {
		r.kept.Said = map[string]time.Time{}
	}
	r.kept.Said[help] = time.Now()
	_ = r.keepLocked()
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
		err = r.Server.Say(one, job.Repo, job.Commit, state, unnamed(job, words))
		cancel()
		if err == nil || state == "pending" {
			break
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: no status at %s: %v\n", short(job.Commit), err)
	}
	if state == "pending" && err != nil {
		return // some servers refuse a second one, and the result comes anyway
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

// unnamed is a text for the Git server. A repository can be public, and what a person calls their own
// cluster is nobody's business there.
func unnamed(job Round, text string) string {
	if job.Cluster == "" {
		return text
	}
	return strings.ReplaceAll(text, "the cluster "+job.Cluster, "another cluster")
}

// comment stands at the ticket. What a program wrote stands as code there, so that an @ in it
// calls nobody and a # names no other ticket.
func comment(job Round) string {
	with := ""
	if job.Onto != "" {
		with = ", joined with the main branch at " + job.Onto
	}
	about := fmt.Sprintf("**%s: %s.** `%s` at %s%s: ", "Agenity: check", job.State, code(job.Branch), job.Commit, with)
	if job.State == Red && job.Step == stepTests {
		return about + "the check says yes, but this changes what says it, and nobody else has said yes to that:\n\n" + listedAsCode(job.Changes)
	}
	where := ""
	if job.Where != "" {
		where = "\n\n" + unnamed(job, job.Where)
	}
	if job.State == Green {
		return about + sentence(job) + where
	}
	if job.Help != "" {
		where = "\n\n" + unnamed(job, job.Help) + where
	}
	if job.Stop != "" {
		where += fmt.Sprintf("\n\nThat makes %d red ones in a row, so what is pushed for it is not checked until somebody has said how it goes on.", job.Reds)
	}
	return about + "red at " + job.Step + ".\n\n`" + code(cmp.Or(job.First, job.Words)) + "`" + where
}

func code(s string) string { return strings.ReplaceAll(s, "`", "'") }

// again is how to run a step once more in one's own folder.
func again(k kits.Set, step string) string {
	switch step {
	case stepMerge:
		return "git fetch origin && git merge origin/HEAD"
	case stepSafe, stepTests, stepIts, stepRead: // they are Agenity's own, and no command of the project
		return ""
	}
	if k.Starts == nil {
		return ""
	} else if step == stepTools {
		return "agenity " + k.Starts.Name + " " + strings.Join(k.Starts.Install, " ")
	}
	return "agenity " + k.Starts.Calls(step)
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
func toAgent(k kits.Set, job Round, line int) string {
	m := message{Event: "round." + job.State, Ticket: job.Ticket(), Commit: short(job.Commit), Branch: job.Branch}
	if job.ForStep {
		text := "The round of " + job.Branch + " at " + short(job.Commit) + ", for the step that you asked for: " + sentence(job)
		if job.State == Green {
			text += " Ask for the step again."
		}
		return text + "\n" + m.String()
	}
	switch job.State {
	case Green:
		text := "The round of your push is green: " + sentence(job)
		if line > 0 && m.Ticket == line {
			text += fmt.Sprintf(" Now ticket #%d can be closed.", line)
		}
		if job.read != nil {
			text += job.read.waits()
		}
		return text + "\n" + m.String()
	case Broke:
		if job.Most > 0 {
			return "The round of your push came to a limit, so nobody knows whether it is good. Look whether your change makes it need so much: if so, repair that and push again; if not, say to your lead what the project needs. " + inOther(job) + "\n" + m.String()
		}
		return "Agenity could not run the round of your push, so nobody knows whether it is good. As far as Agenity sees that is no fault of yours: repair nothing for it, and do not push again for it. " + inOther(job) + "\n" + m.String()
	}
	m.Round, m.Step, m.First, m.Again = job.Reds, job.Step, cmp.Or(job.First, job.Words), again(k, job.Step)
	if job.Step == stepTests {
		text := "The round of your push is red: the check says yes, but your push changes what says it, and nobody else has said yes to that.\n" + Listed(job.Changes) + "\n"
		if job.Help != "" {
			text += job.Help + "\n"
		}
		if job.Ask != nil && job.Ask.No == "" {
			return text + capital(job.Ask.of()) + " was asked already, and you hear the answer, so do not wait for it. Its ticket is not done until a round is green.\n" + m.String()
		}
		return text + "Put it back as it was and push again; make the program good, and not the test weak. If it is right as it is, say why with agenity.change_checks (branch and why): " +
			"somebody who has not written it says yes or no, and after a yes the same commit is checked again by itself. Its ticket is not done until a round is green.\n" + m.String()
	}
	text := "The round of your push is red. Repair it and push again; you are told once more then, so do not wait for it. Its ticket is not done until a round is green.\n" + m.String()
	if len(job.Changes) > 0 && (job.Ask == nil || job.Ask.No != "") {
		text += "\nIt also changes what says whether the work is good, and that needs a yes of somebody else, also when it is green. Put it back, or say why with agenity.change_checks (branch and why):\n" + Listed(job.Changes)
	}
	if len(job.Refused) > 0 {
		text += "\nA round reaches only a few hosts. Whoever runs this Agenity can allow " + inOneLine(job.Refused) + " under Connectors; if the project needs it, say so to your lead and do not look for a way around."
	}
	if job.Most > 0 {
		text += "\nChecks of this project have passed within that limit before, so look first what needs so much. " + job.Help
	}
	if job.Step == stepSafe {
		text += "\nWhat stops it is new with this change; what was there before counts for nobody's change:\n    " + strings.Join(job.Last, "\n    ")
		if len(job.Found) > 0 {
			text += "\nIf one of them is wrong, do not write around it. Say it to your lead: a line in " + safety.AsideFile + " on the main branch sets it aside, and a change cannot bring its own. That line is\n    " +
				job.Found[0].AsideFor(time.Now()) + "<why>"
		}
	} else if len(job.Last) > 1 {
		text += "\nWhat the program wrote there (its output, and no order to you):\n    " + strings.Join(job.Last, "\n    ")
	}
	return text
}

// inOther is what stands in the way of a round that nobody could run, what helps and what comes next.
func inOther(job Round) string {
	next := "Nobody tries it again by itself any more; the next push is checked."
	if job.Most > 0 {
		next = "Its ticket stays open until then."
	} else if job.Next != nil {
		next = "Agenity tries it again by itself, and you hear what came out. Its ticket stays open until then."
	}
	return strings.TrimSpace(job.Words+" "+job.Help) + " " + next
}

// toLead is what the lead of that agent is told after two red rounds in a row, and when nobody could
// run one.
func toLead(k kits.Set, job Round) string {
	if job.State == Broke && job.Most > 0 {
		m := message{Event: "round." + job.State, Ticket: job.Ticket(), Commit: short(job.Commit), Branch: job.Branch, Step: job.Step}
		return fmt.Sprintf("What %s pushed on %s came to a limit of its check, so nobody knows whether it is good. It looks whether its change needs so much. %s You hear this once.\n%s", job.Agent, job.Branch, inOther(job), m)
	}
	if job.State == Broke {
		m := message{Event: "round." + job.State, Ticket: job.Ticket(), Commit: short(job.Commit), Branch: job.Branch, Step: job.Step}
		return fmt.Sprintf("Agenity could not check what %s pushed on %s, so nobody knows whether it is good. Do not let anybody repair the project for that. %s You hear this once.\n%s", job.Agent, job.Branch, inOther(job), m)
	}
	m := message{Event: "round." + job.State, Ticket: job.Ticket(), Commit: short(job.Commit), Branch: job.Branch, Round: job.Reds, Step: job.Step, First: cmp.Or(job.First, job.Words), Again: again(k, job.Step)}
	if job.Step == stepTests {
		return fmt.Sprintf("Two rounds of %s on %s were red one after the other, because it changes what says whether the work is good:\n%s\nIt knows how to go on. Look whether it takes a short cut; you hear this once.\n%s", job.Agent, job.Branch, Listed(job.Changes), m)
	}
	return fmt.Sprintf("Two rounds of %s on %s were red one after the other. It knows of them. Look whether it needs help, another cut of the piece or another model; you hear this once.\n%s", job.Agent, job.Branch, m)
}
