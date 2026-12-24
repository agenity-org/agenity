package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// again is the next daemon of the household. Its agents are shown and not started.
func (h *household) again(store *sqlite.Store) {
	h.t.Helper()
	rt, err := runtime.NewWithStore(h.state, store)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := rt.LoadAgents(context.Background(), false); err != nil {
		h.t.Fatal(err)
	}
	h.rt, h.person = rt, New(rt)
	h.person.SessionStore = store.Sessions()
	h.t.Cleanup(func() {
		for _, info := range rt.List() {
			_ = rt.Stop(info.Name)
		}
		rt.Close()
	})
}

func (h *household) agents() map[string]map[string]any {
	h.t.Helper()
	rec := h.ask(h.person.sessionsRoot, http.MethodGet, "/api/v1/sessions", nil)
	var got struct{ Sessions []map[string]any }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		h.t.Fatalf("%v: %s", err, rec.Body)
	}
	all := map[string]map[string]any{}
	for _, s := range got.Sessions {
		all[s["name"].(string)] = s
	}
	if len(all) != len(got.Sessions) {
		h.t.Errorf("one agent is there twice: %s", rec.Body)
	}
	return all
}

// An agent that should run and does not is in the list, with the reason. A person
// can start or remove it, and is told so where it is needed.
func TestAPersonSeesWhoWaits(t *testing.T) {
	h := newHousehold(t)
	store, err := sqlite.NewStore(context.Background(), filepath.Join(h.home, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h.again(store)
	for _, name := range []string{"a", "b"} {
		if rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": name, "agent": "sovereign-shell", "cwd": filepath.Join(h.repos, "a")}); rec.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	h.rt.Shutdown(10 * time.Second)
	h.again(store)
	for name, s := range h.agents() {
		waits, _ := s["coming_back"].(map[string]any)
		if s["live"] != false || waits["state"] != "off" || s["agent"] != "sovereign-shell" {
			t.Errorf("%s is %v", name, s)
		}
	}
	for _, call := range []string{"", "/restart", "/handoff", "/attach"} {
		method := http.MethodPost
		if call == "" || call == "/attach" {
			method = http.MethodGet
		}
		if rec := h.ask(h.person.sessionByName, method, "/api/v1/sessions/a"+call, nil); rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), "/api/v1/sessions/a/start") || !strings.Contains(rec.Body.String(), "coming_back") {
			t.Errorf("%s %q of one that waits: %d %s", method, call, rec.Code, rec.Body)
		}
	}
	if rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/a/start", nil); rec.Code != http.StatusOK {
		t.Fatalf("start: %d %s", rec.Code, rec.Body)
	}
	// Both are in their team, and a message to the team goes to the one that runs.
	for name, role := range map[string]string{"a": "tester", "b": "orchestrator"} {
		if rec := h.ask(h.person.membershipsHandler, http.MethodPost, "/api/v1/memberships", map[string]any{"agent": name, "team": "crew", "role": role}); rec.Code != http.StatusCreated {
			t.Errorf("%s joins: %d %s", name, rec.Code, rec.Body)
		}
	}
	if lead := h.person.resolveTeamLead("crew"); lead != "a" {
		t.Errorf("the lead is %s", lead)
	}
	if rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/a/start", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("a second start: %d %s", rec.Code, rec.Body)
	}
	if rec := h.ask(h.person.sessionByName, http.MethodDelete, "/api/v1/sessions/b", nil); rec.Code != http.StatusOK {
		t.Errorf("remove: %d %s", rec.Code, rec.Body)
	}
	if all := h.agents(); len(all) != 1 || all["a"]["live"] != true || all["a"]["coming_back"] != nil {
		t.Errorf("afterwards: %v", all)
	}
	if rows, err := store.DesiredAgents().List(context.Background()); err != nil || len(rows) != 1 || rows[0].Name != "a" {
		t.Errorf("%d are wanted, %v", len(rows), err)
	}
	// A stop that cannot be saved is no success.
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if rec := h.ask(h.person.sessionByName, http.MethodDelete, "/api/v1/sessions/a", nil); rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "comes back at the next start") {
			t.Errorf("a stop that is not saved: %d %s", rec.Code, rec.Body)
		}
	}
	if a := h.agents()["a"]; a["live"] != false {
		t.Errorf("a is %v", a)
	}
}

