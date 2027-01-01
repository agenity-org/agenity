package runtimehttp

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/runtime"
)

// oneKey is a vault with a made-up key for one source of models.
type oneKey struct{}

func (oneKey) ListByProvider(kind string) []runtime.VaultCredMeta {
	if kind != "deepseek-api" {
		return nil
	}
	return []runtime.VaultCredMeta{{ID: "k1", Provider: kind}}
}
func (oneKey) GetValue(string, connectors.To) (string, error) { return "x", nil }
func (oneKey) IsOneOf(_, value string) bool                   { return value == "x" }
func (oneKey) Delete(string) error                            { return nil }

// A person sees what an agent can go on with, chooses, and the list of agents says where it stands. A
// choice that cannot be is refused with the reason, and only a person can choose.
func TestAPersonChoosesWhatAnAgentGoesOnWith(t *testing.T) {
	h := newHousehold(t)
	h.rt.SetVault(oneKey{})
	if _, _, err := h.rt.Spawn(runtime.SpawnSpec{Name: "ada", AgentSlug: "opencode", Team: "crew", Cwd: h.repos + "/a", ByPerson: true, StatSheet: runtime.AgentStatSheet{ModelTier: "deepseek/deepseek-flash"}}); err != nil {
		t.Fatal(err)
	}
	ask := func(method, name string, body any, code int, says ...string) (got struct {
		Now     runtime.AgentOption
		Options []runtime.AgentOption
	}) {
		t.Helper()
		rec := h.ask(h.person.sessionByName, method, "/api/v1/sessions/"+name+"/continue", body)
		for _, say := range says {
			if !strings.Contains(rec.Body.String(), say) {
				t.Errorf("%s %s does not say %q: %s", method, name, say, rec.Body)
			}
		}
		if rec.Code != code || strings.Contains(rec.Body.String(), "runtime.") {
			t.Errorf("%s %s: %d %s", method, name, rec.Code, rec.Body)
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		return got
	}
	all := ask(http.MethodGet, "ada", nil, http.StatusOK, `"now":{"program":"opencode","model":"deepseek/deepseek-flash","name":"DeepSeek V4.1 Flash","runs":"OpenCode","from":"DeepSeek","paid":true,"now":true}`)
	if len(all.Options) < 2 || !all.Options[0].Now || all.Now != all.Options[0] {
		t.Errorf("there is %+v", all)
	}
	ask(http.MethodGet, "nobody", nil, http.StatusNotFound)
	ask(http.MethodGet, runtime.Itself, nil, http.StatusNotFound)
	ask(http.MethodPost, "nobody", map[string]any{"as_role": true}, http.StatusNotFound)
	ask(http.MethodPost, "ada", "x", http.StatusBadRequest)
	ask(http.MethodPost, "ada", map[string]any{"program": "opencode", "model": "deepseek/none"}, http.StatusUnprocessableEntity, "This model is not here any more. Choose another one.")
	ask(http.MethodPost, "ada", map[string]any{"as_role": true}, http.StatusOK)
	if ada := h.agents()["ada"]; ada["continues"] != nil || ada["chosen"] != nil {
		t.Errorf("before a choice: %v", ada)
	}

	// What Agenity types into a shell would be run there.
	if _, _, err := h.rt.Spawn(runtime.SpawnSpec{Name: "shell", AgentSlug: "sovereign-shell", Cwd: h.repos + "/b", ByPerson: true}); err != nil {
		t.Fatal(err)
	}
	if got := ask(http.MethodGet, "shell", nil, http.StatusOK, `"options":[]`); got.Now.Runs != "Raw Shell" {
		t.Errorf("the shell runs on %+v", got.Now)
	}
	ask(http.MethodPost, "shell", map[string]any{"program": "opencode", "model": "deepseek/deepseek-v4-pro"}, http.StatusUnprocessableEntity, "This is a shell and no agent")

	go h.rt.FollowShifts(t.Context())
	ask(http.MethodPost, "ada", map[string]any{"program": "opencode", "model": "deepseek/deepseek-v4-pro"}, http.StatusOK)
	for limit := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		on, _ := h.agents()["ada"]["continues"].(map[string]any)
		if on["with"] == "DeepSeek V4 Pro" && on["step"] == "note" {
			break
		} else if time.Now().After(limit) {
			t.Fatalf("the list says %v", on)
		}
	}
}
