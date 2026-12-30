package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// A lead is an agent that got a goal in place of a task. It decides who works on it, with
// which model and for how much money. Small work it begins at once. For bigger work it tells the
// person its plan in the conversation, and their yes there is enough. Agenity holds it to how
// many work at the same time and how much money it may cost.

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
	// Heard is when the person wrote to the lead first since it proposed this plan. Before that
	// nobody can have said yes to it.
	Heard time.Time `json:"heard,omitzero"`
	// Voices are the people who have written to the lead since then, by their ID, and By is whose yes it was. ""
	// is the first person, also where a version before has written the plan down.
	Voices []string `json:"voices,omitempty"`
	By     string   `json:"by,omitempty"`
	// Term is the number of its lead. It only grows: each one that takes over gets the next.
	Term int `json:"term,omitempty"`

	needsMoney bool // something in it is counted
}

// holds is what a person approved, nil when there is nothing.
func (p *Plan) holds() *Plan {
	if p != nil && p.State != PlanApproved {
		return p.Before
	}
	return p
}

// PlannedAgent is a kind of helper that the lead has in mind. The person reads it.
type PlannedAgent struct {
	Program string   `json:"program"`
	Model   string   `json:"model,omitempty"` // as agenity.choices names it
	Does    string   `json:"does"`
	Roles   []string `json:"roles,omitempty"`  // what it answers for, see carries.go
	Skills  []string `json:"skills,omitempty"` // of the library, see skills.go
}

const (
	mostTogether  = 50 // nobody can set more
	usualTogether = 5  // for one lead, until a person sets another number
	withoutPlan   = 3  // so many helpers are small work, for which nobody has to be asked
)

// MostTogether is how many helpers one lead may have at the same time.
func (s Setup) MostTogether() int { return cmp.Or(s.Together, usualTogether) }

// firstUSD is what a lead may use to look around and to propose a plan, where the cost of its
// model is counted.
const firstUSD = 2

// ProposePlan puts what a lead wants to do before a person. Whoever has no goal of a person
// has nothing to propose.
func (r *Runtime) ProposePlan(by Caller, p Plan) error {
	p.Agents = slices.Clone(p.Agents) // checkPlan writes the names of the models as their programs call them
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
	p.Heard, p.Voices, p.By = time.Time{}, nil, "" // whatever the lead says about that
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
	most := r.Setup().MostTogether()
	switch {
	case strings.TrimSpace(p.How) == "":
		return errors.New("how: say in a few plain sentences how the goal is reached. A person reads it")
	case p.Together < 0 || p.Together > mostTogether:
		return fmt.Errorf("together: between 0 and %d", mostTogether)
	case p.Together > most:
		return fmt.Errorf("together: the person has set at most %d helpers at the same time, in the settings under All agents", most)
	case len(p.Agents) == 0 != (p.Together == 0):
		return errors.New("agents and together: name the kinds of helpers and how many of them work at the same time, or neither when you do it alone")
	}
	c := r.Choices().ForAgents()
	for n, a := range p.Agents {
		i := slices.IndexFunc(c.Programs, func(one ProgramChoice) bool { return one.ID == a.Program })
		if i < 0 {
			return fmt.Errorf("agents: the program %q cannot be used here. agenity.choices names those that can", a.Program)
		}
		a.Model = register.Current().OwnName(c.Programs[i].Program, a.Model)
		if err := c.Programs[i].takes(c.Providers, a.Model); err != nil {
			return fmt.Errorf("agents: %w", err)
		}
		p.Agents[n].Model = a.Model
		if strings.TrimSpace(a.Does) == "" {
			return fmt.Errorf("agents: say what the %s helper does", a.Program)
		}
		if err := cmp.Or(r.CheckRoles(a.Roles), r.checkSkills(a.Skills)); err != nil {
			return fmt.Errorf("agents: %w", err)
		}
	}
	return nil
}

// takes says whether the program works with a model of these sources: "source/model", or for
// one with its own sign-in the name alone or none.
func (p ProgramChoice) takes(sources []ProviderChoice, model string) error {
	var has []string
	for _, s := range sources {
		via := p.Providers[s.ID]
		for _, m := range s.Models {
			if via != "" && model == m.ID {
				return nil
			}
			if via != "" && len(has) < 6 {
				has = append(has, m.ID)
			}
		}
		if via == register.Own && model == "" {
			return nil
		}
	}
	return fmt.Errorf("%s cannot use the model %q here. agenity.choices names those that it can, for example %s", p.ID, model, strings.Join(has, ", "))
}

// modelFor is the name of a model that an agent chose for a new one, as the program calls it. One
// that no source here has is refused: the new agent would start and never answer.
func (r *Runtime) modelFor(program, model string) (string, error) {
	c := r.Choices().ForAgents()
	i := slices.IndexFunc(c.Programs, func(one ProgramChoice) bool { return one.ID == program })
	if i < 0 || strings.TrimSpace(model) == "" {
		return model, nil // the start says why the program cannot be used
	}
	model = register.Current().OwnName(c.Programs[i].Program, model)
	return model, c.Programs[i].takes(c.Providers, model)
}

