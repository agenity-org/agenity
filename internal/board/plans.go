package board

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The plans of a project (docs/adr/0066): the first one stays as it was, and a new line is drawn only when the person says
// yes to it. What is counted stands in internal/ledger; here is who looks at the clock, asks, and hears the answer.

// Plan is one of them.
type Plan = persistence.PlanRow

// What a plan is.
const (
	PlanStands  = "stands"  // it holds until the next one does
	PlanAsked   = "asked"   // the person has not answered yet
	PlanRefused = "refused" // the person keeps the one before it
	PlanOver    = "over"    // nobody needs it any more, and nobody has answered
)

// How a plan came to be. That Agenity draws one by itself is a third way, which nobody can choose today.
const (
	PlanFirst  = "first"
	PlanByAYes = "yes"
)

// NewPlan is what a person is asked.
type NewPlan struct {
	Project string
	Number  int
	Asked   time.Time // it comes back with the answer: only a yes to what is asked now counts
	Was     time.Time // the end of the plan that holds
	Ends    time.Time // the likely one, and that of the new plan
	Left    int
	First   time.Time    // when the first plan stood
	Came    ledger.Moved // since then
}

// PlanDesk puts the question before a person. One of a project takes the place of the one before it.
type PlanDesk interface {
	AskPlan(q NewPlan) error
	TakeBackPlan(project, why string)
}

// ErrOtherPlan is what somebody hears who answers a question that has changed since.
var ErrOtherPlan = errors.New("meanwhile the likely end has moved again, and another plan is proposed. Look at that one")

const eachPlan = time.Minute // the plans are looked at

type planned struct {
	mu     sync.Mutex
	loaded bool
	all    []Plan
	sought time.Time // up to here no date could be said for the first plan
}

// holds is the plan that the end is held against at a time, nil when there is none.
func holds(all []Plan, at time.Time) *Plan {
	for i := range slices.Backward(all) {
		if all[i].State == PlanStands && !all[i].Drawn.After(at) {
			return &all[i]
		}
	}
	return nil
}

func lineOf(p *Plan) ledger.Line {
	if p == nil {
		return ledger.Line{}
	}
	return ledger.Line{Ends: p.Ends, Spread: p.Spread}
}

// KeepPlans writes down the first plan of each project and proposes a new one when the end leaves it, until ctx ends.
func (s *Scribe) KeepPlans(ctx context.Context, repos func() []string) {
	said := map[string]string{}
	for {
		for _, repo := range repos() {
			is := ""
			if err := s.LookAtPlan(ctx, repo, time.Now()); err != nil && ctx.Err() == nil {
				is = err.Error()
			}
			if is != "" && is != said[repo] {
				fmt.Fprintf(os.Stderr, "plans: %s: %s\n", repo, is)
			}
			said[repo] = is
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(eachPlan):
		}
	}
}

// plansLocked are the plans of a project. What was read of them once is not read again: nobody else writes there.
func (s *Scribe) plansLocked(ctx context.Context, project string, p *planned) error {
	if p.loaded || s.Plans == nil {
		return nil
	}
	all, err := s.Plans.Plans(ctx, project)
	if err != nil {
		return err
	}
	p.all, p.loaded = all, true
	return nil
}

func (s *Scribe) drawLocked(ctx context.Context, p *planned, one Plan) error {
	if err := s.Plans.Draw(ctx, one); err != nil {
		return err
	}
	if i := slices.IndexFunc(p.all, func(was Plan) bool { return was.Number == one.Number }); i >= 0 {
		p.all[i] = one
	} else {
		p.all = append(p.all, one)
	}
	return nil
}

// LookAtPlan does it once, for one project.
func (s *Scribe) LookAtPlan(ctx context.Context, repo string, now time.Time) error {
	if s.Plans == nil {
		return nil
	}
	project := runtime.RepoAddress(repo)
	k := s.of(project)
	p := &k.plans
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := s.plansLocked(ctx, project, p); err != nil {
		return err
	}
	now = now.Truncate(time.Millisecond).In(s.theirClock())
	events, state, err := s.history(ctx, repo, now)
	if err != nil {
		return err
	}
	c := state.Course
	if news, err := s.firstPlan(ctx, project, p, c, now); err != nil || news {
		if news {
			s.tells(project)
		}
		if err != nil {
			return err
		}
	}
	held := holds(p.all, now)
	if held == nil || held.Ends.IsZero() || s.Desk == nil {
		return nil
	}
	w := s.End(repo, Known{State: state, events: len(events)}, now)
	first := p.all[0]
	end := c.EndOf(now, w, first.Drawn, lineOf(held), held.Number)
	last := p.all[len(p.all)-1]
	open := last.State == PlanAsked
	switch why := noNeed(end, lineOf(held), w); {
	case open && why != "":
		s.Desk.TakeBackPlan(project, why)
		last.State = PlanOver
	case !end.Leaves:
		return nil
	case (open || last.State == PlanRefused) && !lineOf(&last).Leaves(w):
		return nil // it is asked already, or the person has said no to about this end
	default:
		number := last.Number
		if !open {
			number++
		}
		line, left := ledger.LineOf(w), c.Moments[c.At(now)].Lines
		last = Plan{Project: project, Number: number, State: PlanAsked, Way: PlanByAYes, Drawn: now, Scope: left.Scope, Left: left.Left, Tickets: left.Tickets,
			Ends: line.Ends.Truncate(time.Millisecond), Spread: line.Spread, Dated: now, Asked: now, Was: held.Ends}
		// Asked before it is written down: when Agenity ends between the two, the same question is asked once more, in its place.
		if err := s.Desk.AskPlan(NewPlan{Project: project, Number: number, Asked: now, Was: held.Ends, Ends: last.Ends, Left: left.Left, First: first.Drawn, Came: c.Between(first.Drawn, now)}); err != nil {
			return err
		}
	}
	if err := s.drawLocked(ctx, p, last); err != nil {
		return err
	}
	s.tells(project)
	return nil
}

