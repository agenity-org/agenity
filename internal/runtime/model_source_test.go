package runtime

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/register"
)

// startsWith starts an agent up to its process and says what that would get.
func startsWith(t *testing.T, r *Runtime, home string, spec SpawnSpec) (SpawnRequest, map[string]any, error) {
	t.Helper()
	var got SpawnRequest
	r.spawner = recorder{&got}
	spec.Name, spec.Team, spec.Cwd = "a1", "team-x", t.TempDir()
	_, _, err := r.Spawn(spec)
	if errors.Is(err, errRecorded) {
		err = nil
	}
	var cfg map[string]any
	if b, e := os.ReadFile(filepath.Join(home, ".config", "opencode", "opencode.json")); e == nil {
		if e := json.Unmarshal(b, &cfg); e != nil {
			t.Fatal(e)
		}
	}
	return got, cfg, err
}

func lookIn(t *testing.T, v any, path ...string) any {
	t.Helper()
	for _, p := range path {
		m, _ := v.(map[string]any)
		v = m[p]
	}
	return v
}

// An agent of OpenCode works with the models of any source in the register: it gets the
// address of the way through the daemon, no key at all, and all its tools.
func TestOpenCodeWithAnySourceOfModels(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	write(t, filepath.Join(dir, "gateway.yaml"), "version: agenity.org/v1\nkind: provider\nid: house\nname: The house\naccount: house-api\noffers: {openai-chat: \"http://models.example:8080/v1\"}\nmodels: [{id: glm-5, context: 200000, answer: 128000}]\n")
	for _, c := range []struct{ model, key, address string }{
		{"deepseek/deepseek-flash", "value-of-deepseek-api", "https://api.deepseek.com/v1"},
		{"house/glm-5", "value-of-house-api", "http://models.example:8080/v1"},
		{"house/maker/a-model-nobody-listed", "value-of-house-api", "http://models.example:8080/v1"},
	} {
		t.Run(c.model, func(t *testing.T) {
			r, home := sharedHomeRuntime(t)
			t.Setenv("CHEPHERD_REGISTER_DIR", dir)
			v := everyAccount()
			for _, kind := range []string{"deepseek-api", "house-api"} {
				v.creds[kind] = fakeCred{meta: VaultCredMeta{ID: kind, Provider: kind}, value: "value-of-" + kind}
			}
			r.SetVault(v)
			got, cfg, err := startsWith(t, r, home, SpawnSpec{AgentSlug: "opencode", StatSheet: AgentStatSheet{ModelTier: c.model}, Env: []string{"OPENAI_API_KEY=value-of-all", "GITHUB_TOKEN=for-git"}})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(got.Env, "GITHUB_TOKEN=for-git") {
				t.Error("its token for git is gone")
			}
			for _, kv := range got.Env {
				if strings.Contains(kv, "value-of-") {
					t.Errorf("it gets a key: %s", strings.SplitN(kv, "=", 2)[0])
				}
			}
			id, model, _ := strings.Cut(c.model, "/")
			if lookIn(t, cfg, "model") != c.model || lookIn(t, cfg, "small_model") != c.model || lookIn(t, cfg, "provider", id, "options", "baseURL") != "http://127.0.0.1:9090/model/"+id ||
				lookIn(t, cfg, "provider", id, "options", "apiKey") != "{env:CHEPHERD_TOKEN}" || lookIn(t, cfg, "provider", id, "models", model) == nil {
				t.Errorf("its settings: %v", cfg)
			}
			by := Caller{ID: "x", Name: "a1"} // the start above ends before there is a process
			r.mu.Lock()
			r.desired[by.ID] = &desired{id: by.ID, runsOn: c.model, spec: SpawnSpec{Name: "a1", AgentSlug: "opencode"}}
			r.mu.Unlock()
			if call, err := r.ModelFor(by, id); err != nil || call.Address != c.address || call.Key != c.key || call.Model.ID != model {
				t.Errorf("the daemon passes it on to %s for %s: %v", call.Address, call.Model.ID, err)
			}
			if only, _ := lookIn(t, cfg, "enabled_providers").([]any); len(only) != 1 || only[0] != id {
				t.Errorf("it can go to other makers too: %v", only)
			}
			if lookIn(t, cfg, "tools") != nil || lookIn(t, cfg, "agent") != nil {
				t.Errorf("its tools are cut: %v", cfg)
			}
			if b := mustRead(t, filepath.Join(home, ".config", "opencode", "AGENTS.md")); len(b) < 5000 {
				t.Errorf("its briefing has %d bytes", len(b))
			}
		})
	}
}

