package runtime

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// What an agent uses counts for all above it too, also after the one between them is gone,
// and the least money on the way up is what it has. It is still known after a restart.
func TestTheMoneyOfAnAgentAndItsHelpers(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	most := map[string]float64{"lead": 1, "middle": 0.5, "helper": 5}
	r.mu.Lock()
	for name, above := range map[string][]string{"lead": nil, "middle": {"lead"}, "helper": {"middle", "lead"}, "other": nil} {
		d := &desired{id: name, runsOn: "deepseek/deepseek-flash", spec: SpawnSpec{Name: name, AgentSlug: "opencode", StatSheet: AgentStatSheet{TokenBudgetUSD: most[name]}}}
		if len(above) > 0 {
			d.spec.startedBy, d.spec.further = above[0], above[1:]
		}
		r.desired[name] = d
	}
	r.mu.Unlock()
	t.Setenv("DEEPSEEK_API_KEY", "k")
	use := func(name string, usd float64) {
		t.Helper()
		call, err := r.ModelFor(Caller{ID: name, Name: name}, "deepseek")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		call.Model.Price = &register.Price{Out: 1}
		r.CountModel(call, Spent{Out: int64(usd * 1e6)})
	}
	refused := func(name, by string) {
		t.Helper()
		_, err := r.ModelFor(Caller{ID: name, Name: name}, "deepseek")
		if by == "" && err != nil || by != "" && (!errors.Is(err, ErrSpent) || !strings.Contains(err.Error(), "\""+by+"\"")) {
			t.Errorf("%s: %v, want it refused by %q", name, err, by)
		}
	}
	use("helper", 0.4)
	use("lead", 0.3)
	refused("helper", "")
	use("helper", 0.1)
	refused("helper", "middle")
	refused("middle", "middle")
	refused("lead", "")

	r.mu.Lock()
	row, err := r.rowLocked(r.desired["helper"])
	delete(r.desired, "middle")
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	refused("helper", "")
	use("helper", 0.2)
	refused("helper", "lead")
	refused("lead", "lead")
	refused("other", "")
	r.mu.Lock()
	if d := r.desired["lead"]; math.Abs(d.spent.USD-0.3) > 1e-9 || math.Abs(d.below.USD-0.7) > 1e-9 || d.below.Calls != 3 {
		t.Errorf("the lead has used %+v, and those below it %+v", d.spent, d.below)
	}
	r.mu.Unlock()
	again, err := desiredOf(row)
	if err != nil || math.Abs(again.spent.USD-0.5) > 1e-9 || len(again.above()) != 2 {
		t.Errorf("after a restart: %+v above it %v, %v", again.spent, again.above(), err)
	}
}

// A source of models can have a limit for the day. It holds for all agents together, also after a
// restart, and is over with the day.
func TestASourceHasALimitForTheDay(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	entry := "version: agenity.org/v1\nkind: provider\nid: house\nname: Our models\naccount: house\nenv: HOUSE_KEY\noffers: {openai-chat: \"https://models.example.com/v1\"}\nusd_per_day: 3\nmodels: [{id: big, price: {in: 1, out: 1}}]\n"
	if err := os.WriteFile(filepath.Join(dir, "house.yaml"), []byte(entry), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOUSE_KEY", "k")
	r.mu.Lock()
	for _, name := range []string{"ada", "ben"} {
		r.desired[name] = &desired{id: name, runsOn: "house/big", spec: SpawnSpec{Name: name, AgentSlug: "opencode"}}
	}
	r.mu.Unlock()
	may := func(name string) (ModelCall, error) { return r.ModelFor(Caller{ID: name, Name: name}, "house") }
	for _, name := range []string{"ada", "ben"} {
		call, err := may(name)
		if err != nil {
			t.Fatal(err)
		}
		r.CountModel(call, Spent{Out: 1_600_000})
	}
	if _, err := may("ada"); !errors.Is(err, ErrSpent) || !strings.Contains(err.Error(), "$3.20 of the $3.00 that Our models may cost in a day") {
		t.Errorf("after the sum: %v", err)
	}
	if e := r.Economy(Everybody(), nil); len(e.Sources) != 1 || e.Sources[0] != (SourceDay{"Our models", 3.2, 3}) {
		t.Errorf("the finance manager reads %+v", e.Sources)
	}
	r.today = newModelDay(r.stateDir) // a restart
	if _, err := may("ben"); !errors.Is(err, ErrSpent) {
		t.Errorf("after a restart: %v", err)
	}
	r.today.now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	if _, err := may("ben"); err != nil {
		t.Errorf("the next day: %v", err)
	}
}
