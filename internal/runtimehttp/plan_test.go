package runtimehttp

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// An agent with a goal leads. It hears the goal as a message of the person, and what they
// answer to its plan in the conversation is enough.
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
	says := func(body string) {
		t.Helper()
		if rec := h.ask(h.person.teamMessagesHandler, http.MethodPost, "/api/v1/teams/crew/messages", map[string]any{"body": body}); rec.Code != http.StatusCreated {
			t.Fatalf("%q: %d %s", body, rec.Code, rec.Body)
		}
	}
	answered := func(yes bool, said string) (string, bool) {
		t.Helper()
		return h.call("ada", "plan_answered", map[string]any{"yes": yes, "said": said})
	}

	if ada := start("ada", " Make it faster "); ada["role"] != "orchestrator" || ada["plan"].(map[string]any)["goal"] != "Make it faster" {
		t.Errorf("the lead is %v", ada)
	}
	if bob := start("bob", " "); bob["role"] != "worker" || bob["plan"] != nil {
		t.Errorf("an agent without a goal is %v", bob)
	}
	if got := last(); !strings.Contains(got, `@ada Make it faster`) {
		t.Errorf("the lead does not hear its goal: %s", got)
	}
	if got, no := h.call("bob", "propose_plan", map[string]any{"how": "x"}); !no {
		t.Errorf("a worker proposed a plan: %s", got)
	}
	if got, no := answered(true, "yes"); !no {
		t.Errorf("a yes to no plan: %s", got)
	}
	for _, yes := range []bool{false, true} {
		if got, no := h.call("ada", "propose_plan", map[string]any{"how": "I do it alone."}); no {
			t.Fatal(got)
		}
		if plan := h.agents()["ada"]["plan"].(map[string]any); plan["state"] != "waits" || plan["how"] != "I do it alone." {
			t.Errorf("the page sees %v", plan)
		}
		if got, no := answered(true, "yes"); !no || !strings.Contains(got, "written nothing") {
			t.Errorf("the person has said nothing yet: %s", got)
		}
		says("@ada " + map[bool]string{true: "yes, go", false: "take a helper"}[yes])
		if got, no := answered(yes, "their words"); no {
			t.Errorf("the answer %v is refused: %s", yes, got)
		}
		if plan := h.agents()["ada"]["plan"].(map[string]any); (plan["state"] == "approved") != yes {
			t.Errorf("after the answer %v: %v", yes, plan)
		}
	}
	if rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/ada/money", map[string]any{"usd": 7}); rec.Code != http.StatusOK || !strings.Contains(last(), "up to $7.00 in all now") {
		t.Errorf("more money: %d %s", rec.Code, rec.Body)
	}
	if rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/ada/money", map[string]any{"usd": 0}); rec.Code != http.StatusBadRequest {
		t.Errorf("no money: %d %s", rec.Code, rec.Body)
	}
}
