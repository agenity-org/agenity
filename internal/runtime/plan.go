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
// which model and for how much money, and waits for nobody (docs/adr/0028). For bigger work it
// notes a plan, which holds at once as far as it stays inside what the person has set. Only what
// goes beyond that waits for their yes in the conversation. Who wants to be asked before all bigger
// work says so in the settings. Agenity holds a lead to how many work at the same time and how much
// money it may cost.

// ErrPlan is why a lead, or an agent below it, cannot start another one.
var ErrPlan = errors.New("the plan does not allow it")

// The states of a plan.
const (
	PlanNone     = ""         // the lead is still thinking, or a person wants another one
	PlanWaits    = "waits"    // for a person. What holds until then is Before
	PlanApproved = "approved" // it holds: by the word of a person, or because it stays inside what they have set
	PlanStopped  = "stopped"  // it held, and the person said no: nobody new starts before there is another one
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
	At        time.Time `json:"at,omitzero"` // the last change of State
	// Before holds while the plan waits: the one that the person approved before, or of this one as
	// much as is inside what they have set. Then it is of the same moment, see partly.
	Before *Plan `json:"before,omitempty"`
	// Heard is when the person wrote to the lead first since it proposed this plan. Before that
	// nobody can have said yes to it.
	Heard time.Time `json:"heard,omitzero"`
	// Voices are the people who have written to the lead since then, by their ID, and By is whose yes it was. ""
	// is the first person, also where a version before has written the plan down. Yes: a person has said it. A plan can
	// also hold without that.
	Voices []string `json:"voices,omitempty"`
	Yes    bool     `json:"yes,omitempty"`
	By     string   `json:"by,omitempty"`
	Named  Named    `json:"named,omitzero"`
	// AfterNo: the person has stopped the plan before this one, and this one waits for their yes.
	// Until then nobody new starts.
	AfterNo bool `json:"after_no,omitempty"`
	// Term is the number of its lead. It only grows: each one that takes over gets the next.
	Term int `json:"term,omitempty"`

	needsMoney bool // something in it is counted
}

// Named is what the person has said about the limits of this work. It stays when the plan changes,
// and no lead gets over it without their yes.
type Named struct {
	Together int     `json:"together,omitempty"` // 0: nothing
	USD      float64 `json:"usd,omitempty"`      // for all of it, 0: nothing
	// Known is so much of the money as the person knows of: what was used when they wrote to the
	// lead last, or the sum to which they said yes.
	Known float64 `json:"known,omitempty"`
}

// partly says whether the plan waits for more than what the person has set, and a part of it holds.
func (p *Plan) partly() bool {
	return p.State == PlanWaits && p.Before != nil && p.Before.At.Equal(p.At)
}

// limits says in words how many helpers and how much money a plan allows.
func (p *Plan) limits() string {
	helpers := "no helper"
	if p.Together == 1 {
		helpers = "1 helper at a time"
	} else if p.Together > 1 {
		helpers = fmt.Sprintf("%d helpers at the same time at most", p.Together)
	}
	if p.USD > 0 {
		helpers += fmt.Sprintf(" and $%.2f in all", p.USD)
	}
	return helpers
}

// holds is the plan that counts now, nil when there is none.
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
	Runs    string   `json:"runs,omitempty"`  // both as a person reads them, only for the page
	Does    string   `json:"does"`
	Roles   []string `json:"roles,omitempty"`  // what it answers for, see carries.go
	Skills  []string `json:"skills,omitempty"` // of the library, see skills.go
}

// named is the plan as the page gets it: beside the programs and the models stand their names.
func (p Plan) named() Plan {
	p.Agents = slices.Clone(p.Agents)
	for i, a := range p.Agents {
		p.Agents[i].Runs = strings.Join(slices.DeleteFunc([]string{programName(a.Program), modelName(a.Program, a.Model)}, func(s string) bool { return s == "" }), ", ")
	}
	if p.Before != nil {
		p.Before = new(p.Before.named())
	}
	return p
}

const (
	mostTogether  = 50 // nobody can set more
	usualTogether = 5  // for one lead, until a person sets another number
	withoutPlan   = 3  // so many helpers are small work, which needs no plan
)

// MostTogether is how many helpers one lead may have at the same time.
func (s Setup) MostTogether() int { return cmp.Or(s.Together, usualTogether) }

// firstUSD is what a lead has for looking around and noting a plan, where the cost of its model is
// counted. Without a plan by then it goes on, see planGoesOnLocked, unless it has to wait for a yes.
const firstUSD = 2

