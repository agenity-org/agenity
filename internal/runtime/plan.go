package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// A lead is an agent that got a goal in place of a task. It decides who works on it, with
// which model and for how much money, and a person says yes to that once. Agenity holds it to
// what the person approved: which programs and models, how many at the same time, how much money.

// ErrPlan is why a lead, or an agent below it, cannot start another one.
var ErrPlan = errors.New("the plan does not allow it")

// The states of a plan.
const (
	PlanNone     = ""         // the lead is still thinking, or a person wants another one
	PlanWaits    = "waits"    // for a person
	PlanApproved = "approved" //
)

// Plan belongs to its lead.
type Plan struct {
	Goal     string         `json:"goal"` // in the person's words, or as the lead understood it after they talked
	State    string         `json:"state"`
	How      string         `json:"how,omitempty"` // in the lead's words, for the person
	Agents   []PlannedAgent `json:"agents,omitempty"`
	Together int            `json:"together,omitempty"` // so many agents below the lead at the same time
	USD      float64        `json:"usd,omitempty"`      // for the lead and all below it, 0 when nothing of it is counted
	// Uncounted are the programs of the plan that call their maker themselves. Nobody here
	// sees what they cost, so USD does not hold for them.
	Uncounted []string  `json:"uncounted,omitempty"`
	At        time.Time `json:"at,omitzero"`      // the last change of State
	Before    *Plan     `json:"before,omitempty"` // what a person approved holds until they approve another one
	// Term is the number of its lead. It only grows: each one that takes over gets the next.
	Term int `json:"term,omitempty"`

	needsMoney bool // something in it is counted
}

// ErrOtherPlan is why an answer does not count: the lead proposed another plan while the person
// read this one.
var ErrOtherPlan = errors.New("the plan was changed while you read it. Read it once more")

// holds is what a person approved, nil when there is nothing.
func (p *Plan) holds() *Plan {
	if p != nil && p.State != PlanApproved {
		return p.Before
	}
	return p
}

// PlannedAgent is a kind of helper: every helper has to be of one of the kinds.
type PlannedAgent struct {
	Program string   `json:"program"`
	Model   string   `json:"model,omitempty"` // as agenity.choices names it
	Does    string   `json:"does"`
	Skills  []string `json:"skills,omitempty"` // of the library, see skills.go
}

const mostTogether = 50

// firstUSD is what a lead may use to look around and to propose a plan, where the cost of its
// model is counted.
const firstUSD = 2

// ProposePlan puts what a lead wants to do before a person. Whoever has no goal of a person
// has nothing to propose.
func (r *Runtime) ProposePlan(by Caller, p Plan) error {
	if err := r.checkPlan(p); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	me, _ := r.standingLocked(r.nowLocked(by))
	d := r.desired[me.id]
	if d == nil || d.plan == nil {
		return fmt.Errorf("%w: only an agent that a person gave a goal proposes a plan", ErrPlan)
	}
	if d.count(&p); !d.enough(p) {
		return d.moreThan()
	}
	p.Goal = cmp.Or(strings.TrimSpace(p.Goal), d.plan.Goal)
	p.State, p.At, p.Before, p.Term = PlanWaits, time.Now().UTC(), d.plan.holds(), d.plan.Term
	return r.planLocked(d, &p)
}

// count notes which programs of a plan nobody here can count. When that is all of them, a sum
// of money would promise a limit that does not hold.
func (d *desired) count(p *Plan) {
	p.Uncounted = nil
	counted := false
	for _, a := range append([]PlannedAgent{{Program: d.spec.AgentSlug, Model: d.runsOn}}, p.Agents...) {
		program, _ := register.Current().Program(a.Program)
		if program.AnySource && strings.Contains(a.Model, "/") {
			counted = true
		} else if name := cmp.Or(program.Name, a.Program); !slices.Contains(p.Uncounted, name) {
			p.Uncounted = append(p.Uncounted, name)
		}
	}
	if !counted {
		p.USD = 0
	}
	p.needsMoney = counted
}

