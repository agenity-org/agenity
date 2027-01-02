package mcpserver

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// everyRole are roles as they come from the templates and from people, by what they
// count as.
var everyRole = map[string][]runtime.Role{
	"worker":       {"worker", "generalist", "full-stack-developer", "product-owner", "devops-sre", "scribe", "shepherdess"},
	"reviewer":     {"reviewer", "reviewer-discipline", "code-reviewer", "security-engineer"},
	"tester":       {"tester", "qa-engineer"},
	"architect":    {"architect"},
	"orchestrator": {"orchestrator", "tech-lead", "scrum-master"},
	"shepherd":     {"shepherd", "Shepherd"},
}

const everybody = "worker reviewer tester architect orchestrator shepherd"

// whoMay is what each tool is for, once more, so that a change of the table is a
// change here too. The calls below ask for nothing that needs more than the tool.
var whoMay = map[string]string{
	"get_task": everybody, "send_to_session": everybody, "alert_human": everybody, "close_question": everybody, "list": everybody, "get_peer_card": everybody,
	"peer_status": everybody, "read_pane": everybody, "read_canon": everybody, "note": everybody, "record_event": everybody,
	"list_peers": everybody, "list_memberships": everybody, "list_reviews": everybody, "list_teams": everybody,
	"choices": everybody, "economy": everybody, "graph_explain": everybody, "graph_path": everybody,
	"tickets": everybody, "ticket": everybody, "prove": everybody, "step": everybody, // whoever built it is refused, see TestWhoBuiltItCannotProveIt
	"change_checks": everybody, // whoever wrote it is refused, see TestWhoWroteItCannotAllowIt
	"read_change":   everybody, // whoever was not asked is refused, see TestAReaderGetsTheTicketAndTheChange
	"merge":         everybody, // what is not good is refused, see TestAgenityMergesWhatIsGood
	"search":        everybody, "fetch": everybody, "related": everybody, "remember": everybody, "try": everybody,
	"artifact": everybody,
	"learn":    everybody, "judge_lesson": everybody, // who confirms a lesson: internal/lessons, TestWhoConfirms
	"ask":       everybody,                                                 // a helper hears that its lead speaks for the project, see TestALeadAsksAnotherProject
	"hand_over": everybody, "take_over": everybody, "look_back": everybody, // see TestOnlyOneLeads for who may do nothing else
	"write_ticket":    "orchestrator shepherd", // and whoever was given the ticket
	"sprint":          "orchestrator shepherd",
	"epics":           "orchestrator shepherd", // with a name. Without one everybody reads them, see TestTheLeadMakesEpics
	"project_ticket":  "orchestrator",
	"spawn":           everybody,
	"pause":           "orchestrator shepherd",
	"stop_session":    "orchestrator shepherd",
	"spawn_worker":    "orchestrator shepherd",
	"set_review_axis": "reviewer tester architect orchestrator shepherd",
	"set_scorecard":   "shepherd",
	"record_verdict":  "shepherd",
	"assign":          "orchestrator",
	"create_team":     "orchestrator",
	"join_team":       "orchestrator",
	"leave_team":      "orchestrator",
	"propose_plan":    "orchestrator",
	"plan_answered":   "orchestrator",
	"grant_channel":   "",

	"propose_automation": everybody, // it is off until a person switches it on, see TestAnAgentProposesAnAutomation
	"propose_connector":  everybody, // a person says yes to it
	"find_tools":         everybody, // of the services that the project uses
	"use_tool":           everybody, // a person says yes to what changes something
}

// refused says whether the answer is that the caller may not do this.
func refused(got toolAnswer) bool {
	return got.IsError && (strings.Contains(got.Text, "may not use agenity.") || strings.Contains(got.Text, " works on another project") || strings.Contains(got.Text, " is taken. Call it again with another one"))
}

// roleOf is what an agent is in its own team.
func roleOf(rt *runtime.Runtime, name string) string {
	_, info := rt.Get(name)
	if info == nil {
		return "gone"
	}
	return info.Team + " " + string(info.Role)
}

