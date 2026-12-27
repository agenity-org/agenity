package runtimehttp

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// An agent with a goal leads. It hears the goal and each answer to its plan as a message of
// the person.
func TestALeadHearsItsGoalAndTheAnswerToItsPlan(t *testing.T) {
	h := newHousehold(t)
	store, err := sqlite.NewStore(context.Background(), filepath.Join(h.home, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h.person.ChannelStore = store.Channels()
	last := func() string {
		t.Helper()
		body := h.ask(h.person.teamMessagesHandler, http.MethodGet, "/api/v1/teams/crew/messages", nil).Body.String()
		return body[strings.Index(body, `"messages"`):]
	}
	start := func(name, goal string) map[string]any {
		t.Helper()
		if rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{
			"name": name, "agent": "sovereign-shell", "team": "crew", "cwd": filepath.Join(h.repos, "a"), "goal": goal}); rec.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
		h.container()
		return h.agents()[name]
	}
	answer := func(want int, body map[string]any) string {
		t.Helper()
		if plan, _ := h.agents()["ada"]["plan"].(map[string]any); body["at"] == nil && plan != nil {
			body["at"] = plan["at"] // as the page does
		}
		rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/ada/plan", body)
		if rec.Code != want {
			t.Errorf("the answer %v: %d %s, want %d", body, rec.Code, rec.Body, want)
		}
		return rec.Body.String()
	}

	if ada := start("ada", " Make it faster "); ada["role"] != "orchestrator" || ada["plan"].(map[string]any)["goal"] != "Make it faster" {
		t.Errorf("the lead is %v", ada)
	}
	if bob := start("bob", " "); bob["role"] != "worker" || bob["plan"] != nil {
		t.Errorf("an agent without a goal is %v", bob)
	}
	if got := last(); !strings.Contains(got, `@ada Your goal:\n\nMake it faster`) {
		t.Errorf("the lead does not hear its goal: %s", got)
	}
	if got, no := h.call("bob", "propose_plan", map[string]any{"how": "x"}); !no {
		t.Errorf("a worker proposed a plan: %s", got)
	}
	if got, no := h.call("ada", "spawn", map[string]any{"name": "carl", "agent": "sovereign-shell"}); !no || !strings.Contains(got, "propose_plan") {
		t.Errorf("the lead started somebody without a plan: %s", got)
	}
	answer(http.StatusConflict, map[string]any{"yes": true})
	for _, yes := range []bool{false, true} {
		if got, no := h.call("ada", "propose_plan", map[string]any{"how": "I do it alone."}); no {
			t.Fatal(got)
		}
		if plan := h.agents()["ada"]["plan"].(map[string]any); plan["state"] != "waits" || plan["how"] != "I do it alone." {
			t.Errorf("the page sees %v", plan)
		}
		if !yes {
			answer(http.StatusBadRequest, map[string]any{"yes": false})
			answer(http.StatusConflict, map[string]any{"yes": true, "at": "2026-01-01T00:00:00Z"})
			answer(http.StatusOK, map[string]any{"yes": false, "says": "Take a helper"})
			if got := last(); !strings.Contains(got, `propose it again.\n\nTake a helper`) {
				t.Errorf("the lead does not hear what should be different: %s", got)
			}
		}
	}
	answer(http.StatusOK, map[string]any{"yes": true})
	if got := last(); !strings.Contains(got, "@ada I agree to the plan. Begin.") {
		t.Errorf("the lead does not hear the yes: %s", got)
	}
	answer(http.StatusConflict, map[string]any{"yes": true})
	if rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/ada/money", map[string]any{"usd": 7}); rec.Code != http.StatusOK || !strings.Contains(last(), "up to $7.00 in all now") {
		t.Errorf("more money: %d %s", rec.Code, rec.Body)
	}
	if rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/ada/money", map[string]any{"usd": 0}); rec.Code != http.StatusBadRequest {
		t.Errorf("no money: %d %s", rec.Code, rec.Body)
	}
}
