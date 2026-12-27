package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// planHouse is a runtime with a program "coder" and two models of the source "house".
func planHouse(t *testing.T) *Runtime {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	for name, text := range map[string]string{
		"house.yaml": "version: agenity.org/v1\nkind: provider\nid: house\nname: House\naccount: house-api\nenv: HOUSE_KEY\noffers: {openai-chat: \"http://127.0.0.1:1/v1\"}\n" +
			"models: [{id: small, price: {in: 1, out: 10}}, {id: big, price: {in: 5, out: 50}}]\n",
		"coder.yaml": "version: agenity.org/v1\nkind: program\nid: coder\nname: Coder\nspeaks: [openai-chat]\nany_source: true\ncommand: {binary: /bin/cat}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r, _ := sharedHomeRuntime(t)
	r.SetVault(&fakeVault{creds: map[string]fakeCred{"house": {meta: VaultCredMeta{ID: "house", Provider: "house-api"}, value: "a-key"}}})
	return r
}

// planTime names the plan of the agent that is there now, as the page does after it showed it.
func planTime(r *Runtime, name string) time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.wantedLocked(name); d != nil && d.plan != nil {
		return d.plan.At
	}
	return time.Time{}
}

func TestALeadStartsOthersOnlyAsAPersonApproved(t *testing.T) {
	r := planHouse(t)
	work := t.TempDir()
	start := func(by Caller, name, model string) (Caller, error) {
		info, _, err := r.SpawnFor(by, SpawnSpec{Name: name, AgentSlug: "coder", StatSheet: AgentStatSheet{ModelTier: model}})
		if err != nil {
			return Caller{}, err
		}
		t.Cleanup(func() { _ = r.Stop(name) })
		return Caller{ID: info.AgentID, Name: name}, nil
	}
	info, _, err := r.Spawn(SpawnSpec{Name: "lead", AgentSlug: "coder", Team: "x", Role: Role(RoleMemberOrchestrator), Cwd: work, ByPerson: true, Goal: "Make it\nfaster", StatSheet: AgentStatSheet{ModelTier: "house/small"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("lead") })
	lead := Caller{ID: info.AgentID, Name: "lead"}
	refused := func(what string, err error, say string) {
		t.Helper()
		if !errors.Is(err, ErrPlan) || !strings.Contains(err.Error(), say) {
			t.Errorf("%s: %v, want it refused with %q", what, err, say)
		}
	}
	_, err = start(lead, "early", "house/small")
	refused("without a plan", err, "no plan that a person approved")
	if got := r.info[r.byName["lead"]].StatSheet.TokenBudgetUSD; got != firstUSD {
		t.Errorf("before its plan the lead has $%v", got)
	}

	plan := Plan{How: "Two make it, I look.", Together: 2, USD: 3, Agents: []PlannedAgent{{Program: "coder", Model: "house/small", Does: "writes code"}}}
	for what, bad := range map[string]func(p *Plan){
		"how":             func(p *Plan) { p.How = " " },
		"together":        func(p *Plan) { p.Together = 0 },
		"usd":             func(p *Plan) { p.USD = 0 },
		"nobody":          func(p *Plan) { p.Agents = []PlannedAgent{{Program: "nobody", Model: "house/small", Does: "x"}} },
		"house/huge":      func(p *Plan) { p.Agents = []PlannedAgent{{Program: "coder", Model: "house/huge", Does: "x"}} },
		"the coder helpe": func(p *Plan) { p.Agents = []PlannedAgent{{Program: "coder", Model: "house/small"}} },
	} {
		p := plan
		bad(&p)
		if err := r.ProposePlan(lead, p); err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("a plan with a wrong %q: %v", what, err)
		}
	}
	if err := r.ProposePlan(lead, plan); err != nil {
		t.Fatal(err)
	}
	_, err = start(lead, "early", "house/small")
	refused("while the plan waits", err, "no plan that a person approved")
	if p, err := r.AnswerPlan("lead", planTime(r, "lead"), false, 0, 0); err != nil || p.State != PlanNone {
		t.Fatalf("no: %+v, %v", p, err)
	}
	if _, err := r.AnswerPlan("lead", planTime(r, "lead"), true, 2, 3); err == nil {
		t.Error("a plan that was answered was approved afterwards")
	}
	if err := r.ProposePlan(lead, plan); err != nil {
		t.Fatal(err)
	}
	if p, err := r.AnswerPlan("lead", planTime(r, "lead"), true, 2, 4); err != nil || p.State != PlanApproved || p.USD != 4 {
		t.Fatalf("yes: %+v, %v", p, err)
	}
	if got := r.info[r.byName["lead"]].StatSheet.TokenBudgetUSD; got != 4 {
		t.Errorf("the lead has $%v, and the person said 4", got)
	}

	one, err := start(lead, "one", "house/small")
	if err != nil {
		t.Fatal(err)
	}
	_, err = start(lead, "dear", "house/big")
	refused("another model", err, `the model "house/big"`)
	if err := r.ProposePlan(one, plan); !errors.Is(err, ErrPlan) {
		t.Errorf("a helper proposed a plan: %v", err)
	}
	_, err = start(one, "below-dear", "house/big")
	refused("another model below a helper", err, `the model "house/big"`)

	// Of many at once only the one that is left gets the place, also below a helper.
	var all sync.WaitGroup
	var mu sync.Mutex
	started := 0
	for _, name := range []string{"a", "b", "c", "d"} {
		all.Go(func() {
			if _, err := start(one, name, "house/small"); err == nil {
				mu.Lock()
				started++
				mu.Unlock()
			} else if !strings.Contains(err.Error(), "2 helpers") {
				t.Errorf("%s: %v", name, err)
			}
		})
	}
	all.Wait()
	if started != 1 {
		t.Errorf("%d more were started, and one place was left", started)
	}

	// Another plan: the old one holds until the person says yes to the new one.
	more := plan
	more.Together, more.USD = 3, 9
	if err := r.ProposePlan(lead, more); err != nil {
		t.Fatal(err)
	}
	_, err = start(lead, "third", "house/small")
	refused("while a second plan waits", err, "approved 2 at the same time")
	if p, err := r.AnswerPlan("lead", planTime(r, "lead"), false, 0, 0); err != nil || p.State != PlanApproved || p.Together != 2 || p.USD != 4 {
		t.Errorf("after a no to the second plan: %+v, %v", p, err)
	}

	// More money counts at once, and for the plan too.
	r.CountModel(ModelCall{agent: one.ID, above: []string{lead.ID}, Model: register.Model{Price: &register.Price{Out: 1}}}, Spent{Out: 5_000_000})
	if _, err := r.ModelFor(lead, "house"); !errors.Is(err, ErrSpent) {
		t.Errorf("the lead goes on after its helpers have used all: %v", err)
	}
	if err := r.GiveMoney("lead", 5); err == nil || !strings.Contains(err.Error(), "$5.00 are used") {
		t.Errorf("no more than what is used: %v", err)
	}
	if err := r.GiveMoney("lead", 7); err != nil {
		t.Error(err)
	}
	if _, err := r.ModelFor(lead, "house"); err != nil {
		t.Errorf("the lead does not go on with more money: %v", err)
	}

	r.mu.Lock()
	row, err := r.rowLocked(r.desired[lead.ID])
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if again, err := desiredOf(row); err != nil || again.plan == nil || again.plan.State != PlanApproved || again.plan.Goal != "Make it\nfaster" || again.plan.USD != 7 {
		t.Errorf("after a restart: %+v, %v", again.plan, err)
	}
	if _, _, err := r.Spawn(SpawnSpec{Name: "by-hand", AgentSlug: "coder", Cwd: work, ByPerson: true, StatSheet: AgentStatSheet{ModelTier: "house/big"}}); err != nil {
		t.Errorf("a person starts what they want: %v", err)
	}
	_ = r.Stop("by-hand")
}

