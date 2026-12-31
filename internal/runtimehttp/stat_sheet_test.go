package runtimehttp

import (
	"net/http"
	"testing"
)

// What is sent changes, the rest stays, and a limit of money that is taken away is gone.
func TestALimitCanBeTakenAway(t *testing.T) {
	h := newTalkers(t)
	h.adds("ann", "shop")
	for _, step := range []struct {
		sent map[string]any
		usd  float64
	}{
		{map[string]any{"token_budget_usd": 5, "context_budget": 200000, "discipline_weight": 1.5, "velocity_expect": "high"}, 5},
		{map[string]any{"model_tier": "sonnet"}, 5},
		{map[string]any{"token_budget_usd": 0}, 0},
	} {
		if rec := h.ask(h.person.sessionByName, http.MethodPatch, "/api/v1/sessions/ann/stat-sheet", step.sent); rec.Code != http.StatusOK {
			t.Fatalf("%v: %d %s", step.sent, rec.Code, rec.Body)
		}
		_, info := h.rt.Get("ann")
		if is := info.StatSheet; is.TokenBudgetUSD != step.usd || is.ContextBudget != 200000 || is.DisciplineWeight != 1.5 || is.VelocityExpect != "high" {
			t.Errorf("after %v: %+v", step.sent, is)
		}
	}
}
