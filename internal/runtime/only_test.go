package runtime

import (
	"slices"
	"testing"
	"time"
)

// Who may read what an agent says stays with it as long as it is there: over a start of the daemon, for the agent that goes on with
// its work, and for the human when somebody else is the first person.
func TestWhoReadsAnAgentStays(t *testing.T) {
	is := func(r *Runtime, name string, want ...string) {
		t.Helper()
		if persons, only := r.OnlyFor(name); !only || !slices.Equal(persons, want) {
			t.Errorf("who reads %s: %q %v, want %q", name, persons, only, want)
		}
	}
	p := newPlace(t)
	first := p.daemon()
	one := p.start(first, SpawnSpec{Name: "one"})
	p.start(first, SpawnSpec{Name: "two"})
	if err := first.Opens(Caller{ID: one.AgentID, Name: "one"}, []string{"", "p-grace", "p-omar"}); err != nil {
		t.Fatal(err)
	}
	if err := first.Opens(Caller{ID: one.AgentID, Name: "one"}, []string{"p-grace", "p-eve", ""}); err != nil {
		t.Fatal(err)
	}
	first.Shutdown(10 * time.Second)

	second := p.daemon()
	comeBack(t, second, 2)
	is(second, "one", "", "p-grace")
	if _, only := second.OnlyFor("two"); only {
		t.Error("the other one has got nothing")
	}
	second.KnowPeople(theyAre{"": "Ada", "p-grace": "Grace"})
	second.WasFirst("p-ada") // and Grace is it now
	second.ItselfOpens([]string{"p-ada", "p-grace"})
	second.IsFirstNow("p-grace")
	is(second, "one", "p-ada", "")
	if only := second.itself.only; only == nil || !slices.Equal(*only, []string{"p-ada", ""}) {
		t.Errorf("who reads Agenity itself: %v", only)
	}

	h := newShiftHouse(t)
	helper, before := h.caller("helper"), h.one("lead").id
	if err := h.r.Opens(helper, []string{"p-grace"}); err != nil {
		t.Fatal(err)
	}
	h.uses("helper", 97, 2*time.Hour)
	until(t, "the next lead is there", func() bool {
		h.look(aLook)
		if h.one("lead-next").state == stateRuns && !h.starting("lead-next") {
			return true
		}
		h.act()
		return false
	})
	// The lead opens something while the next one is there already, and that one looks into its conversation. Then it opens more.
	if err := h.r.Opens(h.caller("lead"), []string{"p-grace", "p-omar"}); err != nil {
		t.Fatal(err)
	}
	_, _ = h.r.LookBack(h.caller("lead-next"), "anything at all")
	is(h.r, "lead-next", "p-grace", "p-omar")
	if err := h.r.Opens(h.caller("lead"), []string{"p-grace"}); err != nil {
		t.Fatal(err)
	}
	h.shift("newest")
	if h.one("helper").id == helper.ID || h.one("lead").id == before {
		t.Fatal("nobody goes on in their place")
	}
	is(h.r, "helper", "p-grace")
	is(h.r, "lead", "p-grace")
}