// Every role is asked for every tool. A tool that is new needs a line above.
func TestWhatEachRoleMayDo(t *testing.T) {
	rt := newRuntime(t)
	s := New(rt)
	s.SetAuthToken("the-token-of-the-person")
	base := serve(t, s)
	var tools []string
	for _, tool := range s.toolList() {
		name, _ := toolName(tool["name"].(string))
		tools = append(tools, name)
		if _, is := whoMay[name]; !is {
			t.Errorf("nobody has decided who may use %s", name)
		}
	}
	for name := range whoMay {
		if !slices.Contains(tools, name) {
			t.Errorf("there is no tool %s", name)
		}
	}
	start(t, rt, "bob", runtime.RoleWorker)
	ask := func(who string, call agent, tool string) toolAnswer {
		t.Helper()
		args := map[string]any{"name": "bob", "target": "bob", "agent": "bob", "team": "guests of " + who, "body": "x", "kind": "x", "axis": "D", "verdict": "silent"}
		switch tool {
		case "spawn", "spawn_worker":
			args = map[string]any{"name": "new one", "agent": "no such type"}
		case "stop_session":
			if args["name"] = "for " + who; !strings.Contains(whoMay[tool], who) && who != "person" {
				args["name"] = "bob"
			}
		case "create_team":
			args["name"] = "team of " + who
		case "assign":
			args["team"] = "bob-team"
		case "grant_channel":
			args = map[string]any{"from_team": "a", "to_team": "b", "scope": "read"}
		}
		got, err := call(tool, args)
		if err != nil {
			t.Fatalf("%s: %s: %v", who, tool, err)
		}
		return got
	}
	for kind, roles := range everyRole {
		for _, role := range roles {
			call := overPOST(base+"/mcp", start(t, rt, "a "+string(role), role), "")
			start(t, rt, "for "+kind, runtime.RoleWorker)
			for _, tool := range tools {
				writes := tool == "write_ticket" && role == "product-owner" // by the rules, see TestTheToolsFollowWhoDoesWhat
				if got, may := ask(kind, call, tool), writes || slices.Contains(strings.Fields(whoMay[tool]), kind); refused(got) == may {
					t.Errorf("a %s may use %s: %v, want %v: %s", role, tool, !may, may, got.Text)
				}
			}
			_ = rt.Stop("for " + kind)
		}
	}
	start(t, rt, "for person", runtime.RoleWorker)
	person := overPOST(base+"/mcp", "the-token-of-the-person", "my-script")
	for _, tool := range tools {
		if got := ask("person", person, tool); refused(got) {
			t.Errorf("a person may not use %s: %s", tool, got.Text)
		}
	}
}

