package runtime

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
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

// What each lead begins with is no word of the person. More than that had their yes there: to the sum
// on the page, or to the plan. A row does not say which, so it holds in both cases.
func TestWhatEachLeadBeginsWithIsNoSum(t *testing.T) {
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
	if named.USD != 18 {
		t.Errorf("the person said yes to $18: %+v", named)
	}
	moneyIs(t, r, "lead", 18)
	if p := proposes(t, r, lead, aPlan(5, 30)); p.State != PlanWaits {
		t.Errorf("a plan of $30 after a yes to $18: %+v", p)
	}
	moneyIs(t, r, "lead", 18)
}

// Rows word for word as the version before wrote them, for a lead to which the person gave $5.
const (
	rowBegins = `{"agent":"coder","team":"x","role":"orchestrator","out":false,"stat_sheet":{"model_tier":"house/small","token_budget_usd":5},`
	rowEnds   = `"ticket_repo":"","home":"lead"}`
	rowFive   = `{"goal":"Make it","state":"approved","how":"x","agents":[{"program":"coder","model":"house/small","does":"x"}],"together":2,"usd":5,"at":"2026-12-30T20:15:07.481327653Z","heard":"2026-12-30T20:15:07.481324155Z"}`
	rowAsks   = `{"goal":"Make it","state":"waits","how":"x","agents":[{"program":"coder","model":"house/small","does":"x"}],"together":2,"usd":18,"at":"2026-12-30T20:15:07.492795317Z"`
)

// The update itself lifts no sum of the person, whatever plan stands beside it, and a plan over it waits.
func TestTheUpdateLiftsNoSumOfThePerson(t *testing.T) {
	for what, row := range map[string]string{
		"no plan":                           `"plan":{"goal":"Make it","state":""},`,
		"after a yes to a plan":             `"plan":` + rowFive + `,`,
		"the same, and something is used":   `"plan":` + rowFive + `,"spent":{"calls":1,"in":0,"cached":0,"out":100000,"usd":1},`,
		"a plan of $18 waits":               `"plan":` + rowAsks + `},`,
		"after a yes, and one of $18 waits": `"plan":` + rowAsks + `,"before":` + rowFive + `},`,
	} {
		t.Run(what, func(t *testing.T) {
			r := planHouse(t)
			lead := someLead(t, r)
			r.mu.Lock()
			d := r.wantedLocked("lead")
			again, err := desiredOf(&persistence.DesiredAgent{AgentID: d.id, Name: "lead", Spec: []byte(rowBegins + row + rowEnds), CreatedAt: d.created})
			if err != nil {
				r.mu.Unlock()
				t.Fatal(err)
			}
			r.cutOffLocked(again, time.Now()) // as LoadAgents does
			again.holdsNow(4, shippedSums)
			d.plan, d.spec.StatSheet, d.spent, d.below, d.work.Cut = again.plan, again.spec.StatSheet, again.spent, again.below, nil
			r.info[r.byName["lead"]].StatSheet = d.spec.StatSheet
			r.mu.Unlock()
			moneyIs(t, r, "lead", 5)
			if p := proposes(t, r, lead, aPlan(5, 18)); p.State != PlanWaits {
				t.Errorf("a plan of $18 over the $5 of the person: %+v", p)
			}
			moneyIs(t, r, "lead", 5)
		})
	}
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
				t.Errorf("$%.0f later its helper goes on: %v", firstUSD, err)
			}
		})
	}
}

// toTheNextVersion ends Agenity, takes out of the rows what the version before did not know, and
// starts it again.
func (h *workHouse) toTheNextVersion() {
	h.t.Helper()
	h.r.Shutdown(10 * time.Second)
	rows, _ := h.saved()
	for _, row := range rows {
		var spec map[string]any
		ok(h.t, json.Unmarshal(row.Spec, &spec))
		delete(spec, "work")
		if plan, is := spec["plan"].(map[string]any); is {
			delete(plan, "named")
		}
		row.Spec, _ = json.Marshal(spec)
	}
	ok(h.t, h.store.DesiredAgents().Change(h.t.Context(), persistence.DesiredChange{SaveAgents: rows}))
	h.next()
}