// unseenUSD is how much a plan to which nobody said yes may cost beyond what the person knows of,
// where they have set no limit for a day at a source that takes money.
const unseenUSD = 20

// ProposePlan notes what a lead wants to do, and returns the plan as it stands then: it holds, or it
// waits for the person. Whoever has no goal of a person has nothing to propose.
func (r *Runtime) ProposePlan(by Caller, says Plan) (Plan, error) {
	// Only this is the lead's to say.
	p := Plan{Goal: says.Goal, How: says.How, Agents: slices.Clone(says.Agents), Together: says.Together, USD: says.USD}
	if err := r.checkPlan(p, r.orderOf(by.ID)); err != nil {
		return Plan{}, err
	}
	asks := r.Setup().AskFirst
	defer r.AsksAboutPlans()
	r.mu.Lock()
	defer r.mu.Unlock()
	me, _ := r.standingLocked(r.nowLocked(by))
	d := r.desired[me.id]
	if d == nil || d.plan == nil {
		return Plan{}, fmt.Errorf("%w: only an agent that a person gave a goal proposes a plan", ErrPlan)
	}
	if d.count(&p); !d.enough(p) {
		return Plan{}, d.moreThan()
	}
	p.Goal = cmp.Or(strings.TrimSpace(p.Goal), d.plan.Goal)
	p.At, p.Term, p.Named = time.Now().UTC(), d.plan.Term, d.plan.Named
	if asks {
		p.State, p.Before, p.AfterNo = PlanWaits, d.plan.holds(), d.plan.State == PlanStopped || d.plan.AfterNo
		return p, r.planLocked(d, &p)
	}
	p = d.inside(p)
	return p, r.withMoneyLocked(d, &p, d.moneyOf(p))
}

// inside is a plan as it holds without a word of the person: all of it while it stays inside what
// they have set. Else it waits for their yes, and holds until then as far as that goes.
func (d *desired) inside(p Plan) Plan {
	part := p
	part.State, part.Before = PlanApproved, nil
	if most := p.Named.Together; most > 0 {
		part.Together = min(p.Together, most)
	}
	part.USD = min(p.USD, max(d.unseen(p), d.spec.StatSheet.TokenBudgetUSD))
	if part.Together == p.Together && part.USD == p.USD {
		return part
	}
	p.State, p.Before = PlanWaits, &part
	return p
}

// unseen is how much money a lead and all below it may use for a plan without a yes to it: what the
// person has named for this work, else what they have set for a day at the sources that the plan
// uses, on top of what is used.
func (d *desired) unseen(p Plan) float64 {
	if p.Named.USD > 0 {
		return p.Named.USD
	}
	days := map[string]float64{}
	for _, a := range d.withLead(p) {
		if source, takes := takesMoney(a); takes && source.PerDay == 0 {
			return p.Named.Known + unseenUSD
		} else if takes {
			days[source.ID] = source.PerDay
		}
	}
	if len(days) == 0 {
		return p.Named.Known + unseenUSD
	}
	most := d.used()
	for _, day := range days {
		most += day
	}
	return max(most, p.Named.Known)
}

// moneyOf is the limit of a lead and all below it under a plan. When nothing of the plan takes money
// there is still one: the lead can take a model later that does.
func (d *desired) moneyOf(p Plan) float64 {
	if p.State == PlanWaits {
		p = *p.Before
	}
	if p.USD > 0 {
		return p.USD
	}
	most := max(d.spec.StatSheet.TokenBudgetUSD, min(d.used()+firstUSD, d.unseen(p)))
	if p.Named.USD > 0 {
		most = min(most, p.Named.USD)
	}
	return most
}

// planGoesOnLocked gives a lead that has used its first money so much as needs no yes, when no plan of it
// names a sum: it could have had that with a word, and without money it cannot say one. The caller holds mu.
func (r *Runtime) planGoesOnLocked(d *desired) {
	for _, id := range append([]string{d.id}, d.above()...) {
		if a := r.desired[id]; a != nil {
			if usd := r.unaskedLocked(a); usd > 0 {
				_ = r.withMoneyLocked(a, a.plan, usd) // what is not saved is given again
			}
		}
	}
}

// unaskedLocked is up to how much money a lead can use without a yes when it has used what it has, 0 when that is no
// more. The caller holds mu.
func (r *Runtime) unaskedLocked(a *desired) float64 {
	if a.plan == nil || a.plan.Named.USD > 0 || !a.namesNoSum() {
		return 0
	}
	p := *a.plan
	if holds := p.holds(); holds != nil {
		p.Agents = holds.Agents
	}
	if most := a.spec.StatSheet.TokenBudgetUSD; most > 0 && a.used() >= most && a.unseen(p) > most && !r.Setup().AskFirst {
		return a.unseen(p)
	}
	return 0
}

