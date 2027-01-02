package mcpserver

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/runtime"
)

// shownTo is the list that an agent gets, as its program reads it.
func shownTo(t *testing.T, base, credential string) (tools map[string]map[string]any, length int) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, base+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Authorization", "Bearer "+credential)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got struct {
		Result struct{ Tools []map[string]any }
	}
	b, _ := io.ReadAll(resp.Body)
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	tools = map[string]map[string]any{}
	for _, tool := range got.Result.Tools {
		name, _ := toolName(tool["name"].(string))
		if tools[name] != nil {
			t.Errorf("%s is there twice", name)
		}
		tools[name] = tool
	}
	return tools, len([]rune(string(b)))
}

// An agent pays for this list at each step. It is short, a lead has what a lead uses, and whoever needs another tool reads its name there.
func TestWhatAnAgentHasAtHand(t *testing.T) {
	rt := newRuntime(t)
	s := New(rt)
	base := serve(t, s)
	all := s.toolList()
	for role, c := range map[runtime.Role]struct {
		most    int // characters, a token has about four
		has     string
		through string // reads of them at the door
		never   string // and hears nothing of them, because it can never use them
	}{
		runtime.RoleWorker:           {9500, "get_task send_to_session list tickets ticket write_ticket prove try merge search fetch learn", "spawn peer_status artifact step change_checks", "assign propose_plan set_scorecard grant_channel"},
		runtime.Role("orchestrator"): {14800, "get_task send_to_session write_ticket peer_status read_pane choices economy spawn stop_session propose_plan plan_answered epics remember", "sprint step assign create_team project_ticket", "set_scorecard grant_channel"},
		runtime.RoleShepherd:         {13900, "peer_status read_pane set_scorecard record_verdict", "sprint pause", "propose_plan assign grant_channel"},
	} {
		tools, length := shownTo(t, base, start(t, rt, "one "+string(role), role))
		t.Logf("%s: %d tools, %d characters", role, len(tools), length)
		if length > c.most {
			t.Errorf("a %s reads %d characters of tools at each step, and %d are the most: say less, or put a tool behind the door", role, length, c.most)
		}
		door, _ := tools[history.Door]["description"].(string)
		at := func(name string) (hand, named bool) {
			return tools[name] != nil, regexp.MustCompile("(There are|,) " + name + "( \\(|,|\\.)").MatchString(door)
		}
		for _, name := range strings.Fields(c.has) {
			if hand, _ := at(name); !hand {
				t.Errorf("a %s does not have %s at hand", role, name)
			}
		}
		for _, name := range strings.Fields(c.through) {
			if hand, named := at(name); hand || !named {
				t.Errorf("a %s does not read of %s at the door: %s", role, name, door)
			}
		}
		for _, name := range strings.Fields(c.never) {
			if hand, named := at(name); hand || named {
				t.Errorf("a %s reads of %s, and can never use it", role, name)
			}
		}
		_, standing := rt.Get("one " + string(role))
		me, _ := rt.Standing(standing.Name)
		for _, tool := range s.withConnected(slices.Clone(all), who{}) {
			name, _ := toolName(tool["name"].(string))
			if hand, named := at(name); forIt(name, me) && hand == named {
				t.Errorf("a %s has %s at hand: %v, and at the door: %v", role, name, hand, named)
			}
		}
	}
}

