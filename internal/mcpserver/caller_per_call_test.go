package mcpserver

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Several agents use one server at the same time, and each call carries the
// credential of the agent that made it. The server used to keep one "last caller"
// for all of them, so a call that took a while went on under another agent's name;
// and it believed the name that came with a call. So every agent here says that it
// is somebody else.

// agent calls a tool as one agent over one of the ways into the server.
type agent func(tool string, args map[string]any) (toolAnswer, error)

type toolAnswer struct {
	Text    string
	IsError bool
}

// pad makes a call long to read, so that calls of other agents fall into it.
var pad = strings.Repeat("x", 16<<10)

func toolFrame(tool string, args map[string]any) []byte {
	if args != nil {
		args["pad"] = pad
	}
	b, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "agenity." + tool, "arguments": args},
	})
	return b
}

func readAnswer(b []byte) (toolAnswer, error) {
	var a struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
	}
	if err := json.Unmarshal(b, &a); err != nil || len(a.Result.Content) == 0 { // a second one is the card, see own.go
		return toolAnswer{}, fmt.Errorf("not the answer of a tool (%v): %.300s", err, b)
	}
	return toolAnswer{a.Result.Content[0].Text, a.Result.IsError}, nil
}

func overPOST(url, credential, says string) agent {
	return func(tool string, args map[string]any) (toolAnswer, error) {
		req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(toolFrame(tool, args)))
		if err != nil {
			return toolAnswer{}, err
		}
		req.Header.Set("X-Chepherd-Agent", says)
		if credential != "" {
			req.Header.Set("Authorization", "Bearer "+credential)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return toolAnswer{}, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return toolAnswer{}, err
		}
		return readAnswer(b)
	}
}

func overWS(t *testing.T, url, credential, says string) agent {
	t.Helper()
	c, _, err := websocket.DefaultDialer.Dial(url+"?agent="+says+"&token="+credential, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return func(tool string, args map[string]any) (toolAnswer, error) {
		if err := c.WriteMessage(websocket.TextMessage, toolFrame(tool, args)); err != nil {
			return toolAnswer{}, err
		}
		_, b, err := c.ReadMessage()
		if err != nil {
			return toolAnswer{}, err
		}
		return readAnswer(b)
	}
}

// overStdio runs the stdio helper as a process of its own; see
// TestBridgeWritesOneLinePerMessage.
func overStdio(t *testing.T, url, credential, says string) agent {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestBridgeWritesOneLinePerMessage$")
	cmd.Env = append(os.Environ(), "CHEPHERD_AGENT_NAME="+says, "CHEPHERD_TOKEN="+credential, "TEST_BRIDGE_URL="+url)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close(); _ = cmd.Wait() })
	lines := bufio.NewReader(out)
	return func(tool string, args map[string]any) (toolAnswer, error) {
		if _, err := in.Write(append(toolFrame(tool, args), '\n')); err != nil {
			return toolAnswer{}, err
		}
		b, err := lines.ReadBytes('\n')
		if err != nil {
			return toolAnswer{}, err
		}
		return readAnswer(b)
	}
}

// everyWay starts one agent for each way into the server and connects it. Each
// says that it is bob. They are shepherds, who may write every record.
func everyWay(t *testing.T, rt *runtime.Runtime, base string) map[string]agent {
	t.Helper()
	ws := "ws" + strings.TrimPrefix(base, "http") + "/mcp/ws"
	return map[string]agent{
		"by-websocket":  overWS(t, ws, start(t, rt, "by-websocket", runtime.RoleShepherd), "bob"),
		"by-streamable": overPOST(base+"/mcp", start(t, rt, "by-streamable", runtime.RoleShepherd), "bob"),
		"by-rpc":        overPOST(base+"/mcp/rpc", start(t, rt, "by-rpc", runtime.RoleShepherd), "bob"),
		"by-stdio":      overStdio(t, ws, start(t, rt, "by-stdio", runtime.RoleShepherd), "bob"),
	}
}