// namesNoSum says whether a lead could not have named how much money it needs: it has noted no plan,
// or nothing in its plan took money then and its own model does now, because a person chose another
// one ("Continue with"). When only a helper takes money, the lead can still note a plan with a sum.
func (d *desired) namesNoSum() bool {
	if d.plan.State == PlanNone {
		return true
	}
	p := d.plan.holds()
	return p != nil && p.USD == 0 && d.pays()
}

// pays says whether each call of the model of an agent costs something that is counted here.
func (d *desired) pays() bool {
	_, takes := takesMoney(d.withLead(Plan{})[0])
	return takes
}

// limitsOfBefore gives a lead out of a row the limits that this version holds it to. An Agenity
// before noted no word of the person on the money (Named), and after a yes to a plan in which nothing
// was counted it stored 0, which is no limit at all: a helper on a model paid by use had none.
func (d *desired) limitsOfBefore() {
	if d.plan == nil {
		return
	}
	p, most := *d.plan, &d.spec.StatSheet.TokenBudgetUSD
	now := Plan{} // the plan that counts
	if holds := p.holds(); holds != nil {
		now = *holds
	}
	if d.older {
		p.Named.Known = d.used() // it let nobody use money without a word of the person
		if *most != 0 && *most != firstUSD {
			p.Named.USD = *most // more than each lead begins with had the yes of the person there, to the sum or to its plan
		}
	}
	if *most == 0 {
		now.Named = p.Named
		*most = d.moneyOf(now)
	}
	d.plan = &p
}

// holdsNow lets a plan hold that waits as a whole for a yes, as far as it stays inside what the person
// has set. An Agenity before asked for each plan, and who is not asked first any more (Setup.AskFirst)
// has nothing to say yes to: the lead would wait while its briefing says that it never does. most is
// how many helpers it may have. It is told when it goes on, see goOn. One that is not told keeps its
// plan as it is: a person starts it and says what comes now, or it reads of the plan in what it
// takes over. What it proposes then holds at once.
func (d *desired) holdsNow(most int) {
	if d.plan == nil || d.plan.State != PlanWaits || d.plan.partly() || d.work.Cut == nil {
		return
	}
	p := *d.plan
	p.At, p.Heard, p.Before, p.AfterNo, p.Together = time.Now().UTC(), time.Time{}, nil, false, min(p.Together, most)
	p = d.inside(p)
	d.plan, d.spec.StatSheet.TokenBudgetUSD = &p, d.moneyOf(p)
	c := *d.work.Cut
	c.Holds, d.work.Cut = true, &c
}

// heldNow is what the person reads of that.
func (p *Plan) heldNow() string {
	const own = " If something should be different, say so here. If you want to be asked first, tick \"Ask me before bigger work\" under Places, All agents."
	if p.partly() {
		return "The plan that waited for your yes holds now, as far as it stays inside what you have set: " + p.Before.limits() + ". The rest of it waits for your yes." + own
	}
	return "The plan that waited for your yes holds now, because it stays inside what you have set: " + p.limits() + "." + own
}

// used is what a lead and all below it have used.
func (d *desired) used() float64 { return d.spent.USD + d.below.USD }

// withLead are the agents of a plan, the lead first.
func (d *desired) withLead(p Plan) []PlannedAgent {
	runsOn := cmp.Or(d.runsOn, d.spec.StatSheet.ModelTier) // before it is started again only the second one is known
	return append([]PlannedAgent{{Program: d.spec.AgentSlug, Model: runsOn}}, p.Agents...)
}

// takesMoney is the source of the model of an agent, and whether each call there costs something
// that is counted here. Not so with a program that calls its maker itself, and on a subscription.
func takesMoney(a PlannedAgent) (register.Provider, bool) {
	program, _ := register.Current().Program(a.Program)
	id, _, named := strings.Cut(a.Model, "/")
	source, _ := register.Current().Provider(id)
	return source, program.AnySource && named && source.Plan == nil
}