// A source with a low limit in a minute still gets the small request.
func TestOpenCodeWithALowLimit(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	r.SetVault(everyAccount())
	_, cfg, err := startsWith(t, r, home, SpawnSpec{AgentSlug: "opencode", StatSheet: AgentStatSheet{ModelTier: "cerebras/gpt-oss-120b"}})
	if err != nil {
		t.Fatal(err)
	}
	if lookIn(t, cfg, "tools", "bash") != false || lookIn(t, cfg, "agent", "build", "prompt") == nil {
		t.Errorf("its settings: %v", cfg)
	}
	if n := lookIn(t, cfg, "provider", "cerebras", "models", "gpt-oss-120b", "limit", "output"); n != float64(opencodeMaxOutputTokens) {
		t.Errorf("its longest answer is %v", n)
	}
	if b := mustRead(t, filepath.Join(home, ".config", "opencode", "AGENTS.md")); len(b) > 2000 {
		t.Errorf("its briefing has %d bytes", len(b))
	}
}

// Without a key it does not start, and says which one is missing. With two, the picked one counts.
func TestTheKeyOfAModel(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	pick := SpawnSpec{AgentSlug: "opencode", StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-v4-pro"}}
	if _, _, err := startsWith(t, r, home, pick); !errors.Is(err, ErrNoKey) || !strings.Contains(err.Error(), "DeepSeek") {
		t.Errorf("without a key: %v", err)
	}
	r.SetVault(&fakeVault{creds: map[string]fakeCred{"mine": {meta: VaultCredMeta{ID: "mine", Provider: "deepseek-api"}, value: "k-mine"}, "other": {meta: VaultCredMeta{ID: "other", Provider: "openai-api"}, value: "k-other"}}})
	for _, picked := range []string{"", "mine", "other"} {
		pick.ClaudeTokenID = picked
		s, _ := sourceOf(register.Program{Speaks: []string{register.OpenAIChat}, AnySource: true}, pick.StatSheet.ModelTier)
		if _, _, err := startsWith(t, r, home, pick); err != nil || r.gateKey(s, picked) != "k-mine" {
			t.Errorf("with %q picked: %v", picked, err)
		}
	}
	r.SetVault(nil)
	pick.ClaudeTokenID, pick.Env = "", []string{"DEEPSEEK_API_KEY=k-given"}
	if got, _, err := startsWith(t, r, home, pick); err != nil || !slices.Contains(got.Env, "DEEPSEEK_API_KEY=k-given") {
		t.Errorf("with a key that comes with the start: %v", err)
	}
}

func TestSourceOf(t *testing.T) {
	program := func(id string) register.Program { p, _ := register.Current().Program(id); return p }
	for _, c := range []struct {
		program, choice string
		ok              bool
	}{
		{"opencode", "deepseek/deepseek-flash", true},
		{"opencode", "nobody/x", false},
		{"opencode", "deepseek", false},
		{"opencode", "", false},
		{"opencode", "claude/opus", false}, // a subscription works in Claude Code only
		{"claude-code", "claude-opus-5-6", false},
		{"sovereign-shell", "deepseek/deepseek-flash", false},
	} {
		if _, ok := sourceOf(program(c.program), c.choice); ok != c.ok {
			t.Errorf("%s with %q: %v", c.program, c.choice, ok)
		}
	}
}
