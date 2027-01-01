package runtime

import (
	"testing"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/texts"
)

// The limits as they are shipped. Most tests run with them.
var (
	talksFor    = limits.Reads(nil).Long("", limits.TalkLasts)
	mostPage    = limits.Get(limits.FirstPage).Shipped
	maxAttempts = limits.Get(limits.Starts).Shipped
	maxStops    = limits.Get(limits.Stops).Shipped
	mostInVain  = limits.Get(limits.InVain).Shipped
	withoutPlan = limits.Get(limits.NoPlan).Shipped
	firstUSD    = shipped(limits.LeadMoney)
	unseenUSD   = shipped(limits.UnseenMoney)
	roomy       = shipped(limits.RoomLeft)
	shippedSums = (&Runtime{}).sums("")
)

// ruled are the rules of a runtime. It opens them when nobody has yet.
func ruled(t *testing.T, r *Runtime) *rules.Book {
	t.Helper()
	if r.Rules() == nil {
		book, err := rules.Open(t.Context(), noRows{})
		ok(t, err)
		r.KeepRules(book)
	}
	return r.Rules()
}

// limitIs sets a limit as a person does on the page, for a project or with "" for all.
func limitIs(t *testing.T, r *Runtime, project string, id limits.ID, value int) {
	t.Helper()
	ok(t, ruled(t, r).ChangeLimit(t.Context(), "p-ada", project, string(id), value, true))
}

// textIs does the same with a text.
func textIs(t *testing.T, r *Runtime, project string, id texts.ID, text string) {
	t.Helper()
	ok(t, ruled(t, r).ChangeText(t.Context(), "p-ada", project, string(id), text))
}

// How many helpers a person lets work at the same time holds from the next one on, in the project for which it was said. A lead hears the
// number that holds.
func TestAChangedLimitHoldsForTheNextHelper(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	team := r.info[r.byName["lead"]].Team
	limitIs(t, r, team, limits.NoPlan, 1)
	limitIs(t, r, "another", limits.NoPlan, 5)
	if _, err := startsOne(t, r, lead, "a", "house/big"); err != nil {
		t.Fatal(err)
	}
	if _, err := startsOne(t, r, lead, "b", "house/big"); err == nil {
		t.Error("two helpers begin without a plan where a person has set one")
	}
	limitIs(t, r, team, limits.NoPlan, 2)
	if _, err := startsOne(t, r, lead, "b", "house/big"); err != nil {
		t.Errorf("with two: %v", err)
	}
	if spec := r.asItIs(SpawnSpec{Name: "lead", AgentSlug: "coder"}); !contains(spec.howToLead(), "up to 2 helpers") || !contains(spec.howToLead(), "After 3 red checks") {
		t.Errorf("the lead hears %s", spec.howToLead())
	}
}

// What persons had set before these were limits is taken over once.
func TestTheLimitsOfBefore(t *testing.T) {
	r := planHouse(t)
	if err := r.changeSetup(func(s *Setup) error { s.Together, s.AskFirst = 7, true; return nil }); err != nil {
		t.Fatal(err)
	}
	for n := range 2 {
		got := map[limits.ID]int{}
		if err := r.LimitsOfBefore(func(set map[limits.ID]int) error { got = set; return nil }); err != nil {
			t.Fatal(err)
		}
		if want := 2 - 2*n; len(got) != want || n == 0 && (got[limits.Together] != 7 || got[limits.AskFirst] != 1) {
			t.Errorf("the %d. time: %v", n+1, got)
		}
	}
	if s := r.Setup(); s.Together != 0 || s.AskFirst {
		t.Errorf("they are still there: %+v", s)
	}
}
