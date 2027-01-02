package mcpserver

import (
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

// Two projects run at the same time, each with a lead and a helper; the helper of the first
// one leads a part in a team of its own.
func twoProjects(t *testing.T) (rt *runtime.Runtime, as map[string]agent, person agent) {
	t.Helper()
	rt = newRuntime(t)
	s := New(rt)
	s.SetAuthToken("the-token-of-the-person")
	base := serve(t, s)
	as = map[string]agent{}
	begin := func(by, name, team string, role runtime.Role) {
		t.Helper()
		dir := t.TempDir()
		spec := runtime.SpawnSpec{Name: name, AgentSlug: "telling", Team: team, Role: role, Cwd: dir}
		var err error
		if by == "" {
			_, _, err = rt.Spawn(spec)
		} else {
			spec.Cwd = ""
			_, info := rt.Get(by)
			_, _, err = rt.SpawnFor(runtime.Caller{ID: info.AgentID, Name: by}, spec)
			if _, info := rt.Get(name); err == nil {
				dir = info.Cwd
			}
		}
		if err != nil {
			t.Fatalf("start %s: %v", name, err)
		}
		t.Cleanup(func() { _ = rt.Stop(name) })
		as[name] = overPOST(base+"/mcp", credentialIn(t, dir), "")
	}
	begin("", "shop-lead", "shop", runtime.Role(runtime.RoleMemberOrchestrator))
	begin("shop-lead", "shop-part", "shop-payments", runtime.RoleWorker)
	begin("", "blog-lead", "blog", runtime.Role(runtime.RoleMemberOrchestrator))
	begin("", "blog-writer", "blog", runtime.RoleWorker)
	return rt, as, overPOST(base+"/mcp", "the-token-of-the-person", "")
}

func TestAgentsOfTwoProjectsDoNotMeet(t *testing.T) {
	rt, as, person := twoProjects(t)
	ask := func(call agent, tool string, args map[string]any) toolAnswer {
		t.Helper()
		got, err := call(tool, args)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	behind := func(got toolAnswer) bool {
		return got.IsError && strings.Contains(got.Text, "works on another project")
	}
	calls := []struct {
		tool string
		args map[string]any
	}{
		{"send_to_session", map[string]any{"name": "blog-writer", "body": "hello"}},
		{"read_pane", map[string]any{"name": "blog-writer"}},
		{"peer_status", map[string]any{"name": "blog-writer"}},
		{"get_peer_card", map[string]any{"name": "blog-writer"}},
		{"note", map[string]any{"target": "blog-writer", "body": "x"}},
		{"list_reviews", map[string]any{"target": "blog-writer"}},
		{"list_memberships", map[string]any{"team": "blog"}},
		{"list_peers", map[string]any{"team": "blog"}},
		{"read_canon", map[string]any{"team": "blog"}},
		{"stop_session", map[string]any{"name": "blog-writer"}},
		{"pause", map[string]any{"name": "blog-writer"}},
		{"assign", map[string]any{"name": "blog-writer", "team": "shop", "role": "worker"}},
		{"join_team", map[string]any{"agent": "blog-writer", "team": "shop", "role": "worker"}},
		{"leave_team", map[string]any{"agent": "blog-writer", "team": "blog"}},
		{"spawn", map[string]any{"name": "spy", "agent": "telling", "team": "blog"}},
	}
	for _, c := range calls {
		if got := ask(as["shop-lead"], c.tool, c.args); !behind(got) {
			t.Errorf("a lead uses %s on another project: %s", c.tool, got.Text)
		}
	}
	// The names hold for all projects. A lead that wants one that is taken hears which one is free, and has
	// nobody to ask.
	for _, tool := range []string{"spawn", "spawn_worker"} {
		got := ask(as["shop-lead"], tool, map[string]any{"name": "blog-writer", "agent": "telling"})
		got.Text = strings.ReplaceAll(got.Text, "\\", "")
		if !got.IsError || !strings.Contains(got.Text, `the name "blog-writer" is taken`) || !strings.Contains(got.Text, `such as "blog-writer-2"`) || strings.Contains(got.Text, "pass") || behind(got) {
			t.Errorf("%s with a name of another project: %s", tool, got.Text)
		}
	}
	for _, name := range []string{"shop-lead", "shop-part"} {
		got := ask(as[name], "list", map[string]any{})
		if strings.Contains(got.Text, "blog") || !strings.Contains(got.Text, "shop-lead") || !strings.Contains(got.Text, "shop-part") {
			t.Errorf("%s sees: %s", name, got.Text)
		}
		for _, tool := range []string{"list_teams", "list_memberships"} {
			if got := ask(as[name], tool, map[string]any{}); strings.Contains(got.Text, "blog") {
				t.Errorf("%s sees with %s: %s", name, tool, got.Text)
			}
		}
	}
	// inside a project the parts of it reach each other, over the teams too
	for _, c := range [][2]string{{"shop-part", "shop-lead"}, {"shop-lead", "shop-part"}, {"blog-writer", "blog-lead"}} {
		if got := ask(as[c[0]], "peer_status", map[string]any{"name": c[1]}); got.IsError {
			t.Errorf("%s asks for %s: %s", c[0], c[1], got.Text)
		}
	}
	// the person sees all, and can open a channel, which stays
	if got := ask(person, "list", map[string]any{}); !strings.Contains(got.Text, "blog-writer") || !strings.Contains(got.Text, "shop-part") {
		t.Errorf("the person sees: %s", got.Text)
	}
	if got := ask(person, "grant_channel", map[string]any{"from_team": "shop", "to_team": "blog", "scope": "read"}); got.IsError {
		t.Fatal(got.Text)
	}
	if got := ask(as["shop-lead"], "read_pane", map[string]any{"name": "blog-writer"}); behind(got) {
		t.Errorf("a channel to read: %s", got.Text)
	}
	if got := ask(as["shop-lead"], "note", map[string]any{"target": "blog-writer", "body": "x"}); !behind(got) {
		t.Errorf("a channel to read is one to write: %s", got.Text)
	}
	if got := ask(as["blog-writer"], "read_pane", map[string]any{"name": "shop-lead"}); !behind(got) {
		t.Errorf("a channel goes both ways: %s", got.Text)
	}
	if got := ask(person, "grant_channel", map[string]any{"from_team": "shop", "to_team": "blog", "scope": "write"}); got.IsError {
		t.Fatal(got.Text)
	}
	if got := ask(as["shop-lead"], "note", map[string]any{"target": "blog-writer", "body": "x"}); got.IsError {
		t.Errorf("a channel to write: %s", got.Text)
	}
	if got := ask(person, "grant_channel", map[string]any{"from_team": "shop", "to_team": "blog", "scope": "all"}); !got.IsError {
		t.Error("a channel with an unknown scope")
	}
	_ = rt
}

// A tool that names an agent or a team, and goes past the wall, is a hole in it.
func TestTheWallKnowsEveryTool(t *testing.T) {
	free := map[string]string{
		"create_team":    "makes a new one",
		"set_scorecard":  "only for a shepherd, who sees all",
		"record_verdict": "only for a shepherd, who sees all",
		"project_ticket": "of a project with other Agenities, see project.Writer",
		"list":           "leaves out what the caller may not see",
		"grant_channel":  "only for a person",
		"ticket":         "of the caller's own repository",
		"tickets":        "of the caller's own repository",
		"epics":          "of the caller's own repository, and name is that of an epic",
		"merge":          "of the caller's own repository",
		"read_change":    "of the caller's own repository, and only for who was asked",
		"sprint":         "of the caller's own repository",
		"ask":            "it names a project and none of its agents, and what gets there says internal/asks",
		"step":           "of the caller's own repository",
		"search":         "of the caller's own repository, which no argument changes",
		"fetch":          "of the caller's own repository, which no argument changes",
		"related":        "of the caller's own repository, which no argument changes",
		"record_event":   "in the caller's own name",
		"list_teams":     "leaves out what the caller may not see",
		"propose_plan":   "its own",
		"plan_answered":  "its own",
		"hand_over":      "its own",
		"take_over":      "its own",
		"look_back":      "its own",
		"try":            "its own",
		"alert_human":    "to the person",
		"close_question": "of the caller's own project",
		"remember":       "only what the person has said to the caller",
		"learn":          "of the caller's own repository, which no argument changes",
		"judge_lesson":   "of the caller's own repository, which no argument changes",
		"artifact":       "of the caller's own project, which no argument changes",
		"choices":        "of the installation",
		"get_task":       "to the caller",
		"said":           "to the person",
		"economy":        "leaves out what the caller may not see",
		"graph_explain":  "of the caller's own repository",
		"graph_path":     "of the caller's own repository",
		"projects":       "only for Agenity itself, which stands above the projects",
		"pass_on":        "only for Agenity itself, which stands above the projects",
		"new_project":    "only for Agenity itself, which stands above the projects",
		"connect":        "only for Agenity itself, which stands above the projects",
		"report":         "what came out of its own task",
		"more_tools":     "the wall sees the tool behind it, and the long form of one names nobody",

		"propose_automation": "of the caller's own repository",
		"propose_connector":  "for the installation, and only a person adds it",
		"find_tools":         "of the services that the caller's own project uses",
		"use_tool":           "of the services that the caller's own project uses",
	}
	for tool := range rights {
		if _, is := wall[tool]; is == (free[tool] != "") {
			t.Errorf("%s: say in wall.go what it names, or here why it needs no wall", tool)
		}
	}
	for _, all := range []map[string]string{free} {
		for tool := range all {
			if !slices.Contains(toolsWithRights(), tool) {
				t.Errorf("there is no tool %s", tool)
			}
		}
	}
}

func toolsWithRights() (all []string) {
	for tool := range rights {
		all = append(all, tool)
	}
	return all
}