// The short forms and the long ones are of the same tools: a field that is gone there cannot stay here, and what a call needs is always shown.
func TestTheShortFormsFitTheTools(t *testing.T) {
	s, _ := newServerWithRuntime(t)
	full := map[string]map[string]any{}
	for _, tool := range s.toolList() {
		name, _ := toolName(tool["name"].(string))
		full[name] = tool["inputSchema"].(map[string]any)
	}
	for _, b := range briefs {
		schema, is := full[b.tool]
		if !is {
			t.Fatalf("there is no tool %s", b.tool)
		}
		fields, _ := schema["properties"].(map[string]any)
		for name := range b.fields {
			if fields[name] == nil {
				t.Errorf("%s has no field %s", b.tool, name)
			}
		}
		needed, _ := schema["required"].([]string)
		for _, name := range needed {
			if _, shown := b.fields[name]; !shown {
				t.Errorf("%s needs %s, and the short form does not say so", b.tool, name)
			}
		}
		if title := b.fields["title"]; b.tool == "write_ticket" && b.fields["proven_when"] != "" && (!strings.Contains(title, "what will be there") || !strings.Contains(title, "proven_when")) {
			t.Errorf("who makes a ticket reads of its title %q", title)
		}
		if about := b.does; b.tool == "use_tool" && !strings.Contains(about, "You get its answer") {
			t.Errorf("who uses a connected tool reads %q", about)
		}
	}
	for _, one := range inAWord {
		if full[one[0]] == nil {
			t.Errorf("the door names %s, and there is none", one[0])
		}
	}
}

// Through the door a tool does the same as without it, for the same agents.
func TestThroughTheDoor(t *testing.T) {
	rt := newRuntime(t)
	s := New(rt)
	base := serve(t, s)
	hand := overPOST(base+"/mcp", start(t, rt, "hand", runtime.RoleWorker), "")
	boss := overPOST(base+"/mcp", start(t, rt, "boss", runtime.Role("orchestrator")), "")
	ask := func(by agent, tool string, args any) toolAnswer {
		t.Helper()
		with := map[string]any{"tool": tool}
		if args != nil {
			with["arguments"] = args
		}
		got, err := by(history.Door, with)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	if got := ask(hand, "agenity.write_ticket", nil); got.IsError || !strings.Contains(got.Text, `"proven_when"`) || !strings.Contains(got.Text, "go_on (a ticket stands still") || !strings.Contains(got.Text, "with arguments") {
		t.Errorf("the long form of a tool: %+v", got)
	}
	if got := ask(hand, "make_coffee", nil); !got.IsError || !strings.Contains(got.Text, "there is no tool make_coffee") || !strings.Contains(got.Text, "spawn_worker") {
		t.Errorf("a tool that there is not: %+v", got)
	}
	if got := ask(hand, "make_coffee", map[string]any{}); !got.IsError || !strings.Contains(got.Text, "unknown tool") {
		t.Errorf("use of a tool that there is not: %+v", got)
	}

	for _, name := range []string{"create_team", "agenity.create_team", "agenity_agenity_create_team", "mcp__agenity__agenity_create_team"} {
		got, direct := ask(hand, name, map[string]any{"name": "x"}), toolAnswer{}
		if direct, _ = hand("create_team", map[string]any{"name": "x"}); !refused(got) || got.Text != direct.Text {
			t.Errorf("%s: a worker hears %+v, and without the door %+v", name, got, direct)
		}
	}
	for _, name := range []string{"grant_channel", "projects", "report"} { // a person's, and those of others
		if got := ask(boss, name, map[string]any{"from_team": "a", "to_team": "b", "scope": "read"}); !got.IsError {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got := ask(boss, "create_team", map[string]any{"name": "first"}); got.IsError {
		t.Errorf("a lead makes a team: %+v", got)
	}
	if got := ask(boss, "create_team", `{"name": "second"}`); got.IsError { // some models write the arguments as a text
		t.Errorf("arguments as a text: %+v", got)
	}
	if got := ask(boss, "list_teams", map[string]any{}); got.IsError || !strings.Contains(got.Text, "first") || !strings.Contains(got.Text, "second") {
		t.Errorf("the teams: %+v", got)
	}

	for params, want := range map[string]string{
		`{"name":"agenity.more_tools","arguments":{"tool":"peer_status","arguments":{"name":"bob"}}}`: "agenity.peer_status (through more_tools)→bob",
		`{"name":"agenity.more_tools","arguments":{"tool":"peer_status"}}`:                            "agenity.more_tools",
		`{"name":"agenity.peer_status","arguments":{"name":"bob"}}`:                                   "agenity.peer_status→bob",
	} {
		if got := toolCallSummary(json.RawMessage(params)); got != want {
			t.Errorf("the log says %q of %s, want %q", got, params, want)
		}
	}
}
