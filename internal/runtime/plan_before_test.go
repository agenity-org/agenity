package runtime

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// outOfARow is an agent as the next Agenity reads its row. With before the row is one of a version
// that did not note what an agent did, nor what the person had said about the money.
func outOfARow(t *testing.T, r *Runtime, name string, before bool) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	row, err := r.rowLocked(d)
	if err != nil {
		t.Fatal(err)
	}
	if before {
		var all map[string]any
		if err := json.Unmarshal(row.Spec, &all); err != nil {
			t.Fatal(err)
		}
		delete(all, "work")
		for plan, is := all["plan"].(map[string]any); is; plan, is = plan["before"].(map[string]any) {
			delete(plan, "named")
		}
		if row.Spec, err = json.Marshal(all); err != nil {
			t.Fatal(err)
		}
	}
	again, err := desiredOf(row)
	if err != nil {
		t.Fatal(err)
	}
	d.plan, d.spec.StatSheet = again.plan, again.spec.StatSheet
	r.info[r.byName[name]].StatSheet = again.spec.StatSheet
}

// The person gave a lead a sum on the page, and Agenity was updated. The sum still holds.
func TestTheSumOfTheVersionBeforeHolds(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	if err := r.GiveMoney("lead", 5); err != nil {
		t.Fatal(err)
	}
	outOfARow(t, r, "lead", true)
	if p := proposes(t, r, lead, aPlan(5, 18)); p.State != PlanWaits || p.Before == nil || p.Before.USD != 5 {
		t.Errorf("a plan of $18 over the $5 of the person: %+v", p)
	}
	moneyIs(t, r, "lead", 5)
	costs(t, r, lead, 5)
	if _, err := r.ModelFor(lead, "house"); !errors.Is(err, ErrSpent) {
		t.Errorf("after $5 of $5: %v", err)
	}

	// Without a plan too, which is where such a lead stands that has just begun.
	r = planHouse(t)
	lead = someLead(t, r)
	if err := r.GiveMoney("lead", 5); err != nil {
		t.Fatal(err)
	}
	outOfARow(t, r, "lead", true)
	costs(t, r, lead, 5)
	if _, err := r.ModelFor(lead, "house"); !errors.Is(err, ErrSpent) {
		t.Errorf("without a plan, after $5 of $5: %v", err)
	}
	moneyIs(t, r, "lead", 5)
}

// What nobody has set is no word of the person: the first two dollars, and the sum of a plan.
func TestWhatThePersonHasNotSetIsNoSum(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	outOfARow(t, r, "lead", true)
	if p := proposes(t, r, lead, aPlan(5, 18)); p.State != PlanApproved {
		t.Errorf("a plan of $18 of a lead that had only its first money: %+v", p)
	}
	outOfARow(t, r, "lead", true)
	r.mu.Lock()
	named := r.wantedLocked("lead").plan.Named
	r.mu.Unlock()
	if named.USD != 0 {
		t.Errorf("the $18 of its plan count as a sum of the person: %+v", named)
	}
	moneyIs(t, r, "lead", 18)
}

// After a yes to a plan in which nothing was counted, the version before stored no limit. Neither the
// lead nor its helpers go on without one, whatever they had used until then.
func TestNoLeadOfTheVersionBeforeIsWithoutALimit(t *testing.T) {
	for what, c := range map[string]struct {
		plan func(Plan) *Plan
		used float64
	}{
		"its plan holds":             {func(p Plan) *Plan { return &p }, 0},
		"its helpers have used much": {func(p Plan) *Plan { return &p }, 300},
		"another plan waits": {func(p Plan) *Plan {
			next := p
			next.State, next.Before = PlanWaits, &p
			return &next
		}, 0},
		"the person has just said no": {func(p Plan) *Plan { return &Plan{Goal: p.Goal} }, 0},
	} {
		t.Run(what, func(t *testing.T) {
			r := planHouse(t)
			lead := someLead(t, r)
			ada, err := startsOne(t, r, lead, "ada", "house/small")
			if err != nil {
				t.Fatal(err)
			}
			costs(t, r, ada, c.used)
			r.mu.Lock()
			d := r.wantedLocked("lead")
			d.plan = c.plan(Plan{Goal: "Make it", State: PlanApproved, How: "x", Together: 3, Agents: []PlannedAgent{{Program: "claude-code", Does: "writes"}}, At: time.Now()})
			d.runsOn, d.spec.AgentSlug, d.spec.StatSheet.TokenBudgetUSD = "", "claude-code", 0 // on its subscription
			r.mu.Unlock()
			outOfARow(t, r, "lead", true)
			if _, err := r.ModelFor(ada, "house"); err != nil {
				t.Errorf("it stops at once: %v", err)
			}
			moneyIs(t, r, "lead", c.used+firstUSD)
			outOfARow(t, r, "lead", false) // and once more, as this version writes it
			moneyIs(t, r, "lead", c.used+firstUSD)
			costs(t, r, ada, firstUSD)
			if c.plan(Plan{}).State == PlanNone {
				return // it goes on to what needs no yes, see TestALeadWithoutAPlanIsNotStuck
			}
			if _, err := r.ModelFor(ada, "house"); !errors.Is(err, ErrSpent) {
				t.Errorf("$%.0f later its helper goes on: %v", float64(firstUSD), err)
			}
		})
	}
}