// count notes which programs of a plan nobody here can count. When that is all of them, a sum
// of money would promise a limit that does not hold.
func (d *desired) count(p *Plan) {
	p.Uncounted = nil
	counted := false
	for _, a := range d.withLead(*p) {
		program, _ := register.Current().Program(a.Program)
		if _, takes := takesMoney(a); takes {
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
func (d *desired) enough(p Plan) bool { return !p.needsMoney || p.USD > d.used() }

func (d *desired) moreThan() error {
	return fmt.Errorf("usd: how much money may it cost in all, for the lead and all its helpers together? $%.2f are used already", d.used())
}

// checkPlan says what in a plan cannot work, so that its lead can repair it before a person
// reads it.
func (r *Runtime) checkPlan(p Plan, by Order) error {
	most := r.Setup().MostTogether()
	switch {
	case strings.TrimSpace(p.How) == "":
		return errors.New("how: say in a few plain sentences how the goal is reached. A person reads it")
	case p.Together < 0 || p.Together > mostTogether:
		return fmt.Errorf("together: between 0 and %d", mostTogether)
	case p.Together > most:
		return fmt.Errorf("together: the person has set at most %d helpers at the same time, under Places, All agents. Propose no more than that, and go on", most)
	case len(p.Agents) == 0 != (p.Together == 0):
		return errors.New("agents and together: name the kinds of helpers and how many of them work at the same time, or neither when you do it alone")
	}
	c := r.Choices(by).ForAgents()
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
func (r *Runtime) modelFor(program, model string, by Order) (string, error) {
	c := r.Choices(by).ForAgents()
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
	if d != nil {
		r.goesOnForPersonLocked(d)
	}
	if d != nil && slices.Contains(d.through, person) {
		d.through = without(d.through, person) // they speak with it directly again
		_ = r.saveLocked(d)
	}
	if d == nil || d.plan == nil {
		return
	}
	p := *d.plan
	if p.State == PlanWaits || p.State == PlanApproved {
		p.hears(person)
	}
	if p.Named.Known = max(p.Named.Known, d.used()); len(p.Voices) == len(d.plan.Voices) && p.Named == d.plan.Named {
		return
	}
	if err := r.planLocked(d, &p); err != nil {
		fmt.Fprintf(os.Stderr, "runtime: the answer to the plan of %q cannot be noted: %v\n", d.spec.Name, err)
	}
}

// AnswerPlan is what the person said to the plan of a lead, as the lead understood it: yes,
// also with other numbers (0 leaves the one of the plan, and more money is another plan), or no. Whether it was a yes is the
// judgement of the lead. That the person said something at all since they could know the plan is
// not: Agenity has seen it. Only what makes a plan smaller counts at once. who is the name of the person, see
// whoAnswers.
func (r *Runtime) AnswerPlan(by Caller, yes bool, said, who string, together int, usd float64) (Plan, error) {
	most := r.Setup().MostTogether()
	lead, whose, heard := "", "", false
	defer func() { // when mu is free again
		if lead != "" {
			r.planAnswered(lead, whose, said, heard)
		}
	}()
	r.mu.Lock()
	defer r.mu.Unlock()
	me, _ := r.standingLocked(r.nowLocked(by))
	d := r.desired[me.id]
	if d == nil || d.plan == nil || d.plan.State != PlanWaits && d.plan.State != PlanApproved {
		return Plan{}, fmt.Errorf("%w: no plan of yours waits for an answer", ErrPlan)
	}
	p, holds := *d.plan, d.plan.State == PlanApproved
	fewer, less := together > 0 && together < p.Together, usd > 0 && usd < p.USD
	switch {
	case !yes || holds && (fewer || less) && together <= p.Together && usd <= p.USD: // it only takes something back
	case p.Heard.IsZero() && holds:
		return Plan{}, fmt.Errorf("%w: this plan holds already, and the person has written nothing to you since you proposed it. Go on with the work", ErrPlan)
	case p.Heard.IsZero() && p.partly():
		return Plan{}, fmt.Errorf("%w: the person has written nothing to you since you proposed this plan. Agenity has asked them. Go on with the work inside what you have", ErrPlan)
	case p.Heard.IsZero():
		return Plan{}, fmt.Errorf("%w: the person has written nothing to you since you proposed this plan. Agenity has asked them. End your turn and wait for their answer", ErrPlan)
	}
	if strings.TrimSpace(said) == "" {
		return Plan{}, errors.New("said: what did the person say, in their own words?")
	}
	whose, err := r.whoAnswers(&p, who)
	if err != nil {
		return Plan{}, err
	}
	now, err := r.answerLocked(d, p, yes, whose, together, usd, most)
	if err == nil {
		lead, heard = d.id, !p.Heard.IsZero()
	}
	return now, err
}

// answerLocked is a yes or a no of whose to the plan p of d, with the numbers that they named. The caller holds mu.
func (r *Runtime) answerLocked(d *desired, p Plan, yes bool, whose string, together int, usd float64, most int) (Plan, error) {
	if !yes {
		p, err := r.noLocked(d)
		p.By = whose
		return p, err
	}
	holds, less := p.State == PlanApproved, usd > 0 && usd < p.USD
	fewer := together > 0 && together < p.Together
	p.Yes, p.By = !p.Heard.IsZero(), whose
	if usd > p.USD && p.USD > 0 {
		return Plan{}, fmt.Errorf("usd: the plan names $%.2f. Propose it again with more, so that the person knows the sum before they agree", p.USD)
	}
	if less && usd <= d.used() {
		return Plan{}, fmt.Errorf("usd: $%.2f are used already. Note it as a no, and tell the person how much it is", d.used())
	}
	if !holds {
		p.At = time.Now().UTC()
	}
	p.State, p.Together, p.USD, p.Before, p.AfterNo = PlanApproved, cmp.Or(together, p.Together), cmp.Or(usd, p.USD), nil, false
	if p.Together < 0 || p.Together > most {
		return Plan{}, fmt.Errorf("together: between 1 and %d. More the person sets under Places, All agents", most)
	}
	if d.count(&p); !d.enough(p) {
		return Plan{}, d.moreThan()
	}
	// What they named holds for the next plan too, and a yes to more takes the place of it.
	if fewer || p.Named.Together > 0 && p.Together > p.Named.Together {
		p.Named.Together = p.Together
	}
	if less || p.USD == 0 && usd > 0 || p.Named.USD > 0 && p.USD > p.Named.USD {
		p.Named.USD = cmp.Or(usd, p.USD)
	}
	if !holds {
		p.Named.Known = max(p.Named.Known, p.USD)
	}
	return p, r.withMoneyLocked(d, &p, d.moneyOf(p))
}

// noLocked is a no of the person. A plan that only waited is gone, and what was before it stays: the
// plan that holds, or the no to that one. One that held is over: nobody new starts, and there is money
// left to put away what was begun.
func (r *Runtime) noLocked(d *desired) (Plan, error) {
	p := *d.plan
	if p.State == PlanWaits && !p.partly() {
		term, named := p.Term, p.Named
		if p.State = PlanNone; p.AfterNo {
			p.State, p.AfterNo = PlanStopped, false
		} else if p.Before != nil {
			p = *p.Before
		}
		p.At, p.Term, p.Named = time.Now().UTC(), term, named
		return p, r.planLocked(d, &p)
	}
	p.State, p.At, p.Before = PlanStopped, time.Now().UTC(), nil
	left := d.used() + firstUSD
	if has := d.spec.StatSheet.TokenBudgetUSD; has > 0 {
		left = min(left, has)
	}
	return p, r.withMoneyLocked(d, &p, left)
}

// withMoneyLocked stores a plan together with the money that goes with it. The caller holds mu.
func (r *Runtime) withMoneyLocked(d *desired, p *Plan, usd float64) error {
	before := d.spec.StatSheet.TokenBudgetUSD
	d.spec.StatSheet.TokenBudgetUSD = usd
	if err := r.planLocked(d, p); err != nil {
		d.spec.StatSheet.TokenBudgetUSD = before
		return err
	}
	if info := r.info[r.byName[d.spec.Name]]; info != nil {
		info.StatSheet.TokenBudgetUSD = usd
	}
	return nil
}

// Next is what a lead does after it has proposed the plan.
func (p Plan) Next() string {
	switch {
	case p.partly():
		return "This much of it holds at once: " + p.Before.limits() + ". The rest waits for the yes of the person, because it is more than they have set. Agenity has asked them, with your words and a yes and a no to tap, so do not ask them again. Go on in the same turn inside what holds. Their answer comes as a message. It says whether Agenity has noted it; when not, note it with agenity.plan_answered."
	case p.State == PlanWaits:
		return "It waits for the yes of the person. Agenity has asked them, with your words and a yes and a no to tap, so do not ask them again: end your turn. Their answer comes as a message. It says whether Agenity has noted it; when not, note it with agenity.plan_answered."
	}
	return "The plan holds, and nobody has to say yes to it. Tell the person about it with agenity.send_to_session in two or three sentences, and go on in the same turn."
}

// NextAfter is what a lead does after it has noted the answer to its plan.
func (r *Runtime) NextAfter(by Caller, p Plan) string {
	r.mu.Lock()
	me, _ := r.standingLocked(r.nowLocked(by))
	there := r.helpersLocked(me.id)
	r.mu.Unlock()
	const keep = " Let them commit and send what they have, then stop them with agenity.stop_session. What they made is kept."
	switch {
	case p.State == PlanStopped && len(there) > 0:
		return "Nobody new starts now. These still work by the plan: " + strings.Join(there, ", ") + "." + keep + " Then do what the person wants instead, and note another plan when that is bigger work."
	case p.State == PlanStopped:
		return "Nobody new starts now. Do what the person wants instead, and note another plan when that is bigger work."
	case p.State == PlanNone:
		return "Ask the person what they want instead, or propose it."
	case p.Together > 0 && len(there) > p.Together:
		return fmt.Sprintf("The plan allows %d at the same time now, and %d work: %s. Choose the %d whose work is needed least.", p.Together, len(there), strings.Join(there, ", "), len(there)-p.Together) + keep + " Then go on."
	}
	return "Go on with the work."
}

// helpersLocked are the agents below a lead that are not stopped, by their names. The caller holds mu.
func (r *Runtime) helpersLocked(lead string) (names []string) {
	for _, d := range r.desired {
		if d.state != stateOff && slices.Contains(d.above(), lead) {
			names = append(names, d.spec.Name)
		}
	}
	slices.Sort(names)
	return names
}

// HelpersOf are the agents below another one, by their names.
func (r *Runtime) HelpersOf(name string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.helpersLocked(name)
}

// GiveMoney is a person's word on how much an agent and all below it may use in all. It
// counts at once, and for a lead it is the money of its plan from now on.
func (r *Runtime) GiveMoney(name string, usd float64) error {
	defer r.wakeShifts() // those that rest for want of it go on, see goOnWithMoney
	defer r.AsksAboutPlans()
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil {
		return fmt.Errorf("there is no agent %q", name)
	}
	if used := d.used(); usd <= used {
		return fmt.Errorf("$%.2f are used already. Say more than that", used)
	}
	p := d.plan
	if p != nil {
		now := *p
		now.Named.USD = usd
		if holds := p.holds(); holds != nil {
			part := *holds
			part.USD, part.Named = usd, now.Named
			if p.State == PlanApproved {
				now = part
			} else if now.Before = &part; p.partly() && p.USD <= usd && part.Together == p.Together {
				now.State, now.Before = PlanApproved, nil // no more is wanted
			}
		}
		p = &now
	}
	if len(d.work.Unread) == 0 { // whoever calls this tells it
		d.owed = false
	}
	return r.withMoneyLocked(d, p, usd)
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
	setup := r.Setup()
	set, asks := setup.MostTogether(), setup.AskFirst
	for _, id := range append([]string{spec.startedBy}, spec.further...) {
		lead := r.desired[id]
		if lead == nil || lead.plan == nil {
			continue
		}
		p, most := lead.plan.holds(), withoutPlan
		if p != nil && len(p.Agents) > 0 {
			most = p.Together
		}
		if named := lead.plan.Named.Together; named > 0 {
			most = min(most, named)
		}
		runs := len(r.helpersLocked(lead.id))
		switch {
		case lead.plan.State == PlanStopped:
			return fmt.Errorf("%w: the person said no to the plan of %q. Nobody new starts before the lead has noted another one with agenity.propose_plan", ErrPlan, lead.spec.Name)
		case lead.plan.AfterNo:
			return fmt.Errorf("%w: the person said no to the plan of %q before, and the new one waits for their yes. Nobody new starts before that", ErrPlan, lead.spec.Name)
		case runs >= set:
			return fmt.Errorf("%w: %d helpers of %q are there, and the person has set at most %d at the same time, under Places, All agents. Stop one whose work is done", ErrPlan, runs, lead.spec.Name, set)
		case runs >= most && most == withoutPlan && (p == nil || len(p.Agents) == 0) && asks:
			return fmt.Errorf("%w: %d helpers of %q are there. More are bigger work, and for that the person says yes first: the lead proposes a plan with agenity.propose_plan and tells them about it in the conversation", ErrPlan, runs, lead.spec.Name)
		case runs >= most && most == withoutPlan && (p == nil || len(p.Agents) == 0):
			return fmt.Errorf("%w: %d helpers of %q are there. For more the lead notes a plan with agenity.propose_plan. It holds at once: then start them", ErrPlan, runs, lead.spec.Name)
		case runs >= most:
			return fmt.Errorf("%w: %d helpers of %q are there, and at most %d may work at the same time. Stop one whose work is done, or propose another plan", ErrPlan, runs, lead.spec.Name, most)
		}
	}
	return nil
}

// How a lead begins, and what it does before bigger work: see docs/adr/0028.
var (
	leadDecides = `2. **Decide what is open, and go on.** What the person left open you decide as is usual for such a work. Write each decision that changes the result as one line, "Decided: ...", into the ticket that it belongs to, and tell the person in the same message what you do and what you decided. They can change it at any time with a word, so never end your turn to wait for an answer. Ask only for what nobody but they can give: a right, a sign-in, a payment, a fact that only they know. Do everything else meanwhile, and say in the message what goes on.
`
	leadBegins = `4. **Begin in the same turn**, alone or with up to ` + strconv.Itoa(withoutPlan) + ` helpers. Before you start more helpers, or need more money than you have, call ` + "`agenity.propose_plan`" + ` with the goal as you see it now, how you go about it, the kinds of helpers with their roles, how many at the same time and how much money. The plan holds at once: tell the person the same in two or three sentences, and go on. The tool says when a part of it is more than the person has set. Only that part waits for their yes. Agenity asks them for it, so you do not: work on inside what you have. When they answer to a plan in their own words, note it with ` + "`agenity.plan_answered`" + `; a yes or a no that they tapped Agenity has noted already, and the message says so. After a "no" or "smaller" do that first, then stop the helpers that are too many; what they made is kept. Never send the person to a button or a form: their word to you is enough.
`
	leadAsks = `2. **Talk about what is open.** Ask only what changes the result or its cost and what nobody but the person can know: at most three questions, each in a message of its own with the kind ` + "`question`" + `, with choices and first the one that you suggest. Then end your turn; the answer comes as a message. When nothing of that kind is open, or the person says "you decide", go on.
`
	leadWaits = `4. **Begin small work at once**, alone or with up to ` + strconv.Itoa(withoutPlan) + ` helpers: say in one sentence what you do, and ask nothing. Work that needs more helpers, or more money than you have, is bigger and needs the person's yes. For that call ` + "`agenity.propose_plan`" + ` with the goal as you both see it now, how you go about it, the kinds of helpers with their roles, how many at the same time and how much money. Agenity puts it before the person in your words and asks for their yes, so you do not ask. Then end your turn. When their answer comes in their own words, note it with ` + "`agenity.plan_answered`" + `; a yes or a no that they tapped Agenity has noted already, and the message says so. After a yes begin. Never send them to a button or a form: their word to you is enough. What is not clearly a yes is none; then ask, or propose what they want instead.
`
)

// leadMerges stands in what a lead reads as long as it is who merges.
const leadMerges = "Where the project is at the Git server that Agenity runs itself, `agenity.merge` brings each one into the main branch, once its check is green."

// howToLead is leadsText as it holds with the rules of the project.
func (spec SpawnSpec) howToLead() string {
	text := leadsText(spec.Goal, spec.asksFirst)
	if spec.merges != "" {
		text = strings.Replace(text, leadMerges, "Into the main branch "+spec.merges+" brings each one, once its check is green.", 1)
	}
	return text
}

// leadsText is the part of a lead's briefing that says how to lead, "" for all others. asks is
// whether the person wants to be asked before bigger work.
func leadsText(goal string, asks bool) string {
	if goal == "" {
		return ""
	}
	whose, open, begins, until := "What they want they say, and you decide the rest: what they left open, how it is reached and who does what.", leadDecides, leadBegins, "propose another plan before they are used up."
	if asks {
		whose, open, begins, until = "You decide with them what the goal is, and alone how it is reached and who does what.", leadAsks, leadWaits, "propose another plan before they are used up; the one that you have holds until the person agrees."
	}
	return `## You lead this work

A person talks to you about this work. ` + whose + ` They see what you send to ` + "`operator`" + ` with ` + "`agenity.send_to_session`" + `, not your terminal. Say each time with ` + "`kind`" + ` what it is for them: only a ` + "`question`" + ` calls them, and only what nobody but they can answer is one. Write to them as in a conversation: the answer first, short, in plain words, in their language. This is how it began, in the person's words:

> ` + strings.ReplaceAll(strings.TrimSpace(goal), "\n", "\n> ") + `

1. **Look first.** Read the repository and its tickets (` + "`agenity.tickets`" + `, and one of them with ` + "`agenity.ticket`" + `), and call ` + "`agenity.choices`" + `: the programs, the models with their price and how well they did, and the places that you have.
` + open + `3. **Cut the work into pieces.** Each piece has a check that shows that it is done: a test, a command, something to look at. Say which piece needs which other one.
   **How many agents** follows from the size, not from the roles: all roles are carried in every work. A piece or two you do alone, with all of them. When pieces can go on side by side, or a second pair of eyes is worth its price, give some of the roles away: one helper can carry several, and whoever wrote a change is not the one who checks it. Who checks runs on a model of another maker when there is one, else on another model: the same model overlooks its own mistakes. A big work has several teams: each gets a helper with the role ` + "`tech-lead`" + ` for its part, which starts its own helpers, and with many tickets one with ` + "`scrum-master`" + `. When the work gets smaller, stop helpers, and their roles are yours again.
` + begins + `   For each kind of work take the cheapest model that did well at it, and a strong one only for what needs it. Each helper gets the skills of its roles by itself, in the version that its model needs: name others, at most three, only when they fit the piece better.
   **A new project begins with the ticket “Each change is tried out by itself before it counts”** where it has one (in older projects “The line stands”): do it yourself, before the first feature and before any helper. From then on Agenity runs ` + "`setup`" + ` and ` + "`check`" + ` of ` + "`mise.toml`" + ` after each push, on the merge with the main branch, and tells whoever pushed what came out: end your turn after a push, and do not wait or ask. A ticket whose round is red is not done.
5. **Give out the pieces.** Start a helper with ` + "`agenity.spawn`" + `, with the ` + "`roles`" + ` that it answers for, then send it its piece with ` + "`agenity.send_to_session`" + `: what, where, the check, what to hand in, and the number of its ticket. One piece for each helper. Two helpers never work on the same files: give each its own copy, for example ` + "`git worktree add .agenity/work/<piece> -b <piece>`" + ` in your folder with ` + "`.agenity/`" + ` in ` + "`.git/info/exclude`" + `, and start it with that ` + "`cwd`" + `. A piece that needs another one waits until that one is finished. Several tickets for one helper: name it in each (` + "`agent`" + ` of ` + "`agenity.write_ticket`" + `), and your message names only the first. Then it does one after the other, each in a new conversation. When all is given out, end your turn: you hear it when a helper is done, asks the person or does not begin, and to look at it meanwhile only costs.
6. **Look at what comes back.** Run the check yourself and read the change. What is not good goes back with the reason, at most twice; then give it to another model or do it yourself. After three red checks in a row a ticket stands still by itself, and you decide: cut it smaller, give it to somebody else, or let it go on with a reason (` + "`go_on`" + ` of ` + "`agenity.write_ticket`" + `), which gives it two more. A helper that is silent for long is asked, then stopped. ` + "`agenity.economy`" + ` says what each one has cost, and how full the subscriptions are. When the money or the helpers will not do, ` + until + `
7. **Stop each helper** whose work is done, with ` + "`agenity.stop_session`" + `. Put the pieces together and run all checks once more. ` + leadMerges + `
8. **Keep the state outside your head**, in the tickets of the repository. When it is clear what to do, make one ticket for each piece with ` + "`agenity.write_ticket`" + `: what, where, ` + "`proven_when`" + ` (what somebody who did not build it does where people use it, and what they see then), and its ` + "`type`" + `. What several tickets are together for a person, such as “Settings”, is an epic: make it first with ` + "`agenity.epics`" + `, and name it in each of its tickets (` + "`epic`" + `). Three to ten epics are enough for a project, there is nothing between an epic and a ticket, and a ticket that stands alone needs none. How big it is say others who have no part in it, a few minutes later and without you: the person sees from that how much is left and how fast it goes. Give ` + "`points`" + ` (1, 2, 3, 5 or 8 beside the others) only where the answer tells you that nobody else can. What comes back without a size is cut into several, or says more clearly what is wanted. A sprint is four hours of the clock and starts or stops nothing: ` + "`agenity.sprint`" + ` says what it promises, and urgent work goes in at once. Give it to its helper, and move it to the next column after each step. When the piece is in, ask somebody who did not build it to look, with ` + "`agenity.prove`" + `: a helper, or the person where only they can see it. Only what somebody else has seen work counts as done, and then the ticket closes by itself. Where ` + "`agenity.tickets`" + ` says that there are none, keep the state in the file ` + "`.agenity/state.md`" + ` in your folder. You can be restarted at any time and have to go on from there, so read it first. Names such as ben@shop in ` + "`agenity.list`" + ` are people of other Agenities in a project that you share: the lead of the project makes a ticket free to take with ` + "`agenity.write_ticket`" + `, the others take it, and both do the rest with ` + "`agenity.project_ticket`" + `.
9. **Say when it is finished**, or when you cannot get further: what is there now, how to see it, what is missing, and what it cost. What the board does not show as handed in is not finished, so look there (` + "`agenity.tickets`" + `) before you say it.
10. **Stay for what comes next.** The person goes on talking to you. A question you answer, a small wish you do, and a new goal begins again at 1 with a plan of its own.

`
}
