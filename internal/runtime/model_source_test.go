package runtime

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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
	if path := variable(got.Env, "OPENCODE_CONFIG"); path != "" {
		if e := json.Unmarshal([]byte(mustRead(t, path)), &cfg); e != nil {
			t.Fatal(e)
		}
	}
	return got, cfg, err
}

func variable(env []string, name string) string {
	for _, kv := range env {
		if v, is := strings.CutPrefix(kv, name+"="); is {
			return v
		}
	}
	return ""
}

// Agents of OpenCode in the home of one person do not get into each other's way: each has its
// own settings, briefing and server, and what the person has there stays as it is.
func TestManyOpenCodeAgentsInOneHome(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	r.SetVault(&fakeVault{creds: map[string]fakeCred{"mine": {meta: VaultCredMeta{ID: "mine", Provider: "deepseek-api"}, value: "k-mine"}}})
	theirs := filepath.Join(home, ".config", "opencode")
	write(t, filepath.Join(theirs, "opencode.json"), `{"theme":"mine"}`)
	write(t, filepath.Join(theirs, "AGENTS.md"), "# Agenity mesh worker — old (team x, role worker)\n")
	files := map[string]string{}
	for name, model := range map[string]string{"ann": "deepseek/deepseek-flash", "bob": "deepseek/deepseek-v4-pro"} {
		var got SpawnRequest
		r.spawner = recorder{&got}
		if _, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "opencode", Team: "x", Cwd: t.TempDir(), StatSheet: AgentStatSheet{ModelTier: model}}); !errors.Is(err, errRecorded) {
			t.Fatal(err)
		}
		if !slices.Contains(got.Argv, "--standalone") {
			t.Errorf("%s shares a server with the others: %v", name, got.Argv)
		}
		files[name] = variable(got.Env, "OPENCODE_CONFIG")
	}
	for name, model := range map[string]string{"ann": "deepseek/deepseek-flash", "bob": "deepseek/deepseek-v4-pro"} {
		var cfg struct {
			Model        string
			Instructions []string
		}
		if err := json.Unmarshal([]byte(mustRead(t, files[name])), &cfg); err != nil || cfg.Model != model || len(cfg.Instructions) != 1 {
			t.Fatalf("%s: %+v, %v", name, cfg, err)
		}
		if b := mustRead(t, cfg.Instructions[0]); !strings.Contains(b, "`"+name+"`") {
			t.Errorf("the briefing of %s is that of somebody else: %.200s", name, b)
		}
	}
	if got := mustRead(t, filepath.Join(theirs, "opencode.json")); got != `{"theme":"mine"}` {
		t.Errorf("the person's settings are now %s", got)
	}
	if _, err := os.Stat(filepath.Join(theirs, "AGENTS.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the briefing of an earlier agent is still there: %v", err)
	}
	if kept, _ := filepath.Glob(filepath.Join(theirs, "AGENTS.md.before-agenity-*")); len(kept) != 1 {
		t.Errorf("it was not kept beside: %v", kept)
	}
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
			if b := mustRead(t, filepath.Join(filepath.Dir(variable(got.Env, "OPENCODE_CONFIG")), "AGENTS.md")); !strings.Contains(string(b), "## How you work together") {
				t.Errorf("its briefing is not the whole one: %.200s", b)
			}
		})
	}
}

// A source with a low limit in a minute still gets the small request.
func TestOpenCodeWithALowLimit(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	r.SetVault(everyAccount())
	got, cfg, err := startsWith(t, r, home, SpawnSpec{AgentSlug: "opencode", StatSheet: AgentStatSheet{ModelTier: "groq/llama-3.3-70b-versatile"}})
	if err != nil {
		t.Fatal(err)
	}
	if lookIn(t, cfg, "tools", "bash") != false || lookIn(t, cfg, "agent", "build", "prompt") == nil {
		t.Errorf("its settings: %v", cfg)
	}
	if n := lookIn(t, cfg, "provider", "groq", "models", "llama-3.3-70b-versatile", "limit", "output"); n != float64(opencodeMaxOutputTokens) {
		t.Errorf("its longest answer is %v", n)
	}
	if b := mustRead(t, filepath.Join(filepath.Dir(variable(got.Env, "OPENCODE_CONFIG")), "AGENTS.md")); len(b) > 2000 {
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
		if _, _, err := startsWith(t, r, home, pick); err != nil || r.gateKey(s, picked, Order{}) != "k-mine" {
			t.Errorf("with %q picked: %v", picked, err)
		}
	}
	r.SetVault(nil)
	pick.ClaudeTokenID, pick.Env = "", []string{"DEEPSEEK_API_KEY=k-given"}
	if got, _, err := startsWith(t, r, home, pick); err != nil || !slices.Contains(got.Env, "DEEPSEEK_API_KEY=k-given") {
		t.Errorf("with a key that comes with the start: %v", err)
	}
}

// The key that the installation brings is an account like any other: agents and the page find it,
// and one that a person stores goes before it.
func TestTheKeyOfTheInstallation(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	bin := t.TempDir()
	write(t, filepath.Join(bin, "opencode"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(bin, "opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	write(t, filepath.Join(dir, "house.yaml"), "version: agenity.org/v1\nkind: provider\nid: house\nname: Our models\naccount: house-api\nkey_file: "+filepath.Join(dir, "key")+
		"\noffers: {openai-chat: \"https://models.example.com/v1\"}\nmodels: [{id: big, leads: true}]\n")
	register.Current()
	time.Sleep(1100 * time.Millisecond) // a change of the register counts after a second
	spec := SpawnSpec{AgentSlug: "opencode", StatSheet: AgentStatSheet{ModelTier: "house/big"}}
	if _, _, err := startsWith(t, r, home, spec); !errors.Is(err, ErrNoKey) {
		t.Errorf("before its key is there: %v", err)
	}
	write(t, filepath.Join(dir, "key"), "k-house\n")
	program, _ := register.Current().Program("opencode")
	s, _ := sourceOf(program, "house/big")
	c := r.Choices(Order{}).ForAgents()
	if len(c.Providers) != 1 || c.Providers[0].ID != "house" || c.Providers[0].Accounts[0].ID != "installation:house-api" || len(c.Programs) != 1 {
		t.Errorf("a lead hears: %+v", c)
	}
	if got := r.firstModel(program, Order{}); got != "house/big" {
		t.Errorf("an agent for which nobody chose a model gets %q", got)
	}
	for _, picked := range []string{"", "installation:house-api"} {
		spec.ClaudeTokenID = picked
		got, _, err := startsWith(t, r, home, spec)
		if err != nil || r.gateKey(s, picked, Order{}) != "k-house" || strings.Contains(strings.Join(got.Env, " "), "k-house") {
			t.Errorf("with %q picked: %v, the agent has %v", picked, err, got.Env)
		}
	}
	r.SetVault(&fakeVault{creds: map[string]fakeCred{"mine": {meta: VaultCredMeta{ID: "mine", Provider: "house-api"}, value: "k-mine"}}})
	for picked, want := range map[string]string{"": "k-mine", "mine": "k-mine", "installation:house-api": "k-house"} {
		if got := r.gateKey(s, picked, Order{}); got != want {
			t.Errorf("with a stored key and %q picked: %q", picked, got)
		}
	}
	if err := os.Remove(filepath.Join(dir, "key")); err != nil {
		t.Fatal(err)
	}
	if got := r.keyFor("house-api", "installation:house-api", Order{}, s.to()); got != "" {
		t.Errorf("its file is gone, and the key is %q", got)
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