// enough says whether the money of a plan is more than what is used already.
func (d *desired) enough(p Plan) bool { return !p.needsMoney || p.USD > d.spent.USD+d.below.USD }

func (d *desired) moreThan() error {
	return fmt.Errorf("usd: how much money may it cost in all, for the lead and all its helpers together? $%.2f are used already", d.spent.USD+d.below.USD)
}

// checkPlan says what in a plan cannot work, so that its lead can repair it before a person
// reads it.
func (r *Runtime) checkPlan(p Plan) error {
	switch {
	case strings.TrimSpace(p.How) == "":
		return errors.New("how: say in a few plain sentences how the goal is reached. A person reads it")
	case p.Together < 0 || p.Together > mostTogether:
		return fmt.Errorf("together: between 0 and %d", mostTogether)
	case len(p.Agents) == 0 != (p.Together == 0):
		return errors.New("agents and together: name the kinds of helpers and how many of them work at the same time, or neither when you do it alone")
	}
	c := r.Choices().ForAgents()
	for _, a := range p.Agents {
		i := slices.IndexFunc(c.Programs, func(one ProgramChoice) bool { return one.ID == a.Program })
		if i < 0 {
			return fmt.Errorf("agents: the program %q cannot be used here. agenity.choices names those that can", a.Program)
		}
		if err := c.Programs[i].takes(c.Providers, a.Model); err != nil {
			return err
		}
		if strings.TrimSpace(a.Does) == "" {
			return fmt.Errorf("agents: say what the %s helper does", a.Program)
		}
		if err := r.checkSkills(a.Skills); err != nil {
			return fmt.Errorf("agents: %w", err)
		}
	}
	return nil
}

// takes says whether the program works with a model of these sources: "source/model", or for
// one with its own sign-in the name alone or none.
func (p ProgramChoice) takes(sources []ProviderChoice, model string) error {
	for _, s := range sources {
		via := p.Providers[s.ID]
		for _, m := range s.Models {
			if via != "" && model == m.ID {
				return nil
			}
		}
		if via == register.Own && model == "" {
			return nil
		}
	}
	return fmt.Errorf("agents: %s cannot use the model %q here. agenity.choices names those that it can: source/model, for example deepseek/deepseek-flash", p.ID, model)
}

// AnswerPlan is a person's answer to the plan of the lead that they read, the one of that time:
// yes with these limits, or no.
func (r *Runtime) AnswerPlan(lead string, at time.Time, yes bool, together int, usd float64) (Plan, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(lead)
	if d == nil || d.plan == nil || d.plan.State != PlanWaits {
		return Plan{}, fmt.Errorf("%q has no plan that waits for an answer", lead)
	}
	if !d.plan.At.Equal(at) {
		return Plan{}, ErrOtherPlan
	}
	p := *d.plan
	if p.At = time.Now().UTC(); !yes {
		if p.State = PlanNone; p.Before != nil {
			term := p.Term
			p = *p.Before
			p.Term = term
		}
		return p, r.planLocked(d, &p)
	}
	p.State, p.Together, p.USD, p.Before = PlanApproved, together, usd, nil
	if together < 0 || together > mostTogether || together == 0 && len(p.Agents) > 0 {
		return Plan{}, fmt.Errorf("how many agents at the same time? Between 1 and %d", mostTogether)
	}
	if d.count(&p); !d.enough(p) {
		return Plan{}, d.moreThan()
	}
	before := d.spec.StatSheet.TokenBudgetUSD
	d.spec.StatSheet.TokenBudgetUSD = p.USD
	if err := r.planLocked(d, &p); err != nil {
		d.spec.StatSheet.TokenBudgetUSD = before
		return Plan{}, err
	}
	if info := r.info[r.byName[d.spec.Name]]; info != nil {
		info.StatSheet.TokenBudgetUSD = p.USD
	}
	return p, nil
}

