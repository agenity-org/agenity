package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/register"
)

// A lead decides and goes on (docs/adr/0028): what holds of a plan that nobody has said yes to.

func aPlan(together int, usd float64) Plan {
	return Plan{How: "Some write, I look.", Together: together, USD: usd, Agents: []PlannedAgent{{Program: "coder", Model: "house/small", Does: "writes"}}}
}

func proposes(t *testing.T, r *Runtime, lead Caller, p Plan) Plan {
	t.Helper()
	got, err := r.ProposePlan(lead, p)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// costs is a call of the model of a lead: a million tokens of it are $10.
func costs(t *testing.T, r *Runtime, by Caller, usd float64) {
	t.Helper()
	call, err := r.ModelFor(by, "house")
	if err != nil {
		t.Fatal(err)
	}
	r.CountModel(call, Spent{Out: int64(usd * 100_000)})
}

func moneyIs(t *testing.T, r *Runtime, name string, want float64) {
	t.Helper()
	if _, info := r.Get(name); info.StatSheet.TokenBudgetUSD != want {
		t.Errorf("%s has $%v, want $%v", name, info.StatSheet.TokenBudgetUSD, want)
	}
}

// aDay sets how much the source of the models may cost in a day.
func aDay(t *testing.T, usd float64) {
	t.Helper()
	path := filepath.Join(os.Getenv("CHEPHERD_REGISTER_DIR"), "house.yaml")
	b, err := os.ReadFile(path)
	if err == nil {
		err = os.WriteFile(path, fmt.Appendf(b, "usd_per_day: %v\n", usd), 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	register.Changed()
}

func TestAPlanHoldsFromTheMomentItIsProposed(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	for _, name := range []string{"a", "b", "c"} {
		if _, err := startsOne(t, r, lead, name, "house/small"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := startsOne(t, r, lead, "d", "house/small"); !errors.Is(err, ErrPlan) || !strings.Contains(err.Error(), "agenity.propose_plan. It holds at once") {
		t.Errorf("the lead does not hear that a plan is enough: %v", err)
	}
	if p := proposes(t, r, lead, aPlan(4, 5)); p.State != PlanApproved || !strings.Contains(p.Next(), "go on in the same turn") || strings.Contains(p.Next(), "end your turn") {
		t.Errorf("the plan is %+v, and next is %q", p, p.Next())
	}
	moneyIs(t, r, "lead", 5)
	for i, name := range []string{"d", "e"} {
		if _, err := startsOne(t, r, lead, name, "house/small"); (err == nil) != (i == 0) {
			t.Errorf("helper %d of 4: %v", i+4, err)
		}
	}
	if _, err := r.AnswerPlan(lead, true, "I believe so", "", 0, 0); !errors.Is(err, ErrPlan) || !strings.Contains(err.Error(), "holds already") {
		t.Errorf("a yes that nobody has said: %v", err)
	}
	r.PersonSaid("lead", "")
	if p, err := r.AnswerPlan(lead, true, "Good", "", 0, 0); err != nil || p.State != PlanApproved || p.Together != 4 || p.USD != 5 || p.Named != (Named{}) {
		t.Errorf("a yes to a plan that holds: %+v, %v", p, err)
	}
}

func TestOnlyWhatIsAboveALimitWaits(t *testing.T) {
	for what, c := range map[string]struct {
		set           func(t *testing.T, r *Runtime, lead Caller)
		fits          Plan
		over          Plan
		together, usd int // what holds of the second one
	}{
		"no limit is set":     {nil, aPlan(5, 20), aPlan(5, 21), 5, 20},
		"the day of a source": {func(t *testing.T, r *Runtime, _ Caller) { aDay(t, 3) }, aPlan(2, 3), aPlan(2, 4), 2, 3},
		"a sum on the page": {func(t *testing.T, r *Runtime, _ Caller) {
			if err := r.GiveMoney("lead", 7); err != nil {
				t.Fatal(err)
			}
		}, aPlan(2, 7), aPlan(2, 8), 2, 7},
		"a sum in the settings of the agent": {func(t *testing.T, r *Runtime, _ Caller) {
			if err := r.UpdateStatSheet("lead", AgentStatSheet{TokenBudgetUSD: 6}); err != nil {
				t.Fatal(err)
			}
		}, aPlan(2, 6), aPlan(2, 7), 2, 6},
		"fewer helpers, in the conversation": {func(t *testing.T, r *Runtime, lead Caller) {
			proposes(t, r, lead, aPlan(4, 5))
			if _, err := r.AnswerPlan(lead, true, "Two are enough", "", 2, 0); err != nil {
				t.Fatal(err)
			}
		}, aPlan(2, 9), aPlan(3, 9), 2, 9},
		"less money, in the conversation": {func(t *testing.T, r *Runtime, lead Caller) {
			proposes(t, r, lead, aPlan(4, 5))
			if _, err := r.AnswerPlan(lead, true, "Not over four dollars", "", 0, 4); err != nil {
				t.Fatal(err)
			}
		}, aPlan(4, 4), aPlan(4, 5), 4, 4},
	} {
		t.Run(what, func(t *testing.T) {
			r := planHouse(t)
			lead := someLead(t, r)
			if c.set != nil {
				c.set(t, r, lead)
			}
			if p := proposes(t, r, lead, c.fits); p.State != PlanApproved {
				t.Errorf("inside the limit: %+v", p)
			}
			usd := float64(c.usd)
			moneyIs(t, r, "lead", c.fits.USD)
			p := proposes(t, r, lead, c.over)
			if p.State != PlanWaits || p.Together != c.over.Together || p.USD != c.over.USD || p.Before == nil || p.Before.Together != c.together || p.Before.USD != usd {
				t.Fatalf("over the limit: %+v, and what holds is %+v", p, p.Before)
			}
			if next := p.Next(); !strings.Contains(next, fmt.Sprintf("%d helpers at the same time at most and $%d.00 in all", c.together, c.usd)) || !strings.Contains(next, "Go on in the same turn") {
				t.Errorf("the lead hears %q", next)
			}
			moneyIs(t, r, "lead", usd)
			for i := range c.together + 1 {
				if _, err := startsOne(t, r, lead, fmt.Sprintf("h%d", i), "house/small"); (err == nil) != (i < c.together) {
					t.Errorf("helper %d of %d while the rest waits: %v", i+1, c.together, err)
				}
			}
			if _, err := r.AnswerPlan(lead, true, "I believe so", "", 0, 0); !errors.Is(err, ErrPlan) || !strings.Contains(err.Error(), "Go on with the work") {
				t.Errorf("a yes that nobody has said: %v", err)
			}
			if p, err := answers(r, true, 0, 0); err != nil || p.State != PlanApproved || p.Together != c.over.Together || p.USD != c.over.USD {
				t.Errorf("the yes: %+v, %v", p, err)
			}
			moneyIs(t, r, "lead", c.over.USD)
			if p := proposes(t, r, lead, c.over); p.State != PlanApproved {
				t.Errorf("they have said yes to that much already: %+v", p)
			}
		})
	}
}

// A lead that has used its first money before it noted a plan goes on: without money it could not
// even say that it needs some. It gets no more than a plan would have given it.
func TestALeadWithoutAPlanIsNotStuck(t *testing.T) {
	for what, c := range map[string]struct {
		set  func(t *testing.T, r *Runtime)
		most float64
	}{
		"no limit is set":           {func(*testing.T, *Runtime) {}, 20},
		"the day of a source":       {func(t *testing.T, _ *Runtime) { aDay(t, 5) }, 7},
		"the person has named less": {func(t *testing.T, r *Runtime) { _ = r.GiveMoney("lead", 2) }, 2},
		"it has to ask first":       {waitsForAYes, 2},
	} {
		t.Run(what, func(t *testing.T) {
			r := planHouse(t)
			lead := someLead(t, r)
			c.set(t, r)
			costs(t, r, lead, 2)
			_, err := r.ModelFor(lead, "house")
			if stops := c.most == 2; stops != errors.Is(err, ErrSpent) {
				t.Errorf("after its first money: %v", err)
			}
			moneyIs(t, r, "lead", c.most)
		})
	}
	r := planHouse(t)
	lead := someLead(t, r)
	costs(t, r, lead, 20)
	if _, err := r.ModelFor(lead, "house"); !errors.Is(err, ErrSpent) {
		t.Errorf("after all that needs no yes: %v", err)
	}
}

// A lead on a subscription has a plan without a sum. Then a person lets it continue with a model that
// takes money: it goes on as one without a plan does, and stops where that one stops.
func TestALeadThatGoesOnWithAModelThatTakesMoney(t *testing.T) {
	for what, c := range map[string]struct {
		set  func(t *testing.T, r *Runtime)
		plan Plan
		most float64
	}{
		"no limit is set":           {func(*testing.T, *Runtime) {}, Plan{State: PlanApproved}, 20},
		"the day of a source":       {func(t *testing.T, _ *Runtime) { aDay(t, 5) }, Plan{State: PlanApproved}, 7},
		"a part of the plan holds":  {func(*testing.T, *Runtime) {}, Plan{State: PlanWaits, Before: &Plan{State: PlanApproved}}, 20},
		"the person has named less": {func(t *testing.T, r *Runtime) { _ = r.GiveMoney("lead", 2) }, Plan{State: PlanApproved}, 2},
		"the person said no":        {func(*testing.T, *Runtime) {}, Plan{State: PlanStopped}, 2},
		"its plan names a sum":      {func(*testing.T, *Runtime) {}, Plan{State: PlanApproved, USD: 2}, 2},
		"it has to ask first":       {waitsForAYes, Plan{State: PlanApproved}, 2},
	} {
		t.Run(what, func(t *testing.T) {
			r := planHouse(t)
			lead := someLead(t, r)
			r.mu.Lock()
			d := r.desired[lead.ID]
			c.plan.How = "I do it."
			d.plan = &c.plan // as it was noted on the subscription
			r.mu.Unlock()
			c.set(t, r)
			costs(t, r, lead, 2)
			_, err := r.ModelFor(lead, "house")
			if stops := c.most == 2; stops != errors.Is(err, ErrSpent) {
				t.Errorf("after two dollars: %v", err)
			}
			moneyIs(t, r, "lead", c.most)
		})
	}
}

// The person names a sum when they give a goal: that is the limit from the beginning.
func TestTheSumThatComesWithTheGoal(t *testing.T) {
	r := planHouse(t)
	info, _, err := r.Spawn(SpawnSpec{Name: "lead", AgentSlug: "coder", Team: "x", Role: Role(RoleMemberOrchestrator), Cwd: t.TempDir(), ByPerson: true, Goal: "Make it", StatSheet: AgentStatSheet{ModelTier: "house/small", TokenBudgetUSD: 4}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("lead") })
	lead := Caller{ID: info.AgentID, Name: "lead"}
	if p := proposes(t, r, lead, aPlan(2, 4)); p.State != PlanApproved {
		t.Errorf("inside it: %+v", p)
	}
	if p := proposes(t, r, lead, aPlan(2, 5)); p.State != PlanWaits || p.Before.USD != 4 {
		t.Errorf("over it: %+v", p)
	}
	if err := r.GiveMoney("lead", 5); err != nil {
		t.Fatal(err)
	}
	if d := r.wantedLocked("lead"); d.plan.State != PlanApproved || d.plan.Before != nil {
		t.Errorf("the person has given what the plan waited for: %+v", d.plan)
	}
}

// Without a limit for the day no row of plans gets over what the person knows of.
func TestPlanAfterPlanIsNoWayToMoreMoney(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	proposes(t, r, lead, aPlan(1, 20))
	costs(t, r, lead, 15)
	for range 3 {
		if p := proposes(t, r, lead, aPlan(1, 35)); p.State != PlanWaits || p.Before.USD != 20 {
			t.Fatalf("another plan: %+v, %+v", p, p.Before)
		}
	}
	moneyIs(t, r, "lead", 20)
	r.PersonSaid("lead", "") // they are there, and $15 are used
	if p := proposes(t, r, lead, aPlan(1, 35)); p.State != PlanApproved {
		t.Errorf("the person has written since: %+v", p)
	}
	if p := proposes(t, r, lead, aPlan(1, 36)); p.State != PlanWaits || p.Before.USD != 35 {
		t.Errorf("and more than that: %+v", p)
	}
}

// Nobody has seen these plans. The day of the source holds for all of them together, and for each
// plan that comes after.
func TestTheDayOfASourceHoldsForAPlanThatNobodyHasSeen(t *testing.T) {
	r := planHouse(t)
	aDay(t, 3)
	ada := someLead(t, r)
	info, _, err := r.Spawn(SpawnSpec{Name: "bob", AgentSlug: "coder", Team: "y", Role: Role(RoleMemberOrchestrator), Cwd: t.TempDir(), ByPerson: true, Goal: "Another", StatSheet: AgentStatSheet{ModelTier: "house/small"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("bob") })
	bob := Caller{ID: info.AgentID, Name: "bob"}
	for _, lead := range []Caller{ada, bob} {
		if p := proposes(t, r, lead, aPlan(2, 3)); p.State != PlanApproved {
			t.Fatalf("%s: %+v", lead.Name, p)
		}
	}
	helper, err := startsOne(t, r, ada, "helper", "house/small")
	if err != nil {
		t.Fatal(err)
	}
	costs(t, r, helper, 1.8)
	costs(t, r, bob, 1.3) // each of the two plans has money left
	for _, by := range []Caller{ada, helper, bob} {
		if _, err := r.ModelFor(by, "house"); !errors.Is(err, ErrSpent) || !strings.Contains(err.Error(), "may cost in a day") {
			t.Errorf("%s after $3.10 of $3: %v", by.Name, err)
		}
	}
	if p := proposes(t, r, bob, aPlan(2, 4)); p.State != PlanApproved {
		t.Errorf("for the day after: %+v", p)
	}
	if _, err := r.ModelFor(bob, "house"); !errors.Is(err, ErrSpent) {
		t.Errorf("another plan does not open the day again: %v", err)
	}
}

func TestANoStopsAPlanThatHolds(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	proposes(t, r, lead, aPlan(4, 10))
	for _, name := range []string{"ann", "ben", "cem"} {
		if _, err := startsOne(t, r, lead, name, "house/small"); err != nil {
			t.Fatal(err)
		}
	}
	costs(t, r, lead, 1)
	p, err := r.AnswerPlan(lead, false, "No, leave that", "", 0, 0) // also when the lead has proposed in the same moment
	if err != nil || p.State != PlanStopped {
		t.Fatalf("%+v, %v", p, err)
	}
	if next := r.NextAfter(lead, p); !strings.Contains(next, "ann, ben, cem") || !strings.Contains(next, "agenity.stop_session. What they made is kept") {
		t.Errorf("the lead hears %q", next)
	}
	moneyIs(t, r, "lead", 3) // what is used, and enough to put the work away
	if _, err := startsOne(t, r, lead, "dan", "house/small"); !errors.Is(err, ErrPlan) || !strings.Contains(err.Error(), "said no") {
		t.Errorf("one more after the no: %v", err)
	}
	for _, name := range []string{"ann", "ben"} {
		if err := r.Stop(name); err != nil {
			t.Fatal(err)
		}
	}
	if p := proposes(t, r, lead, aPlan(2, 5)); p.State != PlanApproved {
		t.Errorf("what they want instead: %+v", p)
	}
	if _, err := startsOne(t, r, lead, "eve", "house/small"); err != nil {
		t.Error(err)
	}
}

// Who wants to be asked first has said no to a plan that held. The next one waits for their yes, and
// until then nobody new starts: not the few either that need no plan otherwise.
func TestAfterANoNobodyStartsWithoutAYes(t *testing.T) {
	r := planHouse(t)
	waitsForAYes(t, r)
	lead := someLead(t, r)
	says := func(yes bool) Plan {
		t.Helper()
		p, err := answers(r, yes, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	refused := func(when, why string) {
		t.Helper()
		if _, err := startsOne(t, r, lead, "dan", "house/small"); !errors.Is(err, ErrPlan) || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v", when, err)
		}
	}
	proposes(t, r, lead, aPlan(4, 10))
	says(true)
	says(false)
	refused("after the no", "said no")
	for range 2 {
		if p := proposes(t, r, lead, aPlan(2, 5)); p.State != PlanWaits {
			t.Fatalf("the next one: %+v", p)
		}
		refused("while the next one waits", "waits for their yes")
	}
	outOfARow(t, r, "lead", false)
	refused("after a restart", "waits for their yes")
	if p := says(false); p.State != PlanStopped {
		t.Errorf("a no to that one too: %+v", p)
	}
	refused("after the second no", "said no")
	proposes(t, r, lead, aPlan(1, 5))
	if p := says(true); p.State != PlanApproved || p.AfterNo {
		t.Errorf("a yes: %+v", p)
	}
	if _, err := startsOne(t, r, lead, "eve", "house/small"); err != nil {
		t.Errorf("after the yes: %v", err)
	}
}

func TestSmallerHoldsAtOnce(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	proposes(t, r, lead, aPlan(4, 10))
	for _, name := range []string{"ann", "ben", "cem"} {
		if _, err := startsOne(t, r, lead, name, "house/small"); err != nil {
			t.Fatal(err)
		}
	}
	costs(t, r, lead, 1)
	p, err := r.AnswerPlan(lead, true, "Only one of them, and five dollars", "", 1, 5)
	if err != nil || p.State != PlanApproved || p.Together != 1 || p.USD != 5 || p.Named.Together != 1 || p.Named.USD != 5 {
		t.Fatalf("%+v, %v", p, err)
	}
	if next := r.NextAfter(lead, p); !strings.Contains(next, "allows 1 at the same time now, and 3 work: ann, ben, cem. Choose the 2 whose work") {
		t.Errorf("the lead hears %q", next)
	}
	moneyIs(t, r, "lead", 5)
	if _, err := r.AnswerPlan(lead, true, "One dollar", "", 0, 0.5); err == nil || !strings.Contains(err.Error(), "Note it as a no") {
		t.Errorf("less than what is used: %v", err)
	}
	r.PersonSaid("lead", "")
	if p, err := r.AnswerPlan(lead, true, "Take two then", "", 2, 0); err != nil || p.Together != 2 || p.Named.Together != 2 {
		t.Errorf("more helpers, in their words: %+v, %v", p, err)
	}

	r.mu.Lock()
	row, err := r.rowLocked(r.desired[lead.ID])
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if again, err := desiredOf(row); err != nil || again.plan.Named != (Named{Together: 2, USD: 5, Known: 1}) {
		t.Errorf("after a restart: %+v, %v", again.plan, err)
	}
}

// A lead on a subscription costs nothing, and neither does its plan. A helper that does has a limit
// all the same, though the plan names no sum.
func TestAPlanWithoutASumOpensNoMoney(t *testing.T) {
	planHouse(t)
	own := []PlannedAgent{{Program: "claude-code", Model: "claude-sonnet-5-6"}}
	for _, c := range []struct {
		has, used, named, want float64
	}{
		{2, 0, 0, 2}, {0, 0, 0, 2}, {0, 9, 0, 11}, {30, 9, 0, 30}, {2, 19, 0, 20}, {2, 0, 1, 1},
	} {
		d := &desired{runsOn: "claude-sonnet-5-6", spec: SpawnSpec{AgentSlug: "claude-code", StatSheet: AgentStatSheet{TokenBudgetUSD: c.has}}, below: Spent{USD: c.used}}
		p := Plan{Agents: own, Together: 2, USD: 500, Named: Named{USD: c.named}}
		d.count(&p)
		if p = d.inside(p, shippedSums); p.State != PlanApproved || p.USD != 0 {
			t.Errorf("%+v: %+v", c, p)
		}
		if got := d.moneyOf(p, shippedSums); got != c.want {
			t.Errorf("%+v: it has $%v", c, got)
		}
	}
	// A model of a subscription that Agenity calls with a key costs nothing either.
	d := &desired{runsOn: "glm-plan/glm-5.4", spec: SpawnSpec{AgentSlug: "opencode"}}
	p := Plan{USD: 500}
	if d.count(&p); p.USD != 0 || p.needsMoney {
		t.Errorf("$%v for a subscription", p.USD)
	}
}

func TestALeadHearsThatItDecides(t *testing.T) {
	alone, asks := SpawnSpec{Goal: "Make it"}.howToLead(), SpawnSpec{Goal: "Make it", asksFirst: true}.howToLead()
	for _, has := range []string{"never end your turn to wait", `"Decided: ..."`, "Begin in the same turn", "The plan holds at once", "a right, a sign-in, a payment", "work on inside what you have", "what they made is kept"} {
		if !strings.Contains(alone, has) || strings.Contains(asks, has) {
			t.Errorf("%q: alone %v, asks %v", has, strings.Contains(alone, has), strings.Contains(asks, has))
		}
	}
	for _, has := range []string{"at most three questions", "end your turn; the answer comes", "needs the person's yes"} {
		if strings.Contains(alone, has) || !strings.Contains(asks, has) {
			t.Errorf("%q: alone %v, asks %v", has, strings.Contains(alone, has), strings.Contains(asks, has))
		}
	}
	for _, has := range []string{"When all is given out, end your turn: you hear it when a helper is done", "What the board does not show as handed in is not finished"} {
		if !strings.Contains(alone, has) || !strings.Contains(asks, has) {
			t.Errorf("%q: alone %v, asks %v", has, strings.Contains(alone, has), strings.Contains(asks, has))
		}
	}
	r := planHouse(t)
	someLead(t, r)
	for _, on := range []bool{false, true} {
		if on {
			limitIs(t, r, "", limits.AskFirst, 1)
		}
		if spec := r.asItIs(SpawnSpec{Name: "lead", AgentSlug: "coder"}); spec.asksFirst != on || spec.Goal == "" {
			t.Errorf("the setting is %v, and the lead hears %v", on, spec.asksFirst)
		}
	}
}
