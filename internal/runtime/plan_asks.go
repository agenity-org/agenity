package runtime

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
)

// A plan that waits for a yes is a question to the person (docs/adr/0028, 9). Agenity asks it itself the moment that the
// plan waits: work that stands still until somebody says a word must not depend on whether a lead has asked in the right
// form. It is one of the questions of the person like every other one (docs/adr/0031), and it lasts as long as its plan waits.
//
// A yes or a no under that question counts at once. Whatever else they say goes to the lead, who notes it.

// What the person can choose from.
const (
	planYes = "Yes"
	planNo  = "No"
)

// PlanWord reads such an answer. Other words are for the lead to understand.
func PlanWord(answer string) (is, yes bool) {
	answer = strings.Trim(answer, " \n.!")
	yes = strings.EqualFold(answer, planYes)
	return yes || strings.EqualFold(answer, planNo), yes
}

// mark names the plan that waits in the question about it: the next plan of the same words is another one.
func (p *Plan) mark() string { return p.At.Format(time.RFC3339Nano) }

// size says for the person how much a plan takes.
func (p *Plan) size() string {
	who := "The lead alone"
	if p.Together == 1 {
		who = "One helper at a time"
	} else if p.Together > 1 {
		who = fmt.Sprintf("At most %d helpers at the same time", p.Together)
	}
	if p.USD > 0 {
		who += fmt.Sprintf(", and at most $%.2f in all", p.USD)
	}
	return who
}

// asks is the question whether a plan that waits may hold. Its first paragraph alone says what is asked.
func (p *Plan) asks() foryou.Item {
	q := foryou.Item{Plan: p.mark(), Choices: []string{planYes, planNo}, Why: "You want to be asked before bigger work.", Meanwhile: "nothing of it begins.",
		Text: "Do you say yes to this plan? " + p.size() + ".\n\n" + strings.TrimSpace(p.How)}
	switch {
	case p.partly():
		size := p.Before.size()
		q.Why, q.Meanwhile = "It is more than you have set.", "the work goes on with less: "+strings.ToLower(size[:1])+size[1:]+"."
	case p.AfterNo:
		q.Meanwhile = "nobody new starts."
	case p.Before != nil:
		q.Meanwhile = "the plan before it holds."
	}
	return q
}

// AsksAboutPlans puts each plan that waits before the person who has ordered it, once, and ends the questions about plans that
// wait no more. Whatever changes a plan calls it, and somebody does so each minute, see KeepsForYou.
func (r *Runtime) AsksAboutPlans() {
	type one struct {
		lead string
		q    foryou.Item
		at   time.Time
	}
	var ask []one
	waits, over := map[string]string{}, map[string]string{} // by the lead: the mark of its plan, and why the question is over
	r.mu.Lock()
	for id, d := range r.desired {
		switch {
		case d.plan == nil: // it leads nothing, and is asked for nothing
		case d.led != "":
			over[id] = "Another agent leads this now."
		case d.plan.State == PlanWaits:
			waits[id], over[id] = d.plan.mark(), "There is another plan now."
			if !d.stopped { // whoever starts it again says what comes
				ask = append(ask, one{d.spec.Name, d.plan.asks(), d.plan.At})
			}
		case d.plan.State == PlanApproved:
			over[id] = "The plan holds now."
		default:
			over[id] = "This plan is off."
		}
	}
	r.mu.Unlock()
	for id, why := range over {
		r.endsAll(foryou.Closed, why, func(q foryou.Item) bool { return q.Plan != "" && q.By == id && q.Plan != waits[id] })
	}
	slices.SortFunc(ask, func(a, b one) int { return a.at.Compare(b.at) })
	for _, a := range ask {
		r.AsksPerson(a.lead, a.q)
	}
}

// planAnswered ends the question about the plan of a lead that has noted what whose said to it.
func (r *Runtime) planAnswered(lead, whose, said string, heard bool) {
	for _, q := range r.forYou.Waiting(foryou.Question) {
		if q.Plan == "" || q.By != lead {
			continue
		}
		how, words := foryou.Found, "The plan is answered already."
		if heard && whose == q.Person {
			how, words = foryou.InTheChat, said
		}
		if q, ended := r.forYou.End(q.ID, how, words, time.Now()); ended {
			r.wakeForPerson(q.Team)
		}
	}
}

// SaysToPlan is the yes or the no of a person under the question about a plan. It is as good as the one that a lead notes, and
// holds without it.
func (r *Runtime) SaysToPlan(q foryou.Item, person string, yes bool) error {
	most := r.Setup().MostTogether()
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[q.By]
	if d == nil || d.plan == nil || d.led != "" || d.plan.State != PlanWaits || d.plan.mark() != q.Plan {
		return errors.New("this plan does not wait any more")
	}
	p := *d.plan
	p.hears(person)
	_, err := r.answerLocked(d, p, yes, person, 0, 0, most)
	return err
}

// NextOnPlan is what a lead reads with the answer to the question about its plan.
func (r *Runtime) NextOnPlan(q foryou.Item) string {
	r.mu.Lock()
	d := r.desired[q.By]
	var p Plan
	if d != nil && d.plan != nil {
		p = *d.plan
	}
	r.mu.Unlock()
	if p.State == PlanWaits && p.mark() == q.Plan {
		return "Note it with agenity.plan_answered."
	}
	return "Agenity has noted it. " + r.NextAfter(Caller{ID: q.By}, p)
}