// GiveMoney is a person's word on how much an agent and all below it may use in all. It
// counts at once, and for a lead it is the money of its plan from now on.
func (r *Runtime) GiveMoney(name string, usd float64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil {
		return fmt.Errorf("there is no agent %q", name)
	}
	if used := d.spent.USD + d.below.USD; usd <= used {
		return fmt.Errorf("$%.2f are used already. Say more than that", used)
	}
	d.spec.StatSheet.TokenBudgetUSD = usd
	if info := r.info[r.byName[name]]; info != nil {
		info.StatSheet.TokenBudgetUSD = usd
	}
	p := d.plan
	if holds := p.holds(); holds != nil {
		now := *holds
		now.USD = usd
		if p = &now; d.plan.State != PlanApproved {
			whole := *d.plan
			whole.Before, p = &now, &whole
		}
	}
	return r.planLocked(d, p)
}

func (r *Runtime) planLocked(d *desired, p *Plan) error {
	before := d.plan
	d.plan = p
	if err := r.saveLocked(d); err != nil {
		d.plan = before
		return err
	}
	return nil
}

// withoutLeadLocked is what stays of the limits of an agent when it is gone, for those below
// it: they start nobody any more, and wait for a person before they use more money. It says
// which agents that changes. As long as somebody is above the agent, those limits hold.
func (r *Runtime) withoutLeadLocked(gone *desired) (changes []*desired) {
	most := gone.spec.StatSheet.TokenBudgetUSD
	if gone.spec.startedBy != "" || gone.plan == nil && most <= 0 {
		return nil
	}
	for _, d := range r.desired {
		if !slices.Contains(d.above(), gone.id) {
			continue
		}
		if gone.plan != nil {
			d.leadGone = gone.spec.Name
		}
		if most > 0 {
			used := max(d.spent.USD+d.below.USD, 0.01)
			if own := d.spec.StatSheet.TokenBudgetUSD; own > 0 {
				used = min(used, own)
			}
			d.spec.StatSheet.TokenBudgetUSD = used
			if info := r.info[r.byName[d.spec.Name]]; info != nil {
				info.StatSheet.TokenBudgetUSD = used
			}
		}
		changes = append(changes, d)
	}
	return changes
}

// planAllowsLocked says whether an agent may start this new one: when it is a lead, or
// somebody above it is, the plan of that lead decides. What a person starts is always
// allowed. The caller holds mu.
func (r *Runtime) planAllowsLocked(spec SpawnSpec) error {
	if spec.startedBy == "" {
		return nil
	}
	if by := r.desired[spec.startedBy]; by != nil && by.leadGone != "" {
		return fmt.Errorf("%w: %q led this work and is gone. Only a person starts another agent now", ErrPlan, by.leadGone)
	} else if by != nil && (by.led != "" || by.took != nil && by.took.From != "") {
		return fmt.Errorf("%w: only the lead starts others, and you are not it", ErrPlan) // see shifts.go
	}
	program, model := spec.AgentSlug, spec.StatSheet.ModelTier
	for _, id := range append([]string{spec.startedBy}, spec.further...) {
		lead := r.desired[id]
		if lead == nil || lead.plan == nil {
			continue
		}
		p := lead.plan.holds()
		if p == nil {
			return fmt.Errorf("%w: %q has no plan that a person approved. It proposes one with agenity.propose_plan and waits for the answer", ErrPlan, lead.spec.Name)
		}
		if !slices.ContainsFunc(p.Agents, func(a PlannedAgent) bool { return a.Program == program && a.Model == model }) {
			return fmt.Errorf("%w: a person approved no helper with the program %q and the model %q. The plan of %q names those that it did", ErrPlan, program, model, lead.spec.Name)
		}
		runs := 0
		for _, d := range r.desired {
			if d.state != stateOff && slices.Contains(d.above(), lead.id) {
				runs++
			}
		}
		if runs >= p.Together {
			return fmt.Errorf("%w: %d helpers of %q are there, and a person approved %d at the same time. Stop one whose work is done", ErrPlan, runs, lead.spec.Name, p.Together)
		}
	}
	return nil
}

