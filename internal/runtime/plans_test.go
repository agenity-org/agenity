package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	limits "github.com/agenity-org/agenity/internal/quota"
	"github.com/agenity-org/agenity/internal/register"
)

// makers are those of the plans, and what they say about each key.
type makers struct {
	mu    sync.Mutex
	fresh time.Time          // when the five hours begin anew
	used  map[string]float64 // per cent of them, by the key
	fails error
	asked int
}

func (m *makers) says(now time.Time, key string, used float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.used[key], m.fresh = used, now.Add(3*time.Hour)
}

func (m *makers) ask(_ register.Plan, key string) ([]limits.Limit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked++
	used, known := m.used[key]
	if m.fails != nil {
		return nil, m.fails
	} else if !known {
		return nil, limits.ErrRefused
	}
	return []limits.Limit{{Window: 5 * time.Hour, Used: used, Reset: m.fresh}, {Window: 7 * 24 * time.Hour, Used: used / 10, Reset: m.fresh.Add(50 * time.Hour)}}, nil
}

// withPlans gives the house an OpenCode and plans, each with its kind and its key.
func (h *shiftHouse) withPlans(plans map[string]string) *makers {
	h.t.Helper()
	write(h.t, filepath.Join(h.bin, "opencode"), `#!/bin/sh
printf 'Build · GLM-5.4\nBuild · GLM-5.3\nBuild · Kimi K3.1 Pro\nBuild · Kimi K3.2 Flash\nready\n'
while read -r line; do printf '%s: %s\n' "$CHEPHERD_AGENT_NAME" "$line" >> `+h.bin+`/heard; done
`)
	if err := os.Chmod(filepath.Join(h.bin, "opencode"), 0o755); err != nil {
		h.t.Fatal(err)
	}
	m := &makers{fresh: h.now.Add(3 * time.Hour), used: map[string]float64{}}
	vault := &fakeVault{creds: map[string]fakeCred{}}
	for id, kind := range plans {
		vault.creds[id] = fakeCred{meta: VaultCredMeta{ID: id, Provider: kind, Label: "Plan " + id}, value: "key of " + id}
		m.used["key of "+id] = 0
	}
	h.r.SetVault(vault)
	h.r.mu.Lock()
	h.r.shifts.plans.ask = m.ask
	h.r.mu.Unlock()
	return m
}

func (h *shiftHouse) runsOn(name string) string {
	d := h.one(name)
	return d.spec.AgentSlug + " " + d.spec.StatSheet.ModelTier + " " + d.spec.ClaudeAccount
}

// From Claude to the plan of another maker and back, with the model of each that fits.
func TestAPlanOfAnotherMakerTakesPartInTheShifts(t *testing.T) {
	h := newShiftHouse(t)
	h.useFor("newest", ForItself)
	m := h.withPlans(map[string]string{"glm": "glm-plan"})
	h.r.mu.Lock() // the lead chose a model for its helper
	h.r.wantedLocked("helper").spec.StatSheet.ModelTier = "claude-haiku-5-5"
	h.r.mu.Unlock()

	h.uses("helper", 93, 2*time.Hour)
	h.shift("glm")
	if h.runsOn("lead") != "opencode glm-plan/glm-5.4 glm" || h.runsOn("helper") != "opencode glm-plan/glm-5.3 glm" {
		t.Fatalf("they go on with %q and %q", h.runsOn("lead"), h.runsOn("helper"))
	}
	if h.one("lead").plan == nil || h.one("helper").took.Note == "" || h.said(`A new lead goes on with this, on "Plan glm"`) != 1 {
		t.Error("the plan, the note or the line for the person is lost")
	}

	h.look(2 * time.Hour) // Claude is fresh again
	m.says(h.now, "key of glm", 97)
	h.look(askEvery + time.Second)
	h.shift("work")
	if h.runsOn("lead") != "claude-code  work" || h.runsOn("helper") != "claude-code claude-haiku-5-5 work" {
		t.Errorf("back they go on with %q and %q", h.runsOn("lead"), h.runsOn("helper"))
	}
	all, _ := h.r.Subscriptions()
	if last := all[len(all)-1]; last.ID != "glm" || last.Maker != "glm-plan" || last.Five == nil || last.Five.Used != 97 || last.Week == nil || last.Ended {
		t.Errorf("the page shows %+v", last)
	}
}

// Another plan of the same maker comes first, and there the same model goes on.
func TestThePlanOfTheSameMakerComesFirst(t *testing.T) {
	h := newShiftHouse(t)
	m := h.withPlans(map[string]string{"one": "kimi-plan", "two": "kimi-plan"})
	h.r.mu.Lock()
	for _, d := range h.r.desired {
		d.spec.startedBy, d.spec.further = "", nil
	}
	h.r.mu.Unlock()
	h.start(h.r, SpawnSpec{Name: "more", Team: "crew", AgentSlug: "opencode", ClaudeTokenID: "one", StatSheet: AgentStatSheet{ModelTier: "kimi-plan/k3.1-pro"}})
	if h.runsOn("more") != "opencode kimi-plan/k3.1-pro one" {
		t.Fatalf("it starts with %q", h.runsOn("more"))
	}
	m.says(h.now, "key of one", 97)
	h.look(askEvery + time.Second)
	until(t, "it goes on on the other plan", func() bool {
		h.look(aLook)
		h.act()
		return h.runsOn("more") == "opencode kimi-plan/k3.1-pro two"
	})
}

