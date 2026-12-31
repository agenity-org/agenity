package mcpserver

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

// A person moves an agent in the dashboard by its memberships, and the agents that it
// starts from then on come into the new team.
func TestAMovedAgentStartsOthersInItsNewTeam(t *testing.T) {
	for name, c := range map[string]struct {
		role   runtime.Role // in the team "default", where it was started
		member bool         // there
		joins  map[string]runtime.MembershipRole
		leaves bool // the team "default"
		want   string
	}{
		"moved":              {"orchestrator", true, map[string]runtime.MembershipRole{"product": "orchestrator"}, true, "product"},
		"moved worker":       {"worker", true, map[string]runtime.MembershipRole{"product": "worker"}, true, "product"},
		"leads elsewhere":    {"worker", true, map[string]runtime.MembershipRole{"a guest": "worker", "product": "tech-lead"}, false, "product"},
		"leads both":         {"orchestrator", true, map[string]runtime.MembershipRole{"a guest": "orchestrator"}, false, "default"},
		"guest elsewhere":    {"orchestrator", true, map[string]runtime.MembershipRole{"a guest": "worker"}, false, "default"},
		"worker and guest":   {"worker", true, map[string]runtime.MembershipRole{"a guest": "tester"}, false, "default"},
		"leads, no member":   {"orchestrator", false, map[string]runtime.MembershipRole{"a guest": "worker"}, false, "default"},
		"shepherd of a team": {"shepherd", false, map[string]runtime.MembershipRole{"product": "shepherd"}, false, "product"},
		"added, no member":   {"worker", false, map[string]runtime.MembershipRole{"a guest": "worker"}, false, "default"},
		"nothing changed":    {"worker", false, nil, false, "default"},
	} {
		t.Run(name, func(t *testing.T) {
			rt := newRuntime(t)
			base, dir := serve(t, New(rt)), t.TempDir()
			if _, _, err := rt.Spawn(runtime.SpawnSpec{Name: "boss", AgentSlug: "telling", Team: "default", Role: c.role, Member: c.member, Cwd: dir}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = rt.Stop("boss") })
			boss := overPOST(base+"/mcp", credentialIn(t, dir), "")
			if c.leaves && !rt.LeaveTeam("boss", "default") {
				t.Fatal("it is still there")
			}
			for team, role := range c.joins {
				if _, err := rt.JoinTeam("boss", team, role, ""); err != nil {
					t.Fatal(err)
				}
			}
			tools := []string{"spawn"}
			if me, _ := rt.Standing("boss"); me.Leads() {
				tools = append(tools, "spawn_worker")
			}
			for _, tool := range tools {
				if got, err := boss(tool, map[string]any{"name": "by-" + tool, "agent": "telling"}); err != nil || got.IsError {
					t.Fatalf("%s: %+v, %v", tool, got, err)
				}
				t.Cleanup(func() { _ = rt.Stop("by-" + tool) })
				if got := roleOf(rt, "by-"+tool); got != c.want+" worker" {
					t.Errorf("%s: the new one is %q, want it in %q", tool, got, c.want)
				}
			}
		})
	}
}

// An agent is the one whose credential came with the call, also when somebody renames it
// before the tool runs, and also when another one has its old name by then.
func TestAnAgentThatIsRenamedWhileItCalls(t *testing.T) {
	rt := newRuntime(t)
	s := New(rt)
	call := httptest.NewRequest("POST", "/mcp", nil)
	call.Header.Set("Authorization", "Bearer "+start(t, rt, "boss", "orchestrator"))
	by, ok := s.caller(call, "boss")
	if !ok {
		t.Fatal("it may not call")
	}
	if err := rt.Rename(runtime.Doer{}, "boss", "chief"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Stop("chief") })
	check := func(tool, name string) {
		t.Helper()
		if resp := s.toolCallDirect(1, tool, []byte(`{"name":"`+name+`","agent":"telling"}`), by); resp.Error != nil {
			t.Errorf("%s: %s", tool, resp.Error.Message)
			return
		}
		t.Cleanup(func() { _ = rt.Stop(name) })
		chief, _ := rt.Standing("chief")
		if new, _ := rt.Standing(name); !chief.Started(new) || new.Team != "boss-team" {
			t.Errorf("%s: chief started it: %v, it is in %q", tool, chief.Started(new), new.Team)
		}
	}
	check("spawn", "one")
	check("spawn_worker", "two")
	if _, _, err := rt.Spawn(runtime.SpawnSpec{Name: "boss", AgentSlug: "telling", Team: "others", Role: "orchestrator", Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Stop("boss") })
	check("spawn", "three")
	check("spawn_worker", "four")
	if err := rt.Stop("chief"); err != nil {
		t.Fatal(err)
	}
	if resp := s.toolCallDirect(1, "spawn", []byte(`{"name":"five","agent":"telling"}`), by); resp.Error == nil || !strings.Contains(resp.Error.Message, "any more") {
		t.Errorf("an agent that is gone starts another one: %+v", resp)
	}
}