// PersonSaid notes that a person has written to an agent, in the conversation or in its
// terminal. It is named by its name or by the ID of its run.
func (r *Runtime) PersonSaid(agent, person string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(agent)
	if info := r.info[agent]; info != nil {
		d = r.desired[info.AgentID]
	}
	if d != nil && slices.Contains(d.through, person) {
		d.through = without(d.through, person) // they speak with it directly again
		_ = r.saveLocked(d)
	}
	if d == nil || d.plan == nil || d.plan.State != PlanWaits {
		return
	}
	p := *d.plan
	if p.Heard.IsZero() {
		p.Heard = time.Now().UTC()
	} else if len(p.Voices) == 0 {
		p.Voices = []string{""} // a version before has heard the first person, and there was no other
	}
	if slices.Contains(p.Voices, person) {
		return
	}
	p.Voices = append(slices.Clone(p.Voices), person)
	if err := r.planLocked(d, &p); err != nil {
		fmt.Fprintf(os.Stderr, "runtime: the answer to the plan of %q cannot be noted: %v\n", d.spec.Name, err)
	}
}

// AnswerPlan is what the person said to the plan of a lead, as the lead understood it: yes,
// also with other numbers (0 leaves the one of the plan, and more money is another plan), or no. Whether it was a yes is the
// judgement of the lead. That the person said something at all since they could know the plan is
// not: Agenity has seen it. who is the name of the person, see whoAnswers.
func (r *Runtime) AnswerPlan(by Caller, yes bool, said, who string, together int, usd float64) (Plan, error) {
	most := r.Setup().MostTogether()
	r.mu.Lock()
	defer r.mu.Unlock()
	me, _ := r.standingLocked(r.nowLocked(by))
	d := r.desired[me.id]
	if d == nil || d.plan == nil || d.plan.State != PlanWaits {
		return Plan{}, fmt.Errorf("%w: no plan of yours waits for an answer", ErrPlan)
	}
	if d.plan.Heard.IsZero() {
		return Plan{}, fmt.Errorf("%w: the person has written nothing to you since you proposed this plan. Tell them about it with agenity.send_to_session, end your turn and wait for their answer", ErrPlan)
	}
	if strings.TrimSpace(said) == "" {
		return Plan{}, errors.New("said: what did the person say, in their own words?")
	}
	p := *d.plan
	var err error
	if p.By, err = r.whoAnswers(&p, who); err != nil {
		return Plan{}, err
	}
	if p.At = time.Now().UTC(); !yes {
		if p.State = PlanNone; p.Before != nil {
			term, no := p.Term, p.By
			p = *p.Before
			p.Term = term
			err = r.planLocked(d, new(p))
			p.By = no
			return p, err
		}
		return p, r.planLocked(d, &p)
	}
	if usd > p.USD {
		return Plan{}, fmt.Errorf("usd: the plan names $%.2f. Propose it again with more, so that the person knows the sum before they agree", p.USD)
	}
	p.State, p.Together, p.USD, p.Before = PlanApproved, cmp.Or(together, p.Together), cmp.Or(usd, p.USD), nil
	if p.Together < 0 || p.Together > most {
		return Plan{}, fmt.Errorf("together: between 1 and %d. More the person sets in the settings, under All agents", most)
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
// somebody above it is, what counts is how many are below that lead already. What a person starts is always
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
	set := r.Setup().MostTogether()
	for _, id := range append([]string{spec.startedBy}, spec.further...) {
		lead := r.desired[id]
		if lead == nil || lead.plan == nil {
			continue
		}
		p, most := lead.plan.holds(), withoutPlan
		if p != nil && len(p.Agents) > 0 {
			most = p.Together
		}
		runs := 0
		for _, d := range r.desired {
			if d.state != stateOff && slices.Contains(d.above(), lead.id) {
				runs++
			}
		}
		switch {
		case runs >= set:
			return fmt.Errorf("%w: %d helpers of %q are there, and the person has set at most %d at the same time, in the settings under All agents. Stop one whose work is done", ErrPlan, runs, lead.spec.Name, set)
		case runs >= most && most == withoutPlan && (p == nil || len(p.Agents) == 0):
			return fmt.Errorf("%w: %d helpers of %q are there. More are bigger work, and for that the person says yes first: the lead proposes a plan with agenity.propose_plan and tells them about it in the conversation", ErrPlan, runs, lead.spec.Name)
		case runs >= most:
			return fmt.Errorf("%w: %d helpers of %q are there, and the person agreed to %d at the same time. Stop one whose work is done, or propose another plan", ErrPlan, runs, lead.spec.Name, most)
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

A person talks to you about this work. You decide with them what the goal is, and alone how it is reached and who does what. They see what you send to ` + "`operator`" + ` with ` + "`agenity.send_to_session`" + `, not your terminal. Write to them as in a conversation: the answer first, short, in plain words, in their language. This is how it began, in the person's words:

> ` + strings.ReplaceAll(strings.TrimSpace(goal), "\n", "\n> ") + `

1. **Look first.** Read the repository and its tickets (` + "`agenity.tickets`" + `, and one of them with ` + "`agenity.ticket`" + `), and call ` + "`agenity.choices`" + `: the programs, the models with their price and how well they did, and the places that you have.
2. **Talk about what is open.** Ask only what changes the result or its cost and what nobody but the person can know: at most three questions in one message, each with what you suggest. Then end your turn; the answer comes as a message. When nothing of that kind is open, or the person says "you decide", go on.
3. **Cut the work into pieces.** Each piece has a check that shows that it is done: a test, a command, something to look at. Say which piece needs which other one.
   **How many agents** follows from the size, not from the roles: all roles are carried in every work. A piece or two you do alone, with all of them. When pieces can go on side by side, or a second pair of eyes is worth its price, give some of the roles away: one helper can carry several, and whoever wrote a change is not the one who checks it. Who checks runs on a model of another maker when there is one, else on another model: the same model overlooks its own mistakes. A big work has several teams: each gets a helper with the role ` + "`tech-lead`" + ` for its part, which starts its own helpers, and with many tickets one with ` + "`scrum-master`" + `. When the work gets smaller, stop helpers, and their roles are yours again.
4. **Begin small work at once**, alone or with up to ` + strconv.Itoa(withoutPlan) + ` helpers: say in one sentence what you do, and ask nothing. Work that needs more helpers, or more money than you have, is bigger and needs the person's yes. For that call ` + "`agenity.propose_plan`" + ` with the goal as you both see it now, how you go about it, the kinds of helpers with their roles, how many at the same time and how much money, and tell the person the same in the conversation, in two or three sentences. Then end your turn. When their answer comes, in whatever words, note it with ` + "`agenity.plan_answered`" + `, and after a yes begin. Never send them to a button or a form: their word to you is enough. What is not clearly a yes is none; then ask, or propose what they want instead.
   For each kind of work take the cheapest model that did well at it, and a strong one only for what needs it. Each helper gets the skills of its roles by itself, in the version that its model needs: name others, at most three, only when they fit the piece better.
5. **Give out the pieces.** Start a helper with ` + "`agenity.spawn`" + `, with the ` + "`roles`" + ` that it answers for, then send it its piece with ` + "`agenity.send_to_session`" + `: what, where, the check, what to hand in, and the number of its ticket. One piece for each helper. Two helpers never work on the same files: give each its own copy, for example ` + "`git worktree add .agenity/work/<piece> -b <piece>`" + ` in your folder with ` + "`.agenity/`" + ` in ` + "`.git/info/exclude`" + `, and start it with that ` + "`cwd`" + `. A piece that needs another one waits until that one is finished.
6. **Look at what comes back.** Run the check yourself and read the change. What is not good goes back with the reason, at most twice; then give it to another model or do it yourself. A helper that is silent for long is asked, then stopped. ` + "`agenity.economy`" + ` says what each one has cost, and how full the subscriptions are. When the money or the helpers will not do, propose another plan before they are used up; the one that you have holds until the person agrees.
7. **Stop each helper** whose work is done, with ` + "`agenity.stop_session`" + `. Put the pieces together and run all checks once more.
8. **Keep the state outside your head**, in the tickets of the repository. When it is clear what to do, make one ticket for each piece with ` + "`agenity.write_ticket`" + `: what, where, the check, and its ` + "`points`" + `: how big it is beside the others, 1, 2, 3, 5, 8 or 13; what is bigger is cut into several. The person sees from them how much is left and how fast it goes, so give points to every ticket and do not change them afterwards to look better. Give it to its helper, move it to the next column after each step, and close it only when its check has passed and the piece is in: closed means done. Where ` + "`agenity.tickets`" + ` says that there are none, keep the state in the file ` + "`.agenity/state.md`" + ` in your folder. You can be restarted at any time and have to go on from there, so read it first. Names such as ben@shop in ` + "`agenity.list`" + ` are people of other Agenities in a project that you share: the lead of the project makes a ticket free to take with ` + "`agenity.write_ticket`" + `, the others take it, and both do the rest with ` + "`agenity.project_ticket`" + `.
9. **Say when it is finished**, or when you cannot get further: what is there now, how to see it, what is missing, and what it cost.
10. **Stay for what comes next.** The person goes on talking to you. A question you answer, a small wish you do, and a new goal begins again at 1 with a plan of its own.

`
}