// A handoff as the dashboard asks for it. Nobody tells the daemon which
// conversation the source has.
func TestAHandoffOverTheWebAPI(t *testing.T) {
	h := newHousehold(t)
	h.write(filepath.Join(h.home, ".claude/.credentials.json"), fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"x","refreshToken":"y","expiresAt":%d}}`, time.Now().Add(9*time.Hour).UnixMilli()))
	folder := filepath.Join(h.repos, "a")
	projects := func(agent string) string {
		return filepath.Join(h.state, "agents", agent, "home/.claude/projects", strings.NewReplacer("/", "-", ".", "-", "_", "-").Replace(folder))
	}
	talk := map[string]string{}
	for _, name := range []string{"from", "to"} {
		rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": name, "agent": "claude-code", "cwd": folder})
		var got struct {
			ID string `json:"claude_uuid"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusCreated || got.ID == "" {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
		talk[name] = got.ID
		h.container()
	}
	ask := func() (int, string) {
		rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/from/handoff", map[string]any{"target": "to"})
		return rec.Code, rec.Body.String()
	}
	if code, answer := ask(); code != http.StatusBadRequest || !strings.Contains(answer, "no conversation") {
		t.Errorf("before the first message: %d %s", code, answer)
	}
	h.write(filepath.Join(projects("from"), talk["from"]+".jsonl"), `{"message":{"model":"claude-opus-4-7","usage":{"input_tokens":7}}}`)
	if from := h.agents()["from"]; from["model"] != "claude-opus-4-7" || from["context_tokens"] != 7.0 {
		t.Errorf("the dashboard shows of the conversation: %v %v", from["model"], from["context_tokens"])
	}
	code, answer := ask()
	if code != http.StatusOK {
		t.Fatalf("handoff: %d %s", code, answer)
	}
	if all := h.agents(); len(all) != 1 || all["to"]["claude_uuid"] != talk["from"] || all["to"]["resumed"] != true {
		t.Errorf("afterwards: %v", all)
	}
	if got := h.read(filepath.Join(projects("to"), talk["from"]+".jsonl")); !strings.Contains(got, "claude-opus-4-7") {
		t.Errorf("the target has %q", got)
	}
	args := h.container()
	if i := slices.Index(args, "--resume"); i < 0 || args[i+1] != talk["from"] {
		t.Errorf("the target was started with %q", args)
	}
}

// Whoever starts an agent in a team over the web makes it a member with that, by itself
// or with a template. Nothing else has to happen before Agenity may end.
func TestWhoStartsInATeamIsAMember(t *testing.T) {
	h := newHousehold(t)
	store, err := sqlite.NewStore(context.Background(), filepath.Join(h.home, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h.again(store)
	h.write(filepath.Join(h.state, "catalog", "pair.yaml"), "apiVersion: chepherd/v1\nkind: TeamProfile\nname: pair\ndescription: x\ntopology: mesh\nmembers:\n"+
		"  - name: one\n    agent: sovereign-shell\n    role: orchestrator\n    brief_override: look twice\n  - name: two\n    agent: sovereign-shell\n    role: tester\n")
	cwd := filepath.Join(h.repos, "a")
	ask := func(handler http.HandlerFunc, path string, body map[string]any) {
		t.Helper()
		if rec := h.ask(handler, http.MethodPost, path, body); rec.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	is := func(when string, want ...string) {
		t.Helper()
		roles := map[string]string{}
		for name, s := range h.agents() {
			roles[name] = fmt.Sprint(s["role"])
		}
		var got []string
		for _, m := range h.rt.ListMemberships("", "") {
			got = append(got, strings.TrimSpace(fmt.Sprintf("%s in %s: %s, %s %s", m.AgentName, m.TeamName, m.Role, roles[m.AgentName], m.BriefOverride)))
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
	}
	h.write(filepath.Join(h.state, "catalog", "dear.yaml"), "apiVersion: chepherd/v1\nkind: TeamProfile\nname: dear\nmembers:\n  - name: three\n    agent: sovereign-shell\n    stat_sheet:\n      token_budget_usd: inf\n")
	if rec := h.ask(h.person.templateApply, http.MethodPost, "/api/v1/templates/dear/apply", map[string]any{"team": "dear", "cwd": cwd}); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "is not a number that Agenity can use") {
		t.Errorf("a template with a fault: %d %s", rec.Code, rec.Body)
	}
	if rec := h.ask(h.person.templateApply, http.MethodPost, "/api/v1/templates/none/apply", map[string]any{"cwd": cwd}); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"no such template: none"`) {
		t.Errorf("no template: %d %s", rec.Code, rec.Body)
	}
	ask(h.person.templateApply, "/api/v1/templates/pair/apply", map[string]any{"team": "crew", "cwd": cwd})
	ask(h.person.sessionsRoot, "/api/v1/sessions", map[string]any{"name": "alone", "team": "small", "role": "reviewer", "agent": "sovereign-shell", "cwd": cwd})
	ask(h.person.sessionsRoot, "/api/v1/sessions", map[string]any{"name": "nowhere", "agent": "sovereign-shell", "cwd": cwd})
	want := []string{"alone in small: reviewer, reviewer", "one in crew: orchestrator, orchestrator look twice", "two in crew: tester, tester"}
	is("started", want...)
	h.rt.Shutdown(10 * time.Second)
	h.again(store)
	is("after a restart", want...)
	for _, team := range h.rt.ListTeams() {
		if want := map[string]runtime.Topology{"crew": runtime.TopologyMesh, "small": runtime.TopologyHub}[team.Name]; team.Topology != want {
			t.Errorf("%s is %q", team.Name, team.Topology)
		}
	}
	ask(h.person.membershipsHandler, "/api/v1/memberships", map[string]any{"agent": "two", "team": "crew", "role": "tester", "brief_override": "be quick"})
	want[2] += " be quick"
	is("with a briefing", want...)
}
