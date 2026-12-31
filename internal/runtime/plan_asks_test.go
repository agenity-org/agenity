package runtime

import (
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/foryou"
)

// Who has set a limit hears what is above it, and that the rest goes on. It is over the moment that the plan holds, on whatever way.
func TestWhatIsMoreThanThePersonHasSetAsksThem(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	if err := r.GiveMoney("lead", 7); err != nil {
		t.Fatal(err)
	}
	waits := func(when string, want int) []foryou.Item {
		t.Helper()
		all := r.ForYou().Waiting(foryou.Question)
		if len(all) != want {
			t.Fatalf("%s %d questions wait, want %d: %+v", when, len(all), want, all)
		}
		return all
	}
	proposes(t, r, lead, aPlan(2, 7))
	waits("inside of what they have set", 0)
	p := proposes(t, r, lead, aPlan(2, 30))
	if next := p.Next(); !strings.Contains(next, "This much of it holds at once") || !strings.Contains(next, "Agenity has asked them") {
		t.Errorf("the lead hears %q", next)
	}
	q := waits("above it", 1)[0]
	if q.Text != "Do you say yes to this plan? At most 2 helpers at the same time, and at most $30.00 in all.\n\nSome write, I look." ||
		q.Why != "It is more than you have set." || q.Meanwhile != "the work goes on with less: at most 2 helpers at the same time, and at most $7.00 in all." || !slices.Equal(q.Choices, []string{"Yes", "No"}) {
		t.Errorf("the question is %+v", q)
	}
	if err := r.GiveMoney("lead", 40); err != nil {
		t.Fatal(err)
	}
	waits("after they gave more money on the page", 0)
	if q, _ = r.ForYou().One(q.ID); q.Said != "The plan holds now." {
		t.Errorf("the conversation says %q", q.Said)
	}

	proposes(t, r, lead, aPlan(2, 60))
	q = waits("above the next limit", 1)[0]
	if err := r.SaysToPlan(q, "", true); err != nil {
		t.Fatal(err)
	}
	if err := r.SaysToPlan(q, "", false); err == nil {
		t.Error("a second answer counts")
	}
	moneyIs(t, r, "lead", 60)
	if p := r.desired[lead.ID].plan; p.State != PlanApproved || !p.Yes || p.Heard.IsZero() || !slices.Equal(p.Voices, []string{""}) {
		t.Errorf("the plan is %+v", p)
	}
}
