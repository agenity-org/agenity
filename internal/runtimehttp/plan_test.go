package runtimehttp

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// asksFirst is the setting of a person who wants to say yes before bigger work, as the page changes it.
func asksFirst(t *testing.T, h *household, on bool) {
	t.Helper()
	rec := h.ask(h.person.changeSetup, http.MethodPut, "/api/v1/setup", map[string]any{"ask_first": on})
	var is struct {
		AskFirst bool `json:"ask_first"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &is); err != nil || rec.Code != http.StatusOK || is.AskFirst != on {
		t.Fatalf("ask first %v: %d %s", on, rec.Code, rec.Body)
	}
}

// As it is from the beginning, nobody has to say yes to a plan. The lead hears that it goes on, and
// after a no what it has to stop. What it cannot say for itself is that the person has said something.
func TestALeadGoesOnWithItsPlan(t *testing.T) {
	h := newHousehold(t)
	if rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{
		"name": "ada", "agent": "sovereign-shell", "team": "crew", "cwd": filepath.Join(h.repos, "a"), "goal": "Make it faster"}); rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	plan := func() map[string]any { t.Helper(); return h.agents()["ada"]["plan"].(map[string]any) }
	more := map[string]any{"how": "I do it alone.", "state": "none", "heard": "2026-01-01T00:00:00Z", "named": map[string]any{"usd": 999, "known": 999}, "term": 7}
	if got, no := h.call("ada", "propose_plan", more); no || !strings.Contains(got, "go on in the same turn") {
		t.Errorf("the lead hears %s", got)
	}
	if is := plan(); is["state"] != "approved" || is["heard"] != nil || is["named"] != nil || is["term"] != nil {
		t.Errorf("the page sees %v", is)
	}
	if got, no := h.call("ada", "plan_answered", map[string]any{"yes": true, "said": "yes"}); !no || !strings.Contains(got, "holds already") {
		t.Errorf("a yes that nobody has said: %s", got)
	}
	if got, no := h.call("ada", "plan_answered", map[string]any{"yes": false, "said": "Leave that"}); no || !strings.Contains(got, "Nobody new starts now") {
		t.Errorf("a no: %s", got)
	}
	if is := plan(); is["state"] != "stopped" {
		t.Errorf("after the no the page sees %v", is)
	}
	asksFirst(t, h, true)
	if got, no := h.call("ada", "propose_plan", more); no || !strings.Contains(got, "end your turn") {
		t.Errorf("with the setting the lead hears %s", got)
	}
	if got, no := h.call("ada", "plan_answered", map[string]any{"yes": true, "said": "yes"}); !no || !strings.Contains(got, "written nothing") {
		t.Errorf("a yes that only the lead has written: %s", got)
	}
	asksFirst(t, h, false)
}

// An agent with a goal leads. It hears the goal as a message of the person. Where they want to be
// asked first, what they answer to its plan in the conversation is enough.
func TestALeadHearsItsGoalAndTheAnswerToItsPlan(t *testing.T) {
	h := newHousehold(t)
	asksFirst(t, h, true)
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