func (h *workHouse) readsOf(words string) (n int) {
	for _, e := range h.r.Inbox() {
		if strings.Contains(e.Body, words) {
			n++
		}
	}
	return n
}

// A lead waits for a yes, and Agenity is updated. It hears once that its plan holds now and how far,
// and so does the person. Nothing tells it to wait any more, also when its first money is used up.
func TestAPlanThatWaitedOverTheUpdateHolds(t *testing.T) {
	waits := Plan{Goal: "Make the page faster", State: PlanWaits, How: "They write, I look.", Together: 4, USD: 18, Agents: []PlannedAgent{{Program: "opencode", Model: "deepseek/deepseek-flash", Does: "writes"}}, At: time.Now().Add(-time.Hour), Heard: time.Now()}
	more := waits
	more.USD = 40
	for what, c := range map[string]struct {
		plan        Plan
		used, limit float64
		lead        []string
		person      string
	}{
		"inside the limits": {waits, 0, 18, []string{"It needs none any more and holds now: 4 helpers at the same time at most and $18.00 in all."},
			"The plan that waited for your yes holds now, because it stays inside what you have set: 4 helpers at the same time at most and $18.00 in all."},
		"its first money is used up": {waits, 2, 18, []string{"It needs none any more and holds now: "}, "holds now, because"},
		"more than that": {more, 0, 20, []string{"So much of it holds now, without one: 4 helpers at the same time at most and $20.00 in all.", "still waits"},
			"4 helpers at the same time at most and $20.00 in all. The rest of it waits for your yes."},
	} {
		t.Run(what, func(t *testing.T) {
			h := newWorkHouse(t)
			h.change("lead", func(d *desired) {
				d.plan, d.spent.USD, d.spec.StatSheet.TokenBudgetUSD = &c.plan, c.used, firstUSD
			})
			h.toTheNextVersion()
			h.settled()
			heard := h.hears("lead")
			if len(heard) != 1 {
				t.Fatalf("the lead was told %d times", len(heard))
			}
			has(t, "the lead", heard[0], append(c.lead, "Begin with it in this turn.", "Do all else")...)
			if strings.Contains(heard[0], "go on waiting") {
				t.Errorf("it is told to wait too: %s", heard[0])
			}
			until(t, "the person reads it", func() bool { return h.readsOf(c.person) == 1 })
			moneyIs(t, h.r, "lead", c.limit)

			h.ends("lead")
			h.again("told to stop")
			h.settled()
			if heard := h.hears("lead"); len(heard) > 1 && strings.Contains(heard[1], "It waited for the yes") || h.readsOf("The plan that waited for your yes") > 1 {
				t.Errorf("they hear it once more: %q", heard[1:])
			}
		})
	}
}

// The day of a source and the helpers of the settings hold for it too, also for a lead that does all
// alone: which model it has is known before it runs.
func TestAPlanThatWaitedGetsNoMoreThanAnyOther(t *testing.T) {
	planHouse(t)
	aDay(t, 5)
	for what, c := range map[string]struct {
		plan     Plan
		together int
		usd      float64
	}{
		"alone":        {Plan{State: PlanWaits, USD: 18}, 0, 5},
		"many helpers": {Plan{State: PlanWaits, USD: 4, Together: 9, Agents: aPlan(9, 4).Agents}, 5, 4},
	} {
		d := &desired{plan: &c.plan, work: work{Cut: &cut{}}, spec: SpawnSpec{AgentSlug: "coder", StatSheet: AgentStatSheet{ModelTier: "house/small", TokenBudgetUSD: firstUSD}}}
		d.holdsNow(5, shippedSums)
		if p := d.plan.holds(); p == nil || p.Together != c.together || p.USD != c.usd || d.spec.StatSheet.TokenBudgetUSD != c.usd {
			t.Errorf("%s: %+v holds, with $%v", what, p, d.spec.StatSheet.TokenBudgetUSD)
		}
	}
}

