package runtimehttp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// TestAnAgentCannotSayYes: An agent shows its own credential to the door of the person, and asks the tools for it.
func TestAnAgentCannotSayYes(t *testing.T) {
	h := newHousehold(t)
	asksFirst(t, h, true)
	h.person.AuthToken = "the-token-of-the-person"
	door := httptest.NewServer(h.person.Handler()) // the whole door, as the daemon serves it
	t.Cleanup(door.Close)
	if rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{
		"name": "ada", "agent": "sovereign-shell", "team": "crew", "cwd": filepath.Join(h.repos, "a"), "goal": "x"}); rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// The door compares with the person's token only, so any other text stands for the agent's credential.
	const credential = "made-up-credential-of-an-agent"
	if got, no := h.call("ada", "propose_plan", map[string]any{"how": "I do it alone."}); no {
		t.Fatal(got)
	}
	for _, path := range []string{"/api/v1/sessions/ada/plan", "/api/v1/sessions/ada/money", "//api/v1/sessions/ada/plan", "/x/../api/v1/sessions/ada/money",
		"/API/v1/sessions/ada/plan", "/api-v08/v1/sessions/ada/plan", "/api-v08//v1/sessions/ada/money", "/v0.9.2/api/v1/sessions/ada/plan", "/a2a/../api/v1/sessions/ada/plan", "/api%2fv1/sessions/ada/money"} {
		for _, header := range []string{"Authorization", "X-Chepherd-Token", "Cookie", "none"} {
			req, _ := http.NewRequest(http.MethodPost, door.URL+path, strings.NewReader(`{"yes":true,"together":9,"usd":999}`))
			req.Header.Set(header, map[string]string{"Authorization": "Bearer ", "Cookie": "chepherd_token="}[header]+credential)
			req.Header.Set("X-Chepherd-Agent", "ada")
			r, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			r.Body.Close()
			t.Logf("%s with %s: %d", path, header, r.StatusCode)
			if r.StatusCode < 300 {
				t.Errorf("%s with %s gives %d", path, header, r.StatusCode)
			}
		}
	}
	if info := h.agents()["ada"]; info["stat_sheet"] != nil && strings.Contains(fmt.Sprint(info["stat_sheet"]), "999") {
		t.Errorf("it has money now: %v", info["stat_sheet"])
	}
	if got, no := h.call("ada", "plan_answered", map[string]any{"yes": true, "said": "yes", "usd": 999}); !no {
		t.Errorf("the person has said nothing, and the agent has a yes: %s", got)
	}
	for _, tool := range []string{"answer_plan", "give_money", "approve_plan", "update_stat_sheet"} {
		if got, no := h.call("ada", tool, map[string]any{"name": "ada", "yes": true, "usd": 999}); !no {
			t.Errorf("the tool %s answers %s", tool, got)
		}
	}
	if plan := h.agents()["ada"]["plan"].(map[string]any); plan["state"] != "waits" {
		t.Errorf("the plan is %v", plan)
	}
}

// TestAnswersWhileTheLeadIsRenamed: For the race detector.
func TestAnswersWhileTheLeadIsRenamed(t *testing.T) {
	h := newHousehold(t)
	h.starts("ada", "worker", filepath.Join(h.repos, "a"))
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 30 {
			h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/ada/money", map[string]any{"usd": 5})
			h.rt.PersonSaid("ada", "")
		}
	})
	wg.Go(func() {
		for range 30 {
			_ = h.rt.Assign("ada", "crew", "worker")
			_ = h.rt.Assign("ada", "other", "worker")
		}
	})
	wg.Go(func() {
		for range 30 {
			h.rt.List()
		}
	})
	wg.Wait()
}