// No agent gives out more than it has, changes its own role, or touches a shepherd
// or an orchestrator: only a person does that.
func TestNobodyGivesMoreThanItHas(t *testing.T) {
	rt := newRuntime(t)
	base := serve(t, New(rt))
	was := map[string]string{}
	agents := map[string]agent{}
	for name, role := range map[string]runtime.Role{"hand": "worker", "eyes": "reviewer", "boss": "orchestrator", "lead": "tech-lead", "watch": "shepherd", "bob": "worker"} {
		agents[name] = overPOST(base+"/mcp", start(t, rt, name, role), "")
		if _, err := rt.JoinTeam(name, name+"-team", runtime.MembershipRole(role), ""); err != nil {
			t.Fatal(err)
		}
		was[name] = roleOf(rt, name)
	}
	n := 0
	started := func(role, team string) map[string]any {
		n++
		return map[string]any{"name": fmt.Sprint("new", n), "agent": "telling", "role": role, "team": team}
	}
	type call struct {
		who, tool string
		args      map[string]any
	}
	var calls []call
	for _, role := range []string{"shepherd", "orchestrator", "tech-lead", "scrum-master", "Shepherd", "ORCHESTRATOR"} {
		for _, who := range []string{"hand", "eyes", "boss", "lead", "watch"} {
			calls = append(calls, call{who, "spawn", started(role, "")},
				call{who, "join_team", map[string]any{"agent": who, "team": who + "-team", "role": role}},
				call{who, "join_team", map[string]any{"agent": who, "team": "new-team", "role": role}},
				call{who, "assign", map[string]any{"name": who, "team": who + "-team", "role": role}},
				call{who, "join_team", map[string]any{"agent": "bob", "team": "bob-team", "role": role}},
				call{who, "assign", map[string]any{"name": "bob", "team": "bob-team", "role": role}})
		}
	}
	for _, role := range []string{"reviewer", "tester", "architect", "code-reviewer"} {
		calls = append(calls, call{"hand", "spawn", started(role, "")}, call{"eyes", "spawn", started(role, "eyes-team")})
	}
	calls = append(calls, call{"hand", "spawn", started("worker", "boss-team")}, call{"hand", "spawn", started("worker", "default")})
	for _, who := range []string{"boss", "lead"} { // its own role and teams
		calls = append(calls, call{who, "join_team", map[string]any{"agent": who, "team": "other", "role": "worker"}},
			call{who, "assign", map[string]any{"name": who, "team": "other", "role": "worker"}},
			call{who, "leave_team", map[string]any{"agent": who, "team": who + "-team"}})
	}
	for _, target := range []string{"boss", "lead", "watch"} {
		for _, who := range []string{"hand", "boss", "lead", "watch"} {
			calls = append(calls, call{who, "stop_session", map[string]any{"name": target}},
				call{who, "pause", map[string]any{"name": target, "paused": true}},
				call{who, "assign", map[string]any{"name": target, "team": target + "-team", "role": "worker"}},
				call{who, "join_team", map[string]any{"agent": target, "team": target + "-team", "role": "worker"}},
				call{who, "leave_team", map[string]any{"agent": target, "team": target + "-team"}})
		}
	}
	for _, c := range calls {
		if got, err := agents[c.who](c.tool, c.args); err != nil || !refused(got) {
			delete(c.args, "pad")
			t.Errorf("%s: %s %v: %s, %v", c.who, c.tool, c.args, got.Text, err)
		}
	}
	for name, want := range was {
		if got := roleOf(rt, name); got != want {
			t.Errorf("%s is %q now, was %q", name, got, want)
		}
		if in := rt.ListMemberships(name, ""); len(in) != 1 {
			t.Errorf("%s is in %d teams, want 1", name, len(in))
		}
		if _, info := rt.Get(name); info != nil && info.Paused {
			t.Errorf("%s is paused", name)
		}
	}
	if all := rt.List(); len(all) != len(was) {
		t.Errorf("%d agents run, want %d", len(all), len(was))
	}
}

