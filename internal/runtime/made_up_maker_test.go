package runtime

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/fit"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/rules"
)

// hill is a maker of models that no line of Agenity knows. This file is all that there is of it.
const hill = `version: agenity.org/v1
kind: connector
id: hill
name: Hill
about: A made-up maker of models.
page: https://hill.example
gives:
  - kind: models
    id: hill
    name: Hill
    account: hill-api
    form: openai-chat
    address: https://models.hill.example/v1
    env: HILL_API_KEY
    programs: [opencode, lean-coder]
    usd_per_day: 4
    models:
      - {id: hill-peak-2, context: 200000, price: {in: 2, cached: 0.2, written: 3, out: 8}, leads: true}
      - {id: hill-foot-2, context: 64000, price: {in: 0.1, cached: 0.01, out: 0.4}, limits: {tokens_per_minute: 50000}, starts: 1}
faults:
  - {code: basket_empty, means: limit, says: The basket of Hill is empty until tomorrow.}
  - {words: no more apples, means: limit, says: The basket of Hill is empty until tomorrow.}
  - {words: who are you, means: sign-in, says: Hill does not know this key any more.}
  - {status: 402, says: Hill wants money.}
knows:
  names: {hill: "Hill "}
  fits:
    - {skill: code-review, models: [hill-foot-2], level: full, on: 2027-01-02, why: It misses most faults without the whole text.}
asks:
  - {id: hill-api, name: Hill, get_key: "https://hill.example/keys"}
`

// A maker of models that somebody brings with one file has all that the ones of Agenity have.
func TestAMakerOfOneFile(t *testing.T) {
	connectorstest.Brings(t, hill)
	r, home := sharedHomeRuntime(t)
	for _, name := range []string{"HILL_API_KEY", "GROQ_API_KEY", "CEREBRAS_API_KEY", "OPENCODE_MODEL", "CHEPHERD_DEFAULT_MODEL"} {
		t.Setenv(name, "")
	}
	r.SetVault(&fakeVault{creds: map[string]fakeCred{"mine": {meta: VaultCredMeta{ID: "mine", Provider: "hill.hill-api"}, value: "k-hill"}}})
	starts := func(program, model string) SpawnRequest {
		t.Helper()
		got, _, err := startsWith(t, r, home, SpawnSpec{AgentSlug: program, StatSheet: AgentStatSheet{ModelTier: model}})
		if err != nil {
			t.Fatalf("%s with %q: %v", program, model, err)
		}
		return got
	}

	t.Run("its key goes to the agents that use it", func(t *testing.T) {
		for program, want := range map[string]string{"lean-coder": "k-hill", "qwen-code": "", "copilot": "", "gemini-cli": "", "aider": ""} {
			model := ""
			if want != "" {
				model = "hill/hill-peak-2"
			}
			if got := variable(starts(program, model).Env, "HILL_API_KEY"); got != want {
				t.Errorf("%s has %q as the key of Hill", program, got)
			}
		}
		// Where the call goes through Agenity, no agent sees it.
		if got := starts("opencode", "hill/hill-peak-2"); strings.Contains(strings.Join(got.Env, " "), "k-hill") {
			t.Error("the key is in the variables of OpenCode")
		}
		if agentOnly("SOME_API_KEY") || !agentOnly("HILL_API_KEY") {
			t.Error("its variable is not known as one that only its agents get")
		}
	})

	t.Run("a program that knows no maker hears where it is", func(t *testing.T) {
		at := []string{"--base-url", "https://models.hill.example/v1", "--key-env", "HILL_API_KEY", "--model"}
		if got := starts("lean-coder", "hill/hill-peak-2").Argv; !slices.Equal(got[len(got)-6:], append(at, "hill-peak-2")) {
			t.Errorf("it starts with %q", got)
		}
		if got := starts("lean-coder", "").Argv; !slices.Equal(got[len(got)-6:], append(at, "hill-foot-2")) { // the one that starts an agent
			t.Errorf("without a choice it starts with %q", got)
		}
	})

	t.Run("one of its models starts an agent for which nobody chose one", func(t *testing.T) {
		spec := SpawnSpec{AgentSlug: "opencode", Env: []string{"HILL_API_KEY=made-up"}}
		if got := opencodeModelFromEnv(spec, true); got != "hill/hill-foot-2" {
			t.Errorf("it starts with %q", got)
		}
	})

	t.Run("its models have a name, a price and a context", func(t *testing.T) {
		p, _ := register.Current().Provider("hill")
		if p.Models[0].Name != "Hill Peak 2" || p.Models[0].Context != 200000 || p.Models[0].Price == nil || p.Models[0].Price.Written != 3 || p.PerDay != 4 {
			t.Errorf("the page shows %+v", p)
		}
		if e := r.fitTable().For("code-review", "opencode", "hill/hill-foot-2"); e.Level != fit.Full || e.By != fit.ByMaker {
			t.Errorf("for a review it is told %s, by %s", e.Level, e.By)
		}
	})

	t.Run("what it says stops an agent", func(t *testing.T) {
		for said, want := range map[string]struct {
			status int
			halt   string
		}{
			"There are No More Apples today.":     {400, HaltLimit},
			"Who are you?":                        {400, HaltSignIn},
			"The apple fell down.":                {400, ""},
			"The quota is used up, come tomorrow": {429, HaltLimit}, // what every maker says
			"There is nothing in your purse.":     {402, HaltPlan},
		} {
			r.mu.Lock()
			r.desired["h"] = &desired{id: "h", runsOn: "hill/hill-peak-2", spec: SpawnSpec{Name: "h", AgentSlug: "opencode"}}
			r.mu.Unlock()
			class := drive.OfUs // what the driver makes of words that it does not know
			if want.status != 400 {
				class = drive.OfLimit
			}
			data, _ := json.Marshal(drive.FailedData{Class: class, Status: want.status})
			o, halt := &spoke{r: r, by: Caller{ID: "h", Name: "h"}}, ""
			o.reacts(drive.Event{Kind: drive.Failed, At: time.Now(), Text: said, Data: data})
			if h := o.halt.Load(); h != nil {
				halt = h.Kind
				if (h.Until != nil) != (halt == HaltLimit) {
					t.Errorf("%q: it waits until %v", said, h.Until)
				}
			}
			if halt != want.halt {
				t.Errorf("%q stops it with %q, want %q", said, halt, want.halt)
			}
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.desired, "h")
	})

	t.Run("a role can have one of them", func(t *testing.T) {
		c := r.Choices(Order{})
		i := slices.IndexFunc(c.Providers, func(p ProviderChoice) bool { return p.ID == "hill" })
		if i < 0 || len(c.Providers[i].Accounts) != 1 || len(c.Providers[i].Models) != 2 {
			t.Fatalf("a person can choose of %+v", c.Providers)
		}
		model := "opencode hill/hill-peak-2"
		if err := ruled(t, r).ChangeRole(t.Context(), "p-ada", "", "code-reviewer", rules.ARole{Model: &model}); err != nil {
			t.Fatal(err)
		}
		for _, one := range r.Choices(Order{}).Roles {
			if one.ID == "code-reviewer" && (one.RunsOn == nil || one.RunsOn.Model != "hill/hill-peak-2") {
				t.Errorf("the role runs on %+v", one.RunsOn)
			}
		}
		for _, p := range c.Programs {
			if p.ID == "opencode" && p.Providers["hill"] != register.OpenAIChat {
				t.Errorf("OpenCode speaks %q with it", p.Providers["hill"])
			}
		}
	})
}