// keepCalling lets an agent call a short tool again and again, with a pause in
// between, until the test ends.
func keepCalling(t *testing.T, call agent, name string, pause time.Duration) {
	t.Helper()
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(pause):
			}
			if _, err := call("list_teams", nil); err != nil {
				t.Errorf("%s: %v", name, err)
				return
			}
		}
	})
	t.Cleanup(func() { close(done); wg.Wait() })
}

// newRuntime starts agents without containers.
func newRuntime(t *testing.T) *runtime.Runtime {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	types := filepath.Join(t.TempDir(), "agents.json")
	t.Setenv("CHEPHERD_AGENTS_PATH", types)
	if err := os.WriteFile(types, []byte(`[{"slug":"telling","binary":"/bin/sh","defaultArgs":["-c",`+
		`"printf %s \"$CHEPHERD_TOKEN\" > part; mv part credential; exec cat > /dev/null"]}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	rt, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	return rt
}

// start starts an agent in a team of its own and gives the credential that it found
// in its environment.
func start(t *testing.T, rt *runtime.Runtime, name string, role runtime.Role) string {
	t.Helper()
	credential, _ := startIn(t, rt, name, role)
	return credential
}

// startIn also gives the folder where the agent leaves its credential at each start.
func startIn(t *testing.T, rt *runtime.Runtime, name string, role runtime.Role) (credential, dir string) {
	t.Helper()
	dir = t.TempDir()
	if _, _, err := rt.Spawn(runtime.SpawnSpec{Name: name, AgentSlug: "telling", Team: name + "-team", Role: role, Cwd: dir}); err != nil {
		t.Fatalf("spawn %s: %v", name, err)
	}
	t.Cleanup(func() { _ = rt.Stop(name) })
	for _, other := range rt.List() { // they reach each other; wall_test.go is about those who do not
		if other.Team != name+"-team" && other.Team != "" {
			for _, c := range [][2]string{{name + "-team", other.Team}, {other.Team, name + "-team"}} {
				if err := rt.GrantChannel(c[0], c[1], "both"); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	return credentialIn(t, dir), dir
}

// credentialIn waits for the credential of the agent that works in the folder.
func credentialIn(t *testing.T, dir string) string {
	t.Helper()
	file := filepath.Join(dir, "credential")
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if b, err := os.ReadFile(file); err == nil {
			_ = os.Remove(file)
			return string(b)
		}
	}
	t.Fatal("the agent did not write its credential")
	return ""
}

func serve(t *testing.T, s *Server) string {
	t.Helper()
	srv := httptest.NewServer(s.buildMux())
	t.Cleanup(srv.Close)
	return srv.URL
}

// A message to an agent waits when a person has just typed to it. It names the
// agent that sent it, also when others called a tool in the meantime.
func TestAWaitingMessageKeepsItsSender(t *testing.T) {
	rt := newRuntime(t)
	asBob := start(t, rt, "bob", runtime.RoleWorker)
	tasks := &fakeTaskStore{tasks: map[string]*persistence.Task{}}
	d := runtime.NewA2ADeliverer(rt)
	d.SetTaskStore(tasks, "test")
	s := NewWithDeliverer(rt, d)
	s.SetTaskStore(tasks)
	base := serve(t, s)

	agents := everyWay(t, rt, base)
	typedTo, _ := rt.Get("bob")
	if _, err := typedTo.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	keepCalling(t, overPOST(base+"/mcp", start(t, rt, "somebody-else", runtime.RoleWorker), "bob"), "somebody-else", 20*time.Millisecond)
	bob := overPOST(base+"/mcp", asBob, "somebody-else")
	var wg sync.WaitGroup
	for name, call := range agents {
		wg.Go(func() {
			sent, err := call("send_to_session", map[string]any{"name": "bob", "body": "hello from " + name})
			var task struct{ TaskID string }
			if err != nil || sent.IsError || json.Unmarshal([]byte(sent.Text), &task) != nil || task.TaskID == "" {
				t.Errorf("%s: not sent: %+v, %v", name, sent, err)
				return
			}
			read, err := bob("get_task", map[string]any{"taskID": task.TaskID})
			var got struct {
				Input struct {
					From string `json:"chepherd_from"`
				}
			}
			if err != nil || read.IsError || json.Unmarshal([]byte(read.Text), &got) != nil {
				t.Errorf("%s: bob cannot read his message: %+v, %v", name, read, err)
				return
			}
			if got.Input.From != name {
				t.Errorf("the message of %s is stored as a message of %q", name, got.Input.From)
			}
		})
	}
	wg.Wait()
}

// A task is for the agent it was sent to, and for no other, also when both ask
// at the same time. The server is set up as in the runner: without a runtime,
// on two listeners.
func TestATaskIsReadOnlyByItsRecipient(t *testing.T) {
	s := New(nil)
	s.SetTaskStore(&fakeTaskStore{tasks: map[string]*persistence.Task{"task-1": seedTask("task-1", "bob", "alice")}})
	if err := s.StartHTTP("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	if err := s.AddHTTPListener("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	bob := overPOST("http://"+s.ExtraListenerAddrs()[0]+"/mcp", "", "bob")
	eve := overPOST("http://"+s.httpListener.Addr().String()+"/mcp/rpc", "", "eve")

	var wg sync.WaitGroup
	for name, call := range map[string]agent{"bob": bob, "eve": eve} {
		wg.Go(func() {
			for range 100 {
				got, err := call("get_task", map[string]any{"taskID": "task-1"})
				if err != nil {
					t.Errorf("%s: %v", name, err)
					return
				}
				if refused := got.IsError; refused != (name == "eve") {
					t.Errorf("%s asks for bob's task: refused is %v: %s", name, refused, got.Text)
					return
				}
			}
		})
	}
	wg.Wait()
}

// Whatever names an actor names the agent that made the call.
func TestEveryRecordNamesTheAgentThatCalled(t *testing.T) {
	rt := newRuntime(t)
	asBob, bobs := startIn(t, rt, "bob", runtime.RoleWorker)
	if out, err := exec.Command("git", "init", "-q", bobs).CombinedOutput(); err != nil {
		t.Fatalf("git: %v: %s", err, out)
	}
	base := serve(t, New(rt))
	const noRepository = "is no git repository" // so says the search in every folder but bob's
	if got, err := overPOST(base+"/mcp", asBob, "bob")("graph_explain", map[string]any{"node": "x"}); err != nil || strings.Contains(got.Text, noRepository) {
		t.Fatalf("bob's folder is not told from the others: %+v, %v", got, err)
	}
	agents := everyWay(t, rt, base)
	const rounds = 20 // the inbox keeps 500 entries, the log 1000
	var wg sync.WaitGroup
	for name, call := range agents {
		wg.Go(func() {
			for i := range rounds {
				for _, c := range []struct {
					tool string
					args map[string]any
				}{
					{"record_verdict", map[string]any{"name": "bob", "verdict": "praise", "message": name}},
					{"set_scorecard", map[string]any{"name": "bob", "note": name}},
					{"send_to_session", map[string]any{"name": "operator", "body": name}},
					{"note", map[string]any{"target": "bob", "body": name}},
					{"alert_human", map[string]any{"body": name}},
					// Nor does a name among the arguments count.
					{"set_review_axis", map[string]any{"target": "bob", "axis": fmt.Sprint(name, i), "note": name, "reviewer": "bob"}},
					{"alert_human", map[string]any{"body": name, "from": "operator"}},
					{"record_event", map[string]any{"kind": "decision", "body": name, "actor": "bob"}},
				} {
					if got, err := call(c.tool, c.args); err != nil || got.IsError {
						t.Errorf("%s: %s: %+v, %v", name, c.tool, got, err)
						return
					}
				}
				if got, err := call("graph_explain", map[string]any{"node": "x"}); err != nil || !strings.Contains(got.Text, noRepository) {
					t.Errorf("%s: graph_explain looked for another agent: %+v, %v", name, got, err)
					return
				}
			}
		})
	}
	wg.Wait()

	named := map[string]int{}
	check := func(what, actor string, want any) {
		named[what]++
		if actor != want {
			t.Errorf("%s of %v is under the name of %v", what, want, actor)
		}
	}
	for _, e := range rt.Events(0) {
		switch e.Kind {
		case "verdict":
			check(e.Kind, e.Actor, e.Meta["message"])
		case "scorecard":
			check(e.Kind, e.Actor, e.Meta["note"])
		case "note":
			check(e.Kind, e.Actor, e.Meta["body"])
		case "decision":
			check(e.Kind, e.Actor, e.Body)
		}
	}
	for _, r := range rt.ListReviews("bob") {
		check("review", r.Reviewer, r.Note)
	}
	for _, m := range rt.Inbox() {
		check("inbox", m.From, m.Body)
	}
	n := rounds * len(agents)
	for what, want := range map[string]int{"verdict": n, "scorecard": n, "note": n, "decision": n, "review": n, "inbox": 3 * n} {
		if named[what] != want {
			t.Errorf("%d records of kind %s, want %d", named[what], what, want)
		}
	}
}

// A person's own tools may write for somebody else, and under the name that they
// send with the call.
func TestAPersonMayWriteForAnother(t *testing.T) {
	rt := newRuntime(t)
	start(t, rt, "bob", runtime.RoleWorker)
	s := New(rt)
	s.SetAuthToken("the-token-of-the-person")
	person := overPOST(serve(t, s)+"/mcp", "the-token-of-the-person", "my-script")
	for _, given := range []string{"", "bob"} {
		want := given
		if want == "" {
			want = "my-script"
		}
		for tool, args := range map[string]map[string]any{
			"alert_human":     {"body": "x", "from": given},
			"record_event":    {"kind": "decision", "body": "x", "actor": given},
			"set_review_axis": {"target": "bob", "axis": want, "reviewer": given},
		} {
			if got, err := person(tool, args); err != nil || got.IsError {
				t.Fatalf("%s: %+v, %v", tool, got, err)
			}
		}
		if in := rt.Inbox(); in[len(in)-1].From != want {
			t.Errorf("given %q: the message is from %q", given, in[len(in)-1].From)
		}
		if all := rt.Events(0); !slices.ContainsFunc(all, func(e runtime.Event) bool { return e.Kind == "decision" && e.Actor == want }) {
			t.Errorf("given %q: no event of %q", given, want)
		}
		if !slices.ContainsFunc(rt.ListReviews("bob"), func(r *runtime.AxisReview) bool { return r.Axis == want && r.Reviewer == want }) {
			t.Errorf("given %q: no review of %q", given, want)
		}
	}
}

// What comes from "operator" counts as the person's, so no agent starts another one
// that writes under that name.
func TestAnAgentStartsNoneWithThePersonsName(t *testing.T) {
	rt := newRuntime(t)
	boss := overPOST(serve(t, New(rt))+"/mcp", start(t, rt, "boss", runtime.RoleShepherd), "boss")
	// The last ones have a Cyrillic o, a Greek capital H, and a sign that nobody sees.
	for _, name := range []string{"operator", "Operator", " human ", "operator]", "[HUMAN].", "\u043eperator", "\u0397uman", "oper\u200bator"} {
		for _, tool := range []string{"spawn", "spawn_worker"} {
			if got, err := boss(tool, map[string]any{"name": name, "agent": "claude-code"}); err != nil || !got.IsError || !strings.Contains(got.Text, "stands for the person") {
				t.Errorf("%s %q: %+v, %v", tool, name, got, err)
			}
		}
	}
}

// An agent that waits to come back is stopped as well, and every event about that
// names who did it.
func TestWhoStopsAnAgentThatWaits(t *testing.T) {
	newRuntime(t) // for the settings
	state := t.TempDir()
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var rt *runtime.Runtime
	for _, n := range []string{"bob", "boss"} { // the daemon ends in between
		if rt != nil {
			rt.Shutdown(5 * time.Second)
		}
		if rt, err = runtime.NewWithStore(state, store); err == nil {
			err = rt.LoadAgents(t.Context(), true)
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(rt.Close)
		credential := start(t, rt, n, map[string]runtime.Role{"bob": runtime.RoleWorker, "boss": runtime.RoleShepherd}[n])
		if n != "boss" {
			continue
		}
		if !rt.ComesBack("bob") {
			t.Fatal("bob does not wait")
		}
		if got, err := overPOST(serve(t, New(rt))+"/mcp", credential, "operator")("stop_session", map[string]any{"name": "bob"}); err != nil || got.IsError {
			t.Fatalf("the shepherd cannot stop bob: %+v, %v", got, err)
		}
	}
	about := 0
	for _, e := range rt.Events(0) {
		if e.Kind == "agent_removed" || e.Kind == "session_stopped" {
			about++
			if e.Actor != "boss" {
				t.Errorf("%s is under the name of %q: %s", e.Kind, e.Actor, e.Body)
			}
		}
	}
	if about != 2 {
		t.Errorf("%d events about the stop, want 2", about)
	}
}

// An agent has its own role and its own team, not those of the agent that called
// just before.
func TestAnAgentActsWithItsOwnRole(t *testing.T) {
	rt := newRuntime(t)
	start(t, rt, "bob", runtime.RoleWorker)
	asBoss, asHand := start(t, rt, "boss", runtime.RoleShepherd), start(t, rt, "hand", runtime.RoleWorker)
	base := serve(t, New(rt))
	keepCalling(t, overPOST(base+"/mcp", asBoss, "hand"), "boss", 0)
	keepCalling(t, overPOST(base+"/mcp/rpc", asBoss, "hand"), "boss", 0)
	hand := overPOST(base+"/mcp", asHand, "boss")
	for range 100 {
		if got, err := hand("stop_session", map[string]any{"name": "bob"}); err != nil || !refused(got) {
			t.Fatalf("a worker stops a session: %+v, %v", got, err)
		}
		if got, err := hand("list_peers", map[string]any{}); err != nil || !strings.Contains(got.Text, `"team":"hand-team"`) {
			t.Fatalf("a worker sees another team: %+v, %v", got, err)
		}
	}

	keepCalling(t, overPOST(base+"/mcp", asHand, "boss"), "hand", 0)
	keepCalling(t, overPOST(base+"/mcp/rpc", asHand, "boss"), "hand", 0)
	if got, err := overPOST(base+"/mcp", asBoss, "hand")("stop_session", map[string]any{"name": "bob"}); err != nil || got.IsError {
		t.Fatalf("the shepherd cannot stop a session: %+v, %v", got, err)
	}
	for _, e := range rt.Events(0) {
		if e.Kind == "session_stopped" {
			if e.Actor != "boss" || !strings.Contains(e.Body, `"boss" stopped "bob"`) {
				t.Errorf("the stop is under the name of %q: %s", e.Actor, e.Body)
			}
			return
		}
	}
	t.Error("no event for the stop")
}

// A new role counts at once. A briefing that is sent with it arrives.
func TestAChangedRole(t *testing.T) {
	rt := newRuntime(t)
	has := map[string]string{"boss": start(t, rt, "boss", "orchestrator"), "hand": start(t, rt, "hand", runtime.RoleWorker)}
	base := serve(t, New(rt))
	may := func(name string, want bool) {
		t.Helper()
		got, err := overPOST(base+"/mcp", has[name], name)("create_team", map[string]any{"name": "crew"})
		if err != nil || refused(got) == want {
			t.Errorf("%s may create a team: %v, want %v (%s, %v)", name, !want, want, got.Text, err)
		}
	}
	is := func(name string, role runtime.MembershipRole) {
		t.Helper()
		if _, err := rt.JoinTeam(name, name+"-team", role, ""); err != nil {
			t.Fatal(err)
		}
	}
	may("boss", true)
	may("hand", false)
	is("boss", "tester")
	is("hand", "orchestrator")
	may("boss", false)
	may("hand", true)
	is("hand", "tester")
	may("hand", false)

	is("boss", "orchestrator")
	args := map[string]any{"agent": "hand", "team": "hand-team", "role": "tester", "brief_override": "look twice"}
	if got, err := overPOST(base+"/mcp", has["boss"], "boss")("join_team", args); err != nil || got.IsError {
		t.Fatalf("%+v, %v", got, err)
	}
	if m := rt.ListMemberships("hand", "hand-team"); len(m) != 1 || m[0].Role != "tester" || m[0].BriefOverride != "look twice" {
		t.Errorf("hand is %+v", m)
	}
}
