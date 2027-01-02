// internal/runtime/opencode_tpm_slim_test.go — regressions for the
// opencode TPM-fit slim (measured live 2026-06-21 against Cerebras + Groq).
//
// opencode's uncapped per-turn request busts the free providers' TPM
// (Cerebras 30k, Groq 12k): ~10.5 kB builtin system prompt + the full
// 27-tool chepherd MCP schema set (surfaced as 37 tools with builtins) +
// the ~10.9 kB AGENTS.md briefing → ~11k+ prompt_tokens for a trivial
// turn. The slim has four levers (tool allow-list, build-prompt override,
// instructions:[], per-model output cap). These tests pin the SHAPE of
// the generated opencode.json so the levers don't silently regress —
// especially the tool allow-list, whose previous incarnation (#743) was a
// bug that disabled ALL chepherd tools.
package runtime

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/register"
)

// The four mesh-essential chepherd tools, in opencode's sanitized
// double-prefixed name form (<server>_<tool> where the tool is already
// "chepherd.<x>" → "agenity_agenity_<x>").
var wantOpencodeAllowed = []string{
	"agenity_agenity_get_task",
	"agenity_agenity_send_to_session",
	"agenity_agenity_alert_human",
	"agenity_agenity_list",
}

func TestOpencodeToolSlim_AllowsExactlyTheMeshTools(t *testing.T) {
	slim := opencodeToolSlim()
	// Wildcard denies all chepherd tools.
	if v, ok := slim["agenity_agenity_*"]; !ok || v != false {
		t.Fatalf("expected agenity_agenity_* => false, got %v (ok=%v)", v, ok)
	}
	// Each mesh tool is explicitly re-enabled.
	for _, name := range wantOpencodeAllowed {
		if v, ok := slim[name]; !ok || v != true {
			t.Errorf("expected %s => true, got %v (ok=%v)", name, v, ok)
		}
	}
	// Builtins denied.
	for _, b := range []string{"bash", "edit", "write", "read", "webfetch"} {
		if v, ok := slim[b]; !ok || v != false {
			t.Errorf("expected builtin %s => false, got %v (ok=%v)", b, v, ok)
		}
	}
}

// The #743 bug: the deny-wildcard must marshal BEFORE the specific
// re-enables so opencode's last-entry-wins (over Object.entries insertion
// order) lets the allows win. Go's json.Marshal sorts map keys
// alphabetically; '*' (0x2A) precedes '_' (0x5F), so
// "agenity_agenity_*" lands before "agenity_agenity_<x>". Pin that.
func TestOpencodeToolSlim_WildcardSortsBeforeAllows(t *testing.T) {
	b, err := json.Marshal(opencodeToolSlim())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	s := string(b)
	wildcardIdx := strings.Index(s, `"agenity_agenity_*"`)
	if wildcardIdx < 0 {
		t.Fatal("deny-wildcard key not found in marshaled JSON")
	}
	for _, name := range wantOpencodeAllowed {
		idx := strings.Index(s, `"`+name+`"`)
		if idx < 0 {
			t.Fatalf("allow key %s not found in marshaled JSON", name)
		}
		if idx < wildcardIdx {
			t.Errorf("allow %s (idx %d) marshaled BEFORE deny-wildcard (idx %d) — "+
				"opencode would deny it; this is the #743 regression", name, idx, wildcardIdx)
		}
	}
}