// What nobody can count is named, and a sum that would hold for nobody is not there.
func TestAPlanSaysWhatNobodyCounts(t *testing.T) {
	planHouse(t)
	house, own := PlannedAgent{Program: "coder", Model: "house/small"}, PlannedAgent{Program: "claude-code", Model: "claude-sonnet-5-6"}
	keys := PlannedAgent{Program: "qwen-code", Model: "dashscope/qwen3-coder"} // it calls the source itself
	for _, c := range []struct {
		lead   PlannedAgent
		agents []PlannedAgent
		usd    float64
		says   string
	}{
		{house, []PlannedAgent{house}, 3, ""},
		{house, []PlannedAgent{house, own, own}, 3, "Claude Code"},
		{own, []PlannedAgent{house}, 3, "Claude Code"},
		{own, []PlannedAgent{own, keys}, 0, "Claude Code, Qwen Code"},
		{own, nil, 0, "Claude Code"},
	} {
		d := &desired{runsOn: c.lead.Model, spec: SpawnSpec{AgentSlug: c.lead.Program}}
		p := Plan{USD: 3, Agents: c.agents, Uncounted: []string{"what an agent says"}}
		d.count(&p)
		if got := strings.Join(p.Uncounted, ", "); p.USD != c.usd || got != c.says || !d.enough(p) {
			t.Errorf("%+v: $%v, not counted %q, enough %v", c, p.USD, got, d.enough(p))
		}
		if p.USD = 0; d.enough(p) != (c.usd == 0) {
			t.Errorf("%+v without money: enough %v", c, d.enough(p))
		}
	}
}

// The goal of a plan is what the lead and the person agreed on while they talked. Without a
// word of the lead the person's first message holds, and later what the last plan said.
func TestAPlanSaysTheGoalAsBothSeeIt(t *testing.T) {
	r := planHouse(t)
	info, _, err := r.Spawn(SpawnSpec{Name: "lead", AgentSlug: "coder", Team: "x", Role: Role(RoleMemberOrchestrator), Cwd: t.TempDir(), ByPerson: true, Goal: "A page", StatSheet: AgentStatSheet{ModelTier: "house/small"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("lead") })
	for _, c := range [][2]string{{"", "A page"}, {" A page with the menu ", "A page with the menu"}, {"", "A page with the menu"}} {
		said, want := c[0], c[1]
		if err := r.ProposePlan(Caller{ID: info.AgentID, Name: "lead"}, Plan{Goal: said, How: "I write it.", USD: 1}); err != nil {
			t.Fatal(err)
		}
		if got := r.wantedLocked("lead").plan.Goal; got != want {
			t.Errorf("the lead said %q: the plan is for %q, want %q", said, got, want)
		}
	}
}

func TestOnlyTheBriefingOfALeadSaysHowToLead(t *testing.T) {
	for _, short := range []bool{true, false} {
		spec := SpawnSpec{Name: "lead", AgentSlug: "opencode", Role: Role(RoleMemberOrchestrator), Goal: "Make it\nfaster"}
		if b := renderFlavorBriefing(spec, nil, "", short); !strings.Contains(b, "> Make it\n> faster\n") || !strings.Contains(b, "propose_plan") || !strings.Contains(b, "write_ticket") || !strings.Contains(b, ".agenity/state.md") {
			t.Errorf("short %v: the lead does not hear its goal:\n%s", short, b)
		}
		spec.Goal = ""
		if b := renderFlavorBriefing(spec, nil, "", short); strings.Contains(b, "propose_plan") {
			t.Errorf("short %v: an agent without a goal hears how to lead", short)
		}
	}
}