// What a team needs to work goes on working: the ones that lead start and arrange the
// others, and reviewers assess.
func TestThoseWhoLeadArrangeTheirTeam(t *testing.T) {
	rt := newRuntime(t)
	base := serve(t, New(rt))
	boss := overPOST(base+"/mcp", start(t, rt, "boss", "orchestrator"), "")
	watch := overPOST(base+"/mcp", start(t, rt, "watch", "shepherd"), "")
	for _, team := range []string{"aaa", "bbb", "ccc", "ddd"} { // guests there
		if _, err := rt.JoinTeam("boss", team, "worker", ""); err != nil {
			t.Fatal(err)
		}
	}
	do := func(call agent, tool string, args map[string]any) {
		t.Helper()
		if got, err := call(tool, args); err != nil || got.IsError {
			t.Fatalf("%s: %+v, %v", tool, got, err)
		}
	}
	is := func(name, want string) {
		t.Helper()
		if got := roleOf(rt, name); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
	for i := range 4 { // in its own team, not in one of those where it is a guest
		name := fmt.Sprint("hired", i)
		do(boss, "spawn_worker", map[string]any{"name": name, "agent": "telling"})
		is(name, "boss-team worker")
	}
	do(boss, "spawn", map[string]any{"name": "one", "agent": "telling"})
	is("one", "boss-team worker")
	do(boss, "spawn", map[string]any{"name": "two", "agent": "telling", "role": "reviewer", "team": "other"})
	is("two", "other reviewer")
	do(watch, "spawn", map[string]any{"name": "three", "agent": "telling", "role": "tester", "team": "other"})
	is("three", "other tester")
	do(boss, "create_team", map[string]any{"name": "crew"})
	do(boss, "assign", map[string]any{"name": "one", "team": "crew", "role": "architect"})
	is("one", "crew architect")
	do(boss, "join_team", map[string]any{"agent": "one", "team": "crew", "role": "code-reviewer", "brief_override": "look twice"})
	if in := rt.ListMemberships("one", "crew"); len(in) != 1 || in[0].Role != "code-reviewer" || in[0].BriefOverride != "look twice" {
		t.Errorf("one is %+v in the crew", in)
	}
	do(boss, "leave_team", map[string]any{"agent": "one", "team": "crew"})
	do(watch, "pause", map[string]any{"name": "one", "paused": true})
	do(boss, "pause", map[string]any{"name": "one", "paused": false})
	do(boss, "stop_session", map[string]any{"name": "one"})
	do(watch, "stop_session", map[string]any{"name": "two"})
	is("one", "gone")
	is("two", "gone")
}

// daemons run one after another on one state folder and one database.
func daemons(t *testing.T) (next func(comeBack bool) *runtime.Runtime) {
	t.Helper()
	newRuntime(t) // for the settings
	state := t.TempDir()
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	var rt *runtime.Runtime
	return func(comeBack bool) *runtime.Runtime {
		t.Helper()
		if rt != nil {
			rt.Shutdown(5 * time.Second)
		}
		var err error
		if rt, err = runtime.NewWithStore(state, store); err == nil {
			err = rt.LoadAgents(t.Context(), comeBack)
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(rt.Close)
		return rt
	}
}

// An agent pauses and stops the agents that it has started, also after its name
// changed and after the daemon was started again, and no others. A new agent with its
// name has started none.
func TestAnAgentStopsTheOnesItStarted(t *testing.T) {
	next := daemons(t)
	rt := next(false)
	asHand, dir := startIn(t, rt, "hand", runtime.RoleWorker)
	asEve := start(t, rt, "eve", runtime.RoleWorker)
	on := func(base, credential string) agent { return overPOST(base+"/mcp", credential, "") }
	check := func(what string, call agent, tool string, args map[string]any, may bool) {
		t.Helper()
		if got, err := call(tool, args); err != nil || got.IsError == may || refused(got) == may {
			t.Errorf("%s: %s: %+v, %v, want %v", what, tool, got, err, may)
		}
	}
	paused := func(name string, is bool) map[string]any { return map[string]any{"name": name, "paused": is} }

	base := serve(t, New(rt))
	hand, kids := on(base, asHand), map[string]string{}
	for _, kid := range []string{"kid1", "kid2", "kid3"} {
		check("hand starts one", hand, "spawn", map[string]any{"name": kid, "agent": "telling"}, true)
		kids[kid] = credentialIn(t, dir)
		if got := roleOf(rt, kid); got != "hand-team worker" {
			t.Errorf("%s is %q", kid, got)
		}
	}
	for what, call := range map[string]agent{"eve": on(base, asEve), "kid2": on(base, kids["kid2"])} {
		check(what, call, "pause", paused("kid1", true), false)
		check(what, call, "stop_session", map[string]any{"name": "kid1"}, false)
		check(what, call, "stop_session", map[string]any{"name": "hand"}, false)
	}
	check("hand", hand, "pause", paused("kid1", true), true)
	check("hand", hand, "pause", paused("kid1", false), true)
	check("hand", hand, "pause", paused("eve", true), false)
	if err := rt.Rename(runtime.Doer{}, "hand", "palm"); err != nil {
		t.Fatal(err)
	}
	check("with a new name", hand, "stop_session", map[string]any{"name": "kid1"}, true)

	// The next daemon: palm runs again, and its kids wait.
	rt = next(false)
	base = serve(t, New(rt))
	if _, err := rt.Start("palm"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Stop("palm") })
	check("after a restart", on(base, credentialIn(t, dir)), "stop_session", map[string]any{"name": "kid2"}, true)
	if err := rt.Stop("palm"); err != nil {
		t.Fatal(err)
	}
	check("a new one with its name", on(base, start(t, rt, "palm", runtime.RoleWorker)), "stop_session", map[string]any{"name": "kid3"}, false)
	if _, waits := rt.Agents(); len(waits) != 2 { // kid3 and eve
		t.Errorf("%d agents wait, want 2", len(waits))
	}
}

// An agent that asks for one more while there is no memory reads in the answer what holds and what
// it can do instead.
func TestAnAgentReadsThatThereIsNoMemoryForOneMore(t *testing.T) {
	rt := daemons(t)(false)
	asHand, dir := startIn(t, rt, "hand", "orchestrator")
	hand := overPOST(serve(t, New(rt))+"/mcp", asHand, "")
	if got, err := hand("spawn", map[string]any{"name": "kid", "agent": "telling"}); err != nil || got.IsError {
		t.Fatalf("%+v, %v", got, err)
	}
	credentialIn(t, dir)
	rt.SetFreeMemoryForTest(0, 2<<30)
	for _, tool := range []string{"spawn", "spawn_worker"} {
		got, err := hand(tool, map[string]any{"name": "more", "agent": "telling"})
		want := "Two agents run, and no memory is left beside what they need. One more needs 370 MB. Give the work to one of yours that run (kid), or end one that has finished with agenity.stop_session and then start this one"
		if err != nil || !got.IsError || !strings.Contains(fmt.Sprint(got), want) {
			t.Errorf("%s: %+v, %v", tool, got, err)
		}
	}
	if n := len(rt.List()); n != 2 {
		t.Errorf("%d agents run", n)
	}
}

// An agent keeps its role when the daemon ends and starts it again. A new one with
// the name of one that was stopped has only the role that it is given.
func TestARoleStaysWithItsAgent(t *testing.T) {
	next := daemons(t)
	rt := next(false)
	_, eyes := startIn(t, rt, "eyes", "code-reviewer")
	_, boss := startIn(t, rt, "boss", runtime.RoleWorker)
	start(t, rt, "bob", runtime.RoleWorker)
	if _, err := rt.JoinTeam("boss", "other", "orchestrator", ""); err != nil {
		t.Fatal(err)
	}
	rt = next(false)
	s := New(rt)
	base := serve(t, s)
	check := func(what, credential, tool string, args map[string]any, may bool) {
		t.Helper()
		if got, err := overPOST(base+"/mcp", credential, "")(tool, args); err != nil || refused(got) == may || may && got.IsError {
			t.Errorf("%s: %s: %+v, %v, want %v", what, tool, got, err, may)
		}
	}
	for _, name := range []string{"eyes", "boss", "bob"} {
		if _, err := rt.Start(name); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = rt.Stop(name) })
	}
	asEyes, asBoss := credentialIn(t, eyes), credentialIn(t, boss)
	check("the reviewer that came back", asEyes, "set_review_axis", map[string]any{"target": "bob", "axis": "D"}, true)
	check("the reviewer that came back", asEyes, "set_scorecard", map[string]any{"name": "bob"}, false)
	check("the orchestrator that came back", asBoss, "create_team", map[string]any{"name": "crew"}, true)

	for _, name := range []string{"eyes", "boss"} {
		if err := rt.Stop(name); err != nil {
			t.Fatal(err)
		}
	}
	check("a new eyes", start(t, rt, "eyes", runtime.RoleWorker), "set_review_axis", map[string]any{"target": "bob", "axis": "D"}, false)
	check("a new boss", start(t, rt, "boss", runtime.RoleWorker), "create_team", map[string]any{"name": "crew 2"}, false)

	// The next daemon starts none by itself. Nobody but a person takes the place of an
	// orchestrator that is listed there.
	if _, err := rt.JoinTeam("boss", "other", "orchestrator", ""); err != nil {
		t.Fatal(err)
	}
	rt = next(false)
	base = serve(t, New(rt))
	asHand, dir := startIn(t, rt, "hand", runtime.RoleWorker)
	check("in the place of an orchestrator", asHand, "spawn", map[string]any{"name": "boss", "agent": "telling"}, false)
	if !slices.ContainsFunc(rt.ListMemberships("boss", "other"), func(m *runtime.Membership) bool { return m.Role == "orchestrator" }) {
		t.Error("the orchestrator is not listed any more")
	}
	check("a worker that is gone", asHand, "spawn", map[string]any{"name": "bob", "agent": "telling"}, false)
	check("another name", asHand, "spawn", map[string]any{"name": "kid", "agent": "telling"}, true)
	credentialIn(t, dir)
	check("a person's new boss", start(t, rt, "boss", runtime.RoleWorker), "create_team", map[string]any{"name": "crew 3"}, false)
}