// The generated opencode.json must carry all four TPM levers in the right
// shape. Exercises writeFlavorMCPConfig end-to-end via a captured marshal.
func TestOpencodeConfig_CarriesAllTPMLevers(t *testing.T) {
	cfg := buildOpencodeConfigForTest(t, "groq/llama-3.3-70b-versatile", "oc-test")

	// (1) tool allow-list present + correct.
	tools, ok := cfg["tools"].(map[string]any)
	if !ok {
		t.Fatal("opencode.json missing top-level tools map")
	}
	if tools["agenity_agenity_get_task"] != true {
		t.Error("tools.agenity_agenity_get_task should be true")
	}
	if tools["agenity_agenity_*"] != false {
		t.Error("tools.agenity_agenity_* should be false")
	}

	// (2) build-agent prompt override present + names the tools + knock.
	agent, ok := cfg["agent"].(map[string]any)
	if !ok {
		t.Fatal("opencode.json missing agent map")
	}
	build, ok := agent["build"].(map[string]any)
	if !ok {
		t.Fatal("opencode.json missing agent.build")
	}
	prompt, _ := build["prompt"].(string)
	for _, want := range []string{"oc-test", "agenity_agenity_get_task", "agenity_agenity_send_to_session", "[agenity-knock"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("agent.build.prompt missing %q", want)
		}
	}

	// (3) instructions:[] (empty array, not absent — so opencode doesn't
	// union stray rules files into the prompt).
	instr, ok := cfg["instructions"].([]string)
	if !ok || len(instr) != 0 {
		t.Errorf("instructions should be empty []string, got %#v", cfg["instructions"])
	}

	// (4) per-model output cap.
	prov, ok := cfg["provider"].(map[string]any)
	if !ok {
		t.Fatal("opencode.json missing provider block")
	}
	source, ok := prov["groq"].(map[string]any)
	if !ok {
		t.Fatal("provider.groq missing")
	}
	models, _ := source["models"].(map[string]any)
	m, _ := models["llama-3.3-70b-versatile"].(map[string]any)
	limit, _ := m["limit"].(map[string]any)
	if limit["output"] != opencodeMaxOutputTokens {
		t.Errorf("provider.groq.models.llama-3.3-70b-versatile.limit.output = %v, want %d",
			limit["output"], opencodeMaxOutputTokens)
	}

	// small_model present (drives the cheap title request).
	if cfg["small_model"] != "groq/llama-3.3-70b-versatile" {
		t.Errorf("small_model = %v, want groq/llama-3.3-70b-versatile", cfg["small_model"])
	}
}

// buildOpencodeConfigForTest is what an agent in OpenCode with this model gets.
func buildOpencodeConfigForTest(t *testing.T, model, name string) map[string]any {
	t.Helper()
	source, ok := sourceOf(programNamed("opencode"), model)
	if !ok {
		t.Fatalf("no source for %s", model)
	}
	return openCodeSettings(name, model, source, "", map[string]any{})
}

// Groq is now the preferred opencode default over Cerebras: the output
// cap made Groq fit 12k, and Groq's non-reasoning model avoids the
// Cerebras reasoning_content replay that breaks the multi-step tool loop.
func TestOpencodeModelFromEnv_PrefersGroqOverCerebras(t *testing.T) {
	if _, here := register.Current().Provider("cerebras"); !here { // scripts/without-providers.sh takes its folder away
		t.Skip("its connector is not here")
	}
	spec := SpawnSpec{AgentSlug: "opencode"}
	spec.Env = []string{"CEREBRAS_API_KEY=x", "GROQ_API_KEY=y"}
	if got := opencodeModelFromEnv(spec, false); got != "groq/llama-3.3-70b-versatile" {
		t.Fatalf("with both keys, default = %q, want groq/llama-3.3-70b-versatile", got)
	}
	// Cerebras-only → cerebras (still the fallback when no Groq key).
	spec.Env = []string{"CEREBRAS_API_KEY=x"}
	if got := opencodeModelFromEnv(spec, false); got != "cerebras/gpt-oss-120b" {
		t.Fatalf("cerebras-only default = %q, want cerebras/gpt-oss-120b", got)
	}
}

func TestCompactFlavorBriefing_IsSmallAndHasPeersAndCanon(t *testing.T) {
	spec := SpawnSpec{Name: "oc-test", AgentSlug: "opencode", Team: "p0", Role: RoleWorker}
	peers := []PeerBrief{{Name: "peer-a", Role: "worker", AgentSlug: "opencode"}}
	canon := "Team charter: ship the mesh."

	compact := renderCompactFlavorBriefing(spec, peers, canon)
	full := renderFlavorBriefing(SpawnSpec{Name: "x", AgentSlug: "gemini-cli", Team: "p0", Role: RoleWorker}, peers, canon, false)

	// Compact must be dramatically smaller than the full briefing.
	if len(compact) >= len(full)/3 {
		t.Errorf("compact briefing (%d B) not much smaller than full (%d B)", len(compact), len(full))
	}
	// But it must still carry the peer roster + canon (the dynamic bits the
	// build-prompt can't).
	if !strings.Contains(compact, "peer-a") {
		t.Error("compact briefing missing peer roster")
	}
	if !strings.Contains(compact, "ship the mesh") {
		t.Error("compact briefing missing team canon")
	}
	// renderFlavorBriefing gives the short one.
	if got := renderFlavorBriefing(spec, peers, canon, true); got != compact {
		t.Error("the short briefing is another one than renderCompactFlavorBriefing")
	}
}
