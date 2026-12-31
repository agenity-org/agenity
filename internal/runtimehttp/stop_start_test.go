package runtimehttp

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// A person stops an agent. It stays in the list, everybody is told that it is stopped,
// and it can be started again. Only DELETE takes it out of the list.
func TestAPersonStopsAndStartsAnAgent(t *testing.T) {
	h := newHousehold(t)
	store, err := sqlite.NewStore(context.Background(), filepath.Join(h.home, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h.again(store)
	h.asked("a", "crew", "code-reviewer")
	h.asked("b", "crew", "code-reviewer")
	call := func(method, path string, code int, says ...string) map[string]any {
		t.Helper()
		rec := h.ask(h.person.sessionByName, method, "/api/v1/sessions/"+path, nil)
		for _, say := range says {
			if !strings.Contains(rec.Body.String(), say) {
				t.Errorf("%s %s does not say %q: %s", method, path, say, rec.Body)
			}
		}
		if rec.Code != code || strings.Contains(rec.Body.String(), "runtime.") {
			t.Errorf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		var got map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		return got
	}
	stopped := func(when string, since any) {
		t.Helper()
		a := h.agents()["a"]
		waits, _ := a["coming_back"].(map[string]any)
		if a["live"] != false || waits["state"] != "stopped" || a["team"] != "crew" || a["agent_created_at"] != since {
			t.Errorf("%s: a is %v", when, a)
		}
	}
	was := h.agents()["a"]
	if was["agent_created_at"] == nil {
		t.Fatalf("nobody says when a was created: %v", was)
	}
	call(http.MethodPost, "a/stop", http.StatusOK, `"stopped":true`)
	stopped("after the stop", was["agent_created_at"])
	call(http.MethodPost, "nobody/stop", http.StatusBadRequest)
	call(http.MethodGet, "a", http.StatusGone, `\"a\" is stopped. Start it first`, "coming_back")
	call(http.MethodPost, "a/restart", http.StatusGone, "is stopped")
	if rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": "a", "agent": "sovereign-shell", "cwd": filepath.Join(h.repos, "a")}); rec.Code < 400 || !strings.Contains(rec.Body.String(), "taken by an agent that is stopped") {
		t.Errorf("a new agent with its name: %d %s", rec.Code, rec.Body)
	}

	h.rt.Shutdown(10 * time.Second)
	h.again(store)
	stopped("with the next daemon", was["agent_created_at"])
	now := call(http.MethodPost, "a/start", http.StatusOK)
	if now["agent_id"] != was["agent_id"] || now["agent_created_at"] != was["agent_created_at"] || now["created_at"] == was["created_at"] {
		t.Errorf("a was %v and is %v", was, now)
	}
	if fresh := call(http.MethodPost, "a/start-fresh", http.StatusOK); fresh["agent_id"] != was["agent_id"] || fresh["id"] == now["id"] {
		t.Errorf("a was %v and is %v", now, fresh)
	}
	call(http.MethodPost, "a/stop", http.StatusOK)
	call(http.MethodDelete, "a", http.StatusOK)
	if _, there := h.agents()["a"]; there {
		t.Error("a is still there")
	}
}

// While an agent is stopped or restarted it stays in the list, once and with its name.
func TestTheListWhileAnAgentIsRestarted(t *testing.T) {
	h := newHousehold(t)
	store, err := sqlite.NewStore(context.Background(), filepath.Join(h.home, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h.again(store)
	h.asked("a", "crew", "code-reviewer")
	h.asked("b", "crew", "code-reviewer")
	for _, does := range []string{"restart", "stop", "start", "start-fresh"} {
		done := make(chan int, 1)
		go func() {
			done <- h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/a/"+does, nil).Code
		}()
		for waits := true; waits; {
			select {
			case code := <-done:
				if waits = false; code != http.StatusOK {
					t.Errorf("%s: %d", does, code)
				}
			default:
			}
			if all := h.agents(); len(all) != 2 || all["a"] == nil || all["b"] == nil {
				t.Fatalf("%s: the list is %v", does, slices.Collect(maps.Keys(all)))
			}
		}
	}
}

// A message to an agent that somebody stopped says that, and not that there is none.
func TestAMessageToAStoppedAgent(t *testing.T) {
	h := newTalkers(t)
	h.asked("first", "crew", "code-reviewer")
	h.asked("second", "crew", "code-reviewer")
	if err := h.rt.StopAndKeep(runtime.Doer{Actor: "tester"}, "first"); err != nil {
		t.Fatal(err)
	}
	for body, want := range map[string]struct{ stopped, undelivered []string }{
		"@first are you there?":  {[]string{"first"}, []string{"first"}},
		"@nobody are you there?": {[]string{}, []string{"nobody"}},
		"@second are you there?": {[]string{}, []string{}},
	} {
		rec := h.ask(h.person.teamMessagesHandler, http.MethodPost, "/api/v1/teams/crew/messages", map[string]any{"body": body})
		var got struct{ Stopped, Undelivered []string }
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Stopped == nil || !slices.Equal(got.Stopped, want.stopped) || !slices.Equal(got.Undelivered, want.undelivered) {
			t.Errorf("%s: %+v, want %+v, in %s", body, got, want, rec.Body)
		}
	}
}

// A name that is refused is refused with a sentence for the person who gave it.
func TestANameThatIsRefused(t *testing.T) {
	h := newHousehold(t)
	h.asked("web", "crew", "code-reviewer")
	h.asked("api", "crew", "code-reviewer")
	for name, says := range map[string]string{
		"my agent": `a name cannot have a space in it. Try \"my-agent\"`,
		"web/api":  "name",
		"api":      `the name \"api\" is taken. Choose another one`,
	} {
		renamed := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/web/rename", map[string]any{"new_name": name})
		spawned := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": name, "agent": "sovereign-shell", "cwd": filepath.Join(h.repos, "a")})
		for what, rec := range map[string]struct {
			code int
			body string
		}{"rename": {renamed.Code, renamed.Body.String()}, "new": {spawned.Code, spawned.Body.String()}} {
			if rec.code < 400 || !strings.Contains(rec.body, says) || strings.Contains(rec.body, "runtime.") {
				t.Errorf("%s %q: %d %s", what, name, rec.code, rec.body)
			}
		}
	}
}

// Agents that have a name with a space can still be written to.
func TestMentionsOfOddNames(t *testing.T) {
	agents := []string{"my agent", "my agent 2", "my", "web-1", "Zoë", ""}
	for body, want := range map[string][]string{
		"@my agent, go on":            {"my agent"},
		"@my agent 2: go on":          {"my agent 2"},
		"@my agents are good":         {"my"},
		"@web-1 and @my agent":        {"web-1", "my agent"},
		"@Zoë":                        {"Zoë"},
		"@my agent and @my agent":     {"my agent"},
		"write to me@example.com, ok": {"example"},
		"nobody":                      {},
	} {
		if got := mentionsIn(body, agents); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", body, got, want)
		}
	}
}

// A saved team is started again. One of its agents is only stopped: it goes on, and is
// not refused because its own name is taken.
func TestASavedTeamWithAStoppedMember(t *testing.T) {
	h := newHousehold(t)
	h.asked("a", "crew", "code-reviewer")
	_, was := h.rt.Get("a")
	saved, _ := json.Marshal(map[string]any{"cwd": filepath.Join(h.repos, "a"), "members": []any{map[string]any{"name": "a", "agent": "sovereign-shell", "role": "worker"}}})
	h.write(filepath.Join(h.state, "teams/crew/apply.json"), string(saved))
	if err := h.rt.StopAndKeep(runtime.Doer{Actor: "tester"}, "a"); err != nil {
		t.Fatal(err)
	}
	rec := h.ask(func(w http.ResponseWriter, r *http.Request) { h.person.resurrectTeamHandler(w, r, "crew") }, http.MethodPost, "/", nil)
	var now *runtime.SessionInfo
	if _, now = h.rt.Get("a"); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"err"`) || now == nil || now.AgentID != was.AgentID {
		t.Errorf("%d %s, and a is %+v", rec.Code, rec.Body, now)
	}
}

// Without memory for one more agent a person reads what holds, whether they start a new one or one
// that is stopped, and "anyway" counts only where nobody would be ended for it.
func TestAPersonStartsOneWithoutMemory(t *testing.T) {
	h := newHousehold(t)
	h.asked("a", "crew", "code-reviewer")
	h.asked("b", "crew", "code-reviewer")
	call := func(do http.HandlerFunc, path string, body any, code int, anyway any) {
		t.Helper()
		rec := h.ask(do, http.MethodPost, "/api/v1/sessions"+path, body)
		var got map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if rec.Code != code || got["anyway"] != anyway {
			t.Errorf("%s %v: %d %s", path, body, rec.Code, rec.Body)
		}
		if says, _ := got["error"].(string); code == http.StatusConflict && !strings.HasPrefix(says, "This installation is too small for one more agent, because all its agents share one memory. One agent runs, and 50 MB of memory are left beside what it needs. One more needs 370 MB. Each agent can have a container of its own instead: ") {
			t.Errorf("%s: the person reads %q", path, says)
		}
	}
	one := func(name string, anyway bool) map[string]any {
		return map[string]any{"name": name, "agent": "sovereign-shell", "team": "crew", "cwd": filepath.Join(h.repos, "a"), "anyway": anyway}
	}
	if err := h.rt.StopAndKeep(runtime.Doer{Actor: "operator"}, "b"); err != nil {
		t.Fatal(err)
	}
	h.rt.SetFreeMemoryForTest(550<<20, 0)
	call(h.person.sessionsRoot, "", one("c", false), http.StatusConflict, false)
	call(h.person.sessionsRoot, "", one("c", true), http.StatusConflict, false)
	call(h.person.sessionByName, "/b/start", nil, http.StatusConflict, false)
	call(h.person.sessionByName, "/b/start?anyway=true", nil, http.StatusConflict, false)
	call(h.person.sessionByName, "/b/start-fresh", nil, http.StatusConflict, false)
	if b := h.agents()["b"]; b["coming_back"].(map[string]any)["state"] != "stopped" || h.agents()["c"] != nil {
		t.Errorf("b is %v, c is %v", b, h.agents()["c"])
	}
	h.rt.SetFreeMemoryForTest(550<<20, 2<<30)
	call(h.person.sessionsRoot, "", one("c", false), http.StatusConflict, true)
	call(h.person.sessionByName, "/b/start", nil, http.StatusConflict, true)
	call(h.person.sessionByName, "/b/start?anyway=true", nil, http.StatusOK, nil)
	call(h.person.sessionsRoot, "", one("c", true), http.StatusCreated, nil)
}