// Who starts a lead that was stopped says what comes now. Until then its plan stays as it is.
func TestAPlanOfAStoppedLeadIsLeftAlone(t *testing.T) {
	h := newWorkHouse(t)
	h.change("lead", func(d *desired) {
		p := *d.plan
		p.State = PlanWaits
		d.plan = &p
	})
	ok(t, h.r.StopAndKeep(Doer{Actor: "operator"}, "lead"))
	h.toTheNextVersion()
	_, err := h.r.Start("lead")
	ok(t, err)
	h.settled()
	if heard := h.hears("lead"); len(heard) > 0 || h.readsOf("holds now") > 0 {
		t.Errorf("somebody hears of it: %q, %+v", heard, h.r.Inbox())
	}
	if p := proposes(t, h.r, h.as("lead"), Plan{How: "They write, I look.", Together: 2, USD: 5, Agents: []PlannedAgent{{Program: "opencode", Model: "deepseek/deepseek-flash", Does: "writes"}}}); p.State != PlanApproved {
		t.Errorf("what it proposes now: %+v", p)
	}
}

// Who wants to be asked first is asked, also over the update.
func TestWhoIsAskedFirstIsAskedOverTheUpdate(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{}) // what the version before kept of it says nothing of its work, so its lead hears how it came back
	waitsForAYes(t, h.r)
	h.change("lead", func(d *desired) {
		p := *d.plan
		p.State = PlanWaits
		d.plan = &p
	})
	h.toTheNextVersion()
	h.settled()
	heard := h.hears("lead")
	if len(heard) != 1 {
		t.Fatalf("the lead was told %d times", len(heard))
	}
	has(t, "the lead", heard[0], "your plan waits for the answer of the person.", "go on waiting: end your turn.")
	if strings.Contains(heard[0], "holds now") || strings.Contains(heard[0], "See to it that it goes on") || h.readsOf("holds now") > 0 {
		t.Errorf("its plan holds without a yes: %s", heard[0])
	}
	h.r.mu.Lock()
	state := h.r.wantedLocked("lead").plan.State
	h.r.mu.Unlock()
	if state != PlanWaits {
		t.Errorf("its plan is %q", state)
	}
}

// A lead that has noted no plan has used its first money, and Agenity is started again. Its next call
// would get more (TestALeadWithoutAPlanIsNotStuck), so neither it nor its helper is left standing.
// Alone a lead on a subscription gets none: it calls no model that costs something.
func TestWhoHasUsedTheFirstMoneyIsToldToGoOn(t *testing.T) {
	r := planHouse(t)
	pays := someLead(t, r)
	costs(t, r, pays, firstUSD)
	r.mu.Lock()
	if why := r.quietLockedWhy(r.desired[pays.ID]); why != "" {
		t.Errorf("a lead that pays for each call: %q", why)
	}
	r.mu.Unlock()

	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{AgentSlug: "opencode"})
	h.says("lead", "ann", "Do your part.", true)
	h.change("lead", func(d *desired) {
		d.plan, d.below.USD, d.spec.StatSheet.TokenBudgetUSD = &Plan{Goal: "Make the page faster"}, firstUSD, firstUSD
	})
	h.r.mu.Lock()
	lead := h.r.wantedLocked("lead")
	why := h.r.quietLockedWhy(lead)
	h.r.mu.Unlock()
	if !strings.Contains(why, "have used $2.00 of $2.00") || lead.pays() {
		t.Errorf("a lead on a subscription: %q", why)
	}
	h.again("told to stop")
	h.settled()
	if got := h.names(); len(got) != 2 {
		t.Errorf("told are %v, want ann and the lead", got)
	}
	moneyIs(t, h.r, "lead", unseenUSD)
}