// noNeed says why a new plan is not needed any more, "" while it can be. An end that is away from the plan by less than the
// spread and by more than half of it changes nothing: a question must not come and go with each ticket.
func noNeed(end ledger.End, held ledger.Line, w ledger.When) string {
	switch {
	case end.Is == ledger.AllDone, end.Is == ledger.NoWork:
		return "All of the work is done."
	case end.Is == ledger.Grows:
		return "As much comes in as is done now, so nobody can say when the work ends."
	case end.Is == ledger.ADate && held.Fits(w):
		return "The likely end is near the plan again."
	}
	return ""
}

// firstPlan writes the first plan down on the evening on which it stands, and later its end, on the first day on which one
// can be said.
func (s *Scribe) firstPlan(ctx context.Context, project string, p *planned, c ledger.Course, now time.Time) (news bool, err error) {
	var first Plan
	if len(p.all) > 0 {
		first = p.all[0]
	} else {
		f := c.FirstPlan(now)
		if f.Is != ledger.Stands {
			return false, nil
		}
		first, news = Plan{Project: project, Number: 1, State: PlanStands, Way: PlanFirst, Drawn: f.At.Truncate(time.Millisecond).UTC(), Scope: f.Scope, Left: f.Left, Tickets: f.Tickets}, true
	}
	if first.Ends.IsZero() {
		if p.sought.IsZero() {
			p.sought = first.Drawn
		}
		var w ledger.When
		var at time.Time
		if w, at = c.FirstDate(p.sought, now); w.Likely.IsZero() {
			p.sought = at
		} else {
			line := c.OfFirst(first.Drawn, first.Left, w, at)
			first.Ends, first.Spread, first.Dated, news = line.Ends.Truncate(time.Millisecond), line.Spread, at, true
		}
	}
	if !news {
		return false, nil
	}
	return true, s.drawLocked(ctx, p, first)
}

// PlanSaid takes the answer to the question about a new plan. asked is NewPlan.Asked of what the person saw. With a yes the
// new line begins now, with the work that is left now, and ends at the date that was shown.
func (s *Scribe) PlanSaid(ctx context.Context, repo string, number int, asked time.Time, yes bool) error {
	if s.Plans == nil {
		return nil
	}
	project := runtime.RepoAddress(repo)
	p := &s.of(project).plans
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := s.plansLocked(ctx, project, p); err != nil {
		return err
	}
	i := slices.IndexFunc(p.all, func(one Plan) bool { return one.Number == number })
	if i < 0 || !p.all[i].Asked.Equal(asked) {
		return ErrOtherPlan
	}
	one := p.all[i]
	if one.State != PlanAsked { // it is answered, or nobody needs it any more
		return nil
	}
	now := time.Now().Truncate(time.Millisecond).UTC()
	one.Said, one.State = now, PlanRefused
	if yes {
		_, state, err := s.history(ctx, repo, now)
		if err != nil {
			return err
		}
		one.State, one.Drawn = PlanStands, now
		if at := state.Course.At(now); at >= 0 {
			is := state.Course.Moments[at].Lines
			one.Scope, one.Left, one.Tickets = is.Scope, is.Left, is.Tickets
		}
	}
	if err := s.drawLocked(ctx, p, one); err != nil {
		return err
	}
	s.tells(project)
	return nil
}

// PlansOf are the plans of a project as it was at a time: those that held until then, and of what was asked meanwhile what is
// open now.
func (s *Scribe) PlansOf(ctx context.Context, repo string, at time.Time) (all []Plan, err error) {
	if s == nil || s.Plans == nil {
		return nil, nil
	}
	project := runtime.RepoAddress(repo)
	p := &s.of(project).plans
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := s.plansLocked(ctx, project, p); err != nil {
		return nil, err
	}
	for _, one := range p.all {
		if !one.Drawn.After(at) && (one.State == PlanStands || one.State == PlanAsked) {
			if one.Dated.After(at) { // nobody could say then when it ends
				one.Ends, one.Spread, one.Dated = time.Time{}, 0, time.Time{}
			}
			all = append(all, one)
		}
	}
	return all, nil
}

// EndOf is what can be said of the end of a project at a time, beside the plan that held then.
func (s *Scribe) EndOf(repo string, is Known, all []Plan, now time.Time) ledger.End {
	var first time.Time
	if len(all) > 0 {
		first = all[0].Drawn
	}
	held, number := holds(all, now), 0
	if held != nil {
		number = held.Number
	}
	return is.Course.EndOf(now, s.End(repo, is, now), first, lineOf(held), number)
}

// Holds is the plan among them that the end is held against, nil for none.
func Holds(all []Plan, at time.Time) *Plan { return holds(all, at) }
