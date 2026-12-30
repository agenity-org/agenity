package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/register"
)

// planHouse is a runtime with a program "coder" and two models of the source "house".
func planHouse(t *testing.T) *Runtime { return houseWith(t, "/bin/cat") }

func houseWith(t *testing.T, coder string) *Runtime {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	for name, text := range map[string]string{
		"house.yaml": "version: agenity.org/v1\nkind: provider\nid: house\nname: House\naccount: house-api\nenv: HOUSE_KEY\noffers: {openai-chat: \"http://127.0.0.1:1/v1\"}\n" +
			"models: [{id: small, price: {in: 1, out: 10}, skills: 3}, {id: big, price: {in: 5, out: 50}}, {id: tiny, price: {in: 0.1, out: 0.5}}]\n",
		"coder.yaml": "version: agenity.org/v1\nkind: program\nid: coder\nname: Coder\nspeaks: [openai-chat]\nany_source: true\ncommand: {binary: " + coder + "}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r, _ := sharedHomeRuntime(t)
	r.SetVault(&fakeVault{creds: map[string]fakeCred{"house": {meta: VaultCredMeta{ID: "house", Provider: "house-api"}, value: "a-key"}}})
	return r
}

// answers is the lead's note of what the person has just said to its plan.
func answers(r *Runtime, yes bool, together int, usd float64) (Plan, error) {
	r.PersonSaid("lead", "")
	r.mu.Lock()
	id := r.wantedLocked("lead").id
	r.mu.Unlock()
	return r.AnswerPlan(Caller{ID: id, Name: "lead"}, yes, "their words", "", together, usd)
}

// waitsForAYes is the setting of a person who wants to be asked before bigger work.
func waitsForAYes(t *testing.T, r *Runtime) {
	t.Helper()
	if err := r.AskFirst(true); err != nil {
		t.Fatal(err)
	}
}

// Up to three helpers are small work: the lead asks nobody. The setting of the person is above all.
func TestSmallWorkBeginsAtOnce(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	for i, name := range []string{"a", "b", "c", "d"} {
		_, err := startsOne(t, r, lead, name, "house/big")
		if small := i < withoutPlan; small != (err == nil) {
			t.Errorf("helper %d without a plan: %v", i+1, err)
		} else if !small && (!errors.Is(err, ErrPlan) || !strings.Contains(err.Error(), "agenity.propose_plan")) {
			t.Errorf("the lead does not hear what to do: %v", err)
		}
	}
	for _, name := range []string{"b", "c"} {
		if err := r.Stop(name); err != nil {
			t.Fatal(err)
		}
	}
	for _, wrong := range []int{0, -1, mostTogether + 1} {
		if err := r.ChangeSetup(nil, nil, nil, &wrong, nil); err == nil {
			t.Errorf("%d helpers at the same time can be set", wrong)
		}
	}
	one := 1
	if err := r.ChangeSetup(nil, nil, nil, &one, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := startsOne(t, r, lead, "e", "house/small"); err == nil || !strings.Contains(err.Error(), "has set at most 1") {
		t.Errorf("over the setting: %v", err)
	}
	if _, err := r.ProposePlan(lead, Plan{How: "x", Together: 2, USD: 3, Agents: []PlannedAgent{{Program: "coder", Model: "house/small", Does: "x"}}}); err == nil || !strings.Contains(err.Error(), "at most 1") {
		t.Errorf("a plan over the setting: %v", err)
	}
}

// The lead says what the person answered. Agenity knows whether they said anything at all since
// they could know the plan, in the conversation or in the terminal of the lead.
func TestAYesIsAWordOfThePerson(t *testing.T) {
	r := planHouse(t)
	waitsForAYes(t, r)
	lead := someLead(t, r)
	plan := Plan{How: "x", Together: 4, USD: 3, Agents: []PlannedAgent{{Program: "coder", Model: "house/small", Does: "x"}}}
	r.PersonSaid("lead", "") // before there is a plan
	if _, err := r.AnswerPlan(lead, true, "yes", "", 0, 0); !errors.Is(err, ErrPlan) {
		t.Errorf("a yes to no plan: %v", err)
	}
	_, run := r.Get("lead")
	for _, by := range []string{"lead", run.ID} {
		if _, err := r.ProposePlan(lead, plan); err != nil {
			t.Fatal(err)
		}
		if _, err := r.AnswerPlan(lead, true, "yes", "", 0, 0); !errors.Is(err, ErrPlan) || !strings.Contains(err.Error(), "written nothing") {
			t.Errorf("the person has said nothing, and the lead has a yes: %v", err)
		}
		r.PersonSaid("nobody", "")
		r.PersonSaid(by, "")
		if _, err := r.AnswerPlan(lead, true, " ", "", 0, 0); err == nil {
			t.Error("a yes without a word")
		}
		if _, err := r.AnswerPlan(lead, true, "yes, but with 60", "", 60, 0); err == nil {
			t.Error("more than the settings allow")
		}
		if p, err := r.AnswerPlan(lead, true, "yes", "", 0, 0); err != nil || p.State != PlanApproved || p.Together != 4 || p.USD != 3 {
			t.Errorf("yes, named by %s: %+v, %v", by, p, err)
		}
	}
	for i := range 5 {
		if _, err := startsOne(t, r, lead, fmt.Sprintf("h%d", i), "house/big"); (err == nil) != (i < 4) {
			t.Errorf("helper %d of 4: %v", i+1, err)
		}
	}
}

func TestALeadStartsOthersOnlyAsAPersonApproved(t *testing.T) {
	r := planHouse(t)
	waitsForAYes(t, r)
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
	if got := r.info[r.byName["lead"]].StatSheet.TokenBudgetUSD; got != firstUSD {
		t.Errorf("before its plan the lead has $%v", got)
	}

	plan := Plan{How: "Two make it, I look.", Together: 2, USD: 5, Agents: []PlannedAgent{{Program: "coder", Model: "house/small", Does: "writes code"}}}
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
		if _, err := r.ProposePlan(lead, p); err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("a plan with a wrong %q: %v", what, err)
		}
	}
	if _, err := r.ProposePlan(lead, plan); err != nil {
		t.Fatal(err)
	}
	if p, err := answers(r, false, 0, 0); err != nil || p.State != PlanNone {
		t.Fatalf("no: %+v, %v", p, err)
	}
	if _, err := answers(r, true, 2, 3); err == nil {
		t.Error("a plan that was answered was approved afterwards")
	}
	if _, err := r.ProposePlan(lead, plan); err != nil {
		t.Fatal(err)
	}
	if p, err := answers(r, true, 0, 5.5); err == nil {
		t.Errorf("more money than the person has read: %+v", p)
	}
	if p, err := answers(r, true, 0, 4); err != nil || p.State != PlanApproved || p.USD != 4 {
		t.Fatalf("yes: %+v, %v", p, err)
	}
	if got := r.info[r.byName["lead"]].StatSheet.TokenBudgetUSD; got != 4 {
		t.Errorf("the lead has $%v, and the person said 4", got)
	}

	one, err := start(lead, "one", "house/small")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.ProposePlan(one, plan); !errors.Is(err, ErrPlan) {
		t.Errorf("a helper proposed a plan: %v", err)
	}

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
	if _, err := r.ProposePlan(lead, more); err != nil {
		t.Fatal(err)
	}
	_, err = start(lead, "third", "house/small")
	refused("while a second plan waits", err, "at most 2 may work at the same time")
	if p, err := answers(r, false, 0, 0); err != nil || p.State != PlanApproved || p.Together != 2 || p.USD != 4 {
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
		if _, err := r.ProposePlan(Caller{ID: info.AgentID, Name: "lead"}, Plan{Goal: said, How: "I write it.", USD: 1}); err != nil {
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
