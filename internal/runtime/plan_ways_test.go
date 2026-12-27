package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

func someLead(t *testing.T, r *Runtime) Caller {
	t.Helper()
	info, _, err := r.Spawn(SpawnSpec{Name: "lead", AgentSlug: "coder", Team: "x", Role: Role(RoleMemberOrchestrator), Cwd: t.TempDir(), ByPerson: true, Goal: "Make it", StatSheet: AgentStatSheet{ModelTier: "house/small"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("lead") })
	return Caller{ID: info.AgentID, Name: "lead"}
}

func startsOne(t *testing.T, r *Runtime, by Caller, name, model string) (Caller, error) {
	t.Helper()
	info, _, err := r.SpawnFor(by, SpawnSpec{Name: name, AgentSlug: "coder", StatSheet: AgentStatSheet{ModelTier: model}})
	if err != nil {
		return Caller{}, err
	}
	t.Cleanup(func() { _ = r.Stop(name) })
	return Caller{ID: info.AgentID, Name: name}, nil
}

// TestHelpersWithoutTheirLead: A person removed the lead: its helpers start nobody and wait for a person before they use more money.
func TestHelpersWithoutTheirLead(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	if err := r.ProposePlan(lead, Plan{How: "x", Together: 2, USD: 3, Agents: []PlannedAgent{{Program: "coder", Model: "house/small", Does: "x"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AnswerPlan("lead", planTime(r, "lead"), true, 1, 3); err != nil {
		t.Fatal(err)
	}
	ada, err := startsOne(t, r, lead, "ada", "house/small")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := startsOne(t, r, ada, "early", "house/big"); err == nil {
		t.Fatal("the plan did not hold while the lead was there")
	}
	call, err := r.ModelFor(ada, "house")
	if err != nil {
		t.Fatal(err)
	}
	r.CountModel(call, Spent{Out: 1_000_000}) // $10 of $3
	if _, err := r.ModelFor(ada, "house"); err == nil {
		t.Fatal("the money did not hold while the lead was there")
	}
	if err := r.Stop("lead"); err != nil {
		t.Fatal(err)
	}
	started := 0
	for i := range 3 {
		if _, err := startsOne(t, r, ada, fmt.Sprintf("late%d", i), "house/big"); err == nil {
			started++
		}
	}
	_, err = r.ModelFor(ada, "house")
	if started > 0 || err == nil {
		t.Errorf("after the lead was removed its helper started %d of 3 with a model that nobody approved (approved: 1 at a time); its next call of the model: %v", started, err)
	}
}

func TestAPlanThatChangesWhileItIsRead(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	if err := r.ProposePlan(lead, Plan{How: "One small helper.", Together: 1, USD: 1, Agents: []PlannedAgent{{Program: "coder", Model: "house/small", Does: "reads"}}}); err != nil {
		t.Fatal(err)
	}
	read := planTime(r, "lead") // the page shows this one. Before the yes arrives:
	time.Sleep(time.Millisecond)
	if err := r.ProposePlan(lead, Plan{How: "Other work.", Together: 1, USD: 1, Agents: []PlannedAgent{{Program: "coder", Model: "house/big", Does: "x"}}}); err != nil {
		t.Fatal(err)
	}
	for _, yes := range []bool{true, false} {
		if _, err := r.AnswerPlan("lead", read, yes, 1, 1); !errors.Is(err, ErrOtherPlan) {
			t.Errorf("an answer (%v) to a plan that is not there any more: %v", yes, err)
		}
	}
	if _, err := startsOne(t, r, lead, "dear", "house/big"); err == nil {
		t.Error("nobody said yes to the second plan, and its helper was started")
	}
	if _, err := r.AnswerPlan("lead", planTime(r, "lead"), true, 1, 1); err != nil {
		t.Errorf("the answer to the second plan: %v", err)
	}
}

// TestNoStoredKeyInTheEnvironment: Also when the choice of the model names no source, or there is none.
func TestNoStoredKeyInTheEnvironment(t *testing.T) {
	const madeUp = "a-made-up-key"
	for _, model := range []string{"nosuch/x", "foo", ""} {
		t.Run("model "+model, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("CHEPHERD_REGISTER_DIR", dir)
			// As shipped, but the binary writes down what it got.
			text := "version: agenity.org/v1\nkind: program\nid: opencode\nname: OpenCode\nadapter: opencode\nspeaks: [openai-chat, anthropic-messages, gemini]\nany_source: true\n" +
				"command: {binary: /bin/sh, args: [-c, 'printf \"%s\" \"$OPENAI_API_KEY\" > part; mv part got; exec cat > /dev/null']}\n" +
				"keys:\n  - {env: GROQ_API_KEY, from: groq-api}\n  - {env: CEREBRAS_API_KEY, from: cerebras-api}\n  - {env: OPENAI_API_KEY, from: openai-api}\n  - {env: ANTHROPIC_API_KEY, from: anthropic-api}\n" +
				"model: {env: OPENCODE_MODEL}\nsettings: .config/opencode/opencode.json\nsettings_env: OPENCODE_CONFIG\n"
			if err := os.WriteFile(filepath.Join(dir, "opencode.yaml"), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			r, _ := sharedHomeRuntime(t)
			r.SetVault(&fakeVault{creds: map[string]fakeCred{"o": {meta: VaultCredMeta{ID: "o", Provider: "openai-api"}, value: madeUp}}})
			work := t.TempDir()
			boss, _, err := r.Spawn(SpawnSpec{Name: "boss", AgentSlug: "opencode", Team: "x", Cwd: work, StatSheet: AgentStatSheet{ModelTier: "openai/gpt-5.5"}})
			if err != nil {
				t.Logf("boss: %v", err)
				boss, _, err = r.Spawn(SpawnSpec{Name: "boss", AgentSlug: "opencode", Team: "x", Cwd: work})
				if err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(func() { _ = r.Stop("boss") })
			sub := filepath.Join(work, "sub")
			if err := os.Mkdir(sub, 0o755); err != nil {
				t.Fatal(err)
			}
			if _, _, err := r.SpawnFor(Caller{ID: boss.AgentID, Name: "boss"}, SpawnSpec{Name: "helper", AgentSlug: "opencode", Cwd: sub, StatSheet: AgentStatSheet{ModelTier: model}}); err != nil {
				t.Logf("held: %v", err)
				return
			}
			t.Cleanup(func() { _ = r.Stop("helper") })
			for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
				if b, err := os.ReadFile(filepath.Join(sub, "got")); err == nil {
					if strings.Contains(string(b), madeUp) {
						t.Errorf("started by an agent with the model %q, the program has the stored key in its environment", model)
					}
					return
				}
			}
			t.Error("the helper wrote nothing")
		})
	}
}

func TestAKeyStoredUnderANameOfItsOwn(t *testing.T) {
	r := planHouse(t)
	work := t.TempDir()
	dir := os.Getenv("CHEPHERD_REGISTER_DIR")
	text := "version: agenity.org/v1\nkind: program\nid: coder\nname: Coder\nspeaks: [openai-chat]\nany_source: true\ncommand: {binary: /bin/sh, args: [-c, 'env | cut -d= -f1 > part; mv part got; exec cat > /dev/null']}\n"
	if err := os.WriteFile(filepath.Join(dir, "coder.yaml"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	register.Changed()
	// What collectVCSTokenEnv gives when a person starts it: vault.EnvFor(nil).
	if _, _, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "coder", Team: "x", Cwd: work, ByPerson: true, Env: []string{"HOUSE_KEY=a-key", "MY_HOUSE_KEY=a-key"}, StatSheet: AgentStatSheet{ModelTier: "house/small"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("ada") })
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if b, err := os.ReadFile(filepath.Join(work, "got")); err == nil {
			names := strings.Fields(string(b))
			if slices.Contains(names, "HOUSE_KEY") || slices.Contains(names, "MY_HOUSE_KEY") {
				t.Errorf("HOUSE_KEY %v, MY_HOUSE_KEY %v", slices.Contains(names, "HOUSE_KEY"), slices.Contains(names, "MY_HOUSE_KEY"))
			}
			return
		}
	}
	t.Error("nothing written")
}

func TestManyCallsAtOnce(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	plan := Plan{How: "x", Together: 2, USD: 1000, Agents: []PlannedAgent{{Program: "coder", Model: "house/small", Does: "x"}}}
	if err := r.ProposePlan(lead, plan); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AnswerPlan("lead", planTime(r, "lead"), true, 2, 1000); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	started := []string{}
	for i := range 6 {
		wg.Go(func() {
			name := fmt.Sprintf("h%d", i)
			if _, _, err := r.SpawnFor(lead, SpawnSpec{Name: name, AgentSlug: "coder", StatSheet: AgentStatSheet{ModelTier: "house/small"}}); err == nil {
				mu.Lock()
				started = append(started, name)
				mu.Unlock()
			}
		})
	}
	for range 4 {
		wg.Go(func() {
			for i := range 20 {
				if c, err := r.ModelFor(lead, "house"); err == nil {
					r.CountModel(c, Spent{In: 1, Out: 1})
				}
				for _, info := range r.List() {
					_ = fmt.Sprintf("%+v %+v", info.Plan, info.Spent)
				}
				if i%5 == 0 {
					_ = r.GiveMoney("lead", float64(1000+i))
				}
			}
		})
	}
	wg.Go(func() {
		for range 10 {
			_ = r.ProposePlan(lead, plan)
			_, _ = r.AnswerPlan("lead", planTime(r, "lead"), true, 2, 1000)
		}
	})
	wg.Wait()
	for _, name := range started {
		defer func() { _ = r.Stop(name) }()
	}
	if len(started) != 2 {
		t.Errorf("%d were started at once, approved are 2", len(started))
	}
	_, info := r.Get("lead")
	if info.Spent == nil || info.Spent.Calls != 80 {
		t.Errorf("80 calls are counted as %+v", info.Spent)
	}
}