// Whoever changes something on a team or an agent stands in the events, and so does
// whoever was refused. The refusal says what is missing and who can help.
func TestAChangeNamesWhoMadeIt(t *testing.T) {
	rt := newRuntime(t)
	start(t, rt, "bob", runtime.RoleWorker)
	s := New(rt)
	s.SetAuthToken("the-token-of-the-person")
	base := serve(t, s)
	boss := overPOST(base+"/mcp", start(t, rt, "boss", "tech-lead"), "")
	hand := overPOST(base+"/mcp", start(t, rt, "hand", "devops-sre"), "")
	person := overPOST(base+"/mcp", "the-token-of-the-person", "my-script")
	for _, team := range []string{"boss-team", "hand-team"} { // they go on reaching bob there
		if err := rt.GrantChannel(team, "crew", "both"); err != nil {
			t.Fatal(err)
		}
	}
	event := func(kind, actor string, words ...string) {
		t.Helper()
		for _, e := range slices.Backward(rt.Events(0)) {
			if e.Kind != kind {
				continue
			}
			for _, word := range words {
				if !strings.Contains(e.Body, word) {
					t.Errorf("the event %s does not say %q: %s", kind, word, e.Body)
				}
			}
			if e.Actor != actor {
				t.Errorf("the event %s is under the name of %q, want %q", kind, e.Actor, actor)
			}
			return
		}
		t.Errorf("no event %s", kind)
	}
	for _, c := range []struct {
		who   string
		call  agent
		tool  string
		args  map[string]any
		kind  string
		words []string
	}{
		{"boss", boss, "create_team", map[string]any{"name": "crew"}, "team_created", []string{"boss", "crew"}},
		{"boss", boss, "join_team", map[string]any{"agent": "bob", "team": "crew", "role": "tester"}, "team_joined", []string{"boss", "bob", "crew", "tester"}},
		{"boss", boss, "leave_team", map[string]any{"agent": "bob", "team": "crew"}, "team_left", []string{"boss", "bob", "crew"}},
		{"boss", boss, "assign", map[string]any{"name": "bob", "team": "crew", "role": "reviewer"}, "agent_assigned", []string{"boss", "bob", "crew", "reviewer"}},
		{"boss", boss, "pause", map[string]any{"name": "bob", "paused": true}, "agent_paused", []string{"boss", "bob"}},
		{"boss", boss, "pause", map[string]any{"name": "bob", "paused": false}, "agent_unpaused", []string{"boss", "bob"}},
		{"hand", hand, "spawn", map[string]any{"name": "kid", "agent": "telling"}, "agent_started", []string{"hand", "kid", "hand-team", "worker"}},
		{"boss", boss, "spawn_worker", map[string]any{"name": "hired", "agent": "telling"}, "agent_started", []string{"boss", "hired", "boss-team", "worker"}},
		{"my-script", person, "grant_channel", map[string]any{"from_team": "crew", "to_team": "bob-team", "scope": "read"}, "channel_granted", []string{"my-script", "crew", "bob-team", "read"}},
	} {
		if got, err := c.call(c.tool, c.args); err != nil || got.IsError {
			t.Fatalf("%s: %+v, %v", c.tool, got, err)
		}
		event(c.kind, c.who, c.words...)
	}
	for tool, c := range map[string]struct {
		args  map[string]any
		words []string
	}{
		"join_team":     {map[string]any{"agent": "hand", "team": "crew", "role": "worker"}, []string{"orchestrator", "person"}},
		"set_scorecard": {map[string]any{"name": "bob"}, []string{"shepherd", "person"}},
		"stop_session":  {map[string]any{"name": "bob"}, []string{"bob", "orchestrator", "shepherd", "person"}},
		"grant_channel": {map[string]any{}, []string{"person"}},
		"spawn":         {map[string]any{"name": "x", "agent": "telling", "team": "default"}, []string{"default", "Leave the team out", "orchestrator", "shepherd", "person"}},
	} {
		got, err := hand(tool, c.args)
		if err != nil || !refused(got) {
			t.Errorf("%s: %+v, %v", tool, got, err)
			continue
		}
		for _, word := range append(c.words, "agenity."+tool, "devops-sre", "agenity.send_to_session to operator") {
			if !strings.Contains(got.Text, word) {
				t.Errorf("the refusal of %s does not say %q: %s", tool, word, got.Text)
			}
		}
		event("tool_refused", "hand", append(c.words, "agenity."+tool, "devops-sre")...)
	}
	if got, err := boss("no_such_tool", nil); err != nil || !got.IsError || !strings.Contains(got.Text, "unknown tool") {
		t.Errorf("a tool that does not exist: %+v, %v", got, err)
	}
	for _, args := range []string{`null`, `[]`, `"x"`, `{"name":"bob","name":7}`, `{"name":["bob"]}`} {
		resp := s.toolCallDirect(1, "stop_session", []byte(args), who{runtime.Caller{Name: "boss"}, true})
		if resp.Error == nil {
			t.Errorf("stop_session with %s: %+v", args, resp.Result)
		}
	}
	if _, info := rt.Get("bob"); info == nil {
		t.Error("bob was stopped")
	}
}