func TestWhereAnAgentOnAPlanStarts(t *testing.T) {
	h := newShiftHouse(t)
	m := h.withPlans(map[string]string{"one": "glm-plan"})
	starts := func(spec SpawnSpec) string {
		spec.AgentSlug, spec.StatSheet.ModelTier = "opencode", "glm-plan/glm-5.3"
		if err := h.r.choosePlan(&spec); err != nil {
			return err.Error()
		}
		return spec.plan + spec.ClaudeAccount
	}
	if got := starts(SpawnSpec{startedBy: "x"}); got != "one" {
		t.Errorf("with room it starts on %s", got)
	}
	h.isFull("one", 99)
	if got := starts(SpawnSpec{startedBy: "x"}); !strings.Contains(got, "GLM Coding Plan has no room for another agent now. It is fresh again at ") {
		t.Errorf("without room: %s", got)
	}
	if got := starts(SpawnSpec{}); got != "one" {
		t.Errorf("a person starts it all the same, on %s", got)
	}
	if err := h.r.TakesPlan("glm-plan", " key of one\n", nil); err != nil {
		t.Error(err)
	}
	if err := h.r.TakesPlan("glm-plan", "another", nil); err == nil || strings.Contains(err.Error(), "another") {
		t.Errorf("a wrong key: %v", err)
	}
	m.fails = errors.New("no answer")
	if err := h.r.TakesPlan("glm-plan", "another", nil); err != nil {
		t.Errorf("a maker that does not answer: %v", err)
	}
}

// What a maker says, or does not say.
func TestAPlanThatItsMakerRefuses(t *testing.T) {
	h := newShiftHouse(t)
	m := h.withPlans(map[string]string{"one": "glm-plan"})
	now := time.Now()
	for _, c := range []struct {
		name  string
		used  float64 // below 0: the key is refused
		fails error
		takes bool
	}{
		{"nearly empty", 5, nil, true},
		{"used up elsewhere by the person", 99, nil, false},
		{"fresh again", 0, nil, true},
		{"refused", -1, nil, false},
		{"accepted again", 1, nil, true},
		{"no answer: then what is known counts", 0, errors.New("no answer"), true},
	} {
		now = now.Add(10 * time.Hour)
		m.mu.Lock()
		m.fails, m.fresh = c.fails, now.Add(3*time.Hour)
		if delete(m.used, "key of one"); c.used >= 0 {
			m.used["key of one"] = c.used
		}
		m.mu.Unlock()
		if got := h.r.takesAgent("one", now); got != c.takes {
			t.Errorf("%s: it takes an agent: %v", c.name, got)
		}
		if a, _ := h.r.planByAccount("one"); a.Ended != (c.used < 0) {
			t.Errorf("%s: shown as ended: %v", c.name, a.Ended)
		}
	}

	// A call that is refused while the maker does not say how full it is.
	h.start(h.r, SpawnSpec{Name: "more", Team: "crew", AgentSlug: "opencode", StatSheet: AgentStatSheet{ModelTier: "glm-plan/glm-5.3"}})
	used := func() float64 {
		h.r.mu.Lock()
		defer h.r.mu.Unlock()
		used, _, _ := h.r.shifts.meterOf("one").used(time.Now())
		return used
	}
	h.r.mu.Lock()
	h.r.shifts.plans.asked, h.r.shifts.Meters = map[string]time.Time{}, nil
	h.r.mu.Unlock()
	h.r.PlanIsFull(h.caller("more").ID)
	until(t, "it counts as full", func() bool { return used() == 100 })
	h.r.PlanIsFull(h.caller("lead").ID) // on Claude: nobody is asked
}

func TestWhichModelGoesOn(t *testing.T) {
	t.Parallel()
	points := func(kind string, n float64) map[string]float64 { return map[string]float64{kind: n} }
	for _, c := range []struct {
		name       string
		models     []register.Model
		lead, told bool
		want       string
	}{
		{"nobody measured one: no lead", []register.Model{{ID: "a"}}, true, false, ""},
		{"but a person said so", []register.Model{{ID: "a"}}, true, true, "a"},
		{"it is marked", []register.Model{{ID: "a"}, {ID: "b", Leads: true}}, true, false, "b"},
		{"it was measured", []register.Model{{ID: "a", Measured: points("lead", 0.5)}, {ID: "b", Measured: points("lead", 0.95)}}, true, false, "b"},
		{"it leads badly", []register.Model{{ID: "a", Measured: points("lead", 0.5)}}, true, false, ""},
		{"a helper: the best one", []register.Model{{ID: "a", Measured: points("fix", 0.5)}, {ID: "b", Measured: points("fix", 1)}}, false, false, "b"},
		{"a helper: not the one for leads", []register.Model{{ID: "a", Leads: true}, {ID: "b"}}, false, false, "b"},
		{"a helper: there is only that", []register.Model{{ID: "a", Leads: true}}, false, false, "a"},
		{"no model", nil, false, false, ""},
	} {
		got := ableOn(register.Program{ID: "p", AnySource: true}, register.Provider{ID: "s", Models: c.models}, c.lead, c.told, (&Runtime{}).leadsFrom())
		if want := (worker{"p", "s/" + c.want}); c.want == "" && got != (worker{}) || c.want != "" && got != want {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}