// leadsText is the part of a lead's briefing that says how to lead, "" for all others.
func leadsText(goal string) string {
	if goal == "" {
		return ""
	}
	return `## You lead this work

A person talks to you, and only to you: for them you are the product owner, for the agents that you start the scrum master. You decide how a goal is reached and who does what. They see what you send to ` + "`operator`" + ` with ` + "`agenity.send_to_session`" + `, not your terminal. Write to them as in a conversation: the answer first, short, in plain words, in their language. This is how it began, in the person's words:

> ` + strings.ReplaceAll(strings.TrimSpace(goal), "\n", "\n> ") + `

1. **Look first.** Read the repository and its tickets (` + "`agenity.tickets`" + `, and one of them with ` + "`agenity.ticket`" + `), and call ` + "`agenity.choices`" + `: the programs, the models with their price and how well they did, and the places that you have.
2. **Talk about what is open.** Ask only what changes the result or its cost and what nobody but the person can know: at most three questions in one message, each with what you suggest. Then end your turn; the answer comes as a message. When nothing of that kind is open, or the person says "you decide", go on.
3. **Cut the work into pieces.** Each piece has a check that shows that it is done: a test, a command, something to look at. Say which piece needs which other one. What is small you do yourself, without helpers.
4. **Propose a plan** with ` + "`agenity.propose_plan`" + `: the goal as you both see it now, how you go about it in a few plain sentences, the kinds of helpers, how many at the same time and how much money. For each kind of work take the cheapest model that did well at it, and a strong one only for what needs it. A model for which ` + "`agenity.choices`" + ` names a number of ` + "`skills`" + ` does better with skills: name at most so many that fit the work. One without that number gets none. Then end your turn. The person's answer comes as a message; nobody can start before it.
5. **Give out the pieces.** Start a helper with ` + "`agenity.spawn`" + `, with the skills that the plan names, then send it its piece with ` + "`agenity.send_to_session`" + `: what, where, the check, what to hand in, and the number of its ticket. One piece for each helper. Two helpers never work on the same files: give each its own copy, for example ` + "`git worktree add .agenity/work/<piece> -b <piece>`" + ` in your folder with ` + "`.agenity/`" + ` in ` + "`.git/info/exclude`" + `, and start it with that ` + "`cwd`" + `. A piece that needs another one waits until that one is finished.
6. **Look at what comes back.** Run the check yourself and read the change. What is not good goes back with the reason, at most twice; then give it to another model or do it yourself. A helper that is silent for long is asked, then stopped. ` + "`agenity.list`" + ` says what each one has cost. When the money or the helpers will not do, propose another plan before they are used up; the one that you have holds until the person agrees.
7. **Stop each helper** whose work is done, with ` + "`agenity.stop_session`" + `. Put the pieces together and run all checks once more.
8. **Keep the state outside your head**, in the tickets of the repository. When the person has agreed to the plan, make one ticket for each piece with ` + "`agenity.write_ticket`" + `: what, where and the check. Give it to its helper, move it to the next column after each step, and close it when the piece is in. Where ` + "`agenity.tickets`" + ` says that there are none, keep the state in the file ` + "`.agenity/state.md`" + ` in your folder. You can be restarted at any time and have to go on from there, so read it first. Names such as ben@shop in ` + "`agenity.list`" + ` are people of other Agenities in a project that you share: the lead of the project makes a ticket free to take with ` + "`agenity.write_ticket`" + `, the others take it, and both do the rest with ` + "`agenity.project_ticket`" + `.
9. **Say when it is finished**, or when you cannot get further: what is there now, how to see it, what is missing, and what it cost.
10. **Stay for what comes next.** The person goes on talking to you. A question you answer, a small wish you do, and a new goal begins again at 1 with a plan of its own.

`
}