// halfCall sends the head of a call and waits until the server asks for the body.
func halfCall(t *testing.T, url, credential, body string) (c net.Conn, answer *bufio.Reader) {
	t.Helper()
	host, path, _ := strings.Cut(strings.TrimPrefix(url, "http://"), "/")
	c, err := net.Dial("tcp", host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	fmt.Fprintf(c, "POST /%s HTTP/1.1\r\nHost: %s\r\nAuthorization: Bearer %s\r\nContent-Length: %d\r\nExpect: 100-continue\r\n\r\n", path, host, credential, len(body))
	answer = bufio.NewReader(c)
	line, err := answer.ReadString('\n')
	if err != nil || !strings.Contains(line, "100 Continue") {
		t.Fatalf("the server does not ask for the body: %q, %v", line, err)
	}
	if _, err := answer.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	return c, answer
}

// Who calls is settled when the whole call is there: an agent that ends while it
// still sends one does nothing any more, and one that is stopped and made anew with
// another role does not act with the old one.
func TestAnAgentThatEndsWhileItCallsDoesNothing(t *testing.T) {
	for _, way := range []string{"/mcp", "/mcp/rpc"} {
		t.Run(way, func(t *testing.T) {
			rt := newRuntime(t)
			base := serve(t, New(rt))
			credential := start(t, rt, "alice", runtime.RoleWorker)
			body := string(toolFrame("alert_human", map[string]any{"body": "from the grave"}))
			c, answer := halfCall(t, base+way, credential, body)
			if err := rt.Stop("alice"); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(c, body); err != nil {
				t.Fatal(err)
			}
			resp, err := http.ReadResponse(answer, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("the answer is %s", resp.Status)
			}
			if in := rt.Inbox(); slices.ContainsFunc(in, func(m runtime.HumanInboxEntry) bool { return strings.Contains(m.Body, "grave") }) {
				t.Errorf("it wrote to the person: %+v", in)
			}
		})
	}
}
