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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Several agents use one server at the same time, and each call carries the
// name of the agent that made it. The server used to keep one "last caller" for
// all of them, so a call that took a while went on under another agent's name.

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
	if err := json.Unmarshal(b, &a); err != nil || len(a.Result.Content) != 1 {
		return toolAnswer{}, fmt.Errorf("not the answer of a tool (%v): %.300s", err, b)
	}
	return toolAnswer{a.Result.Content[0].Text, a.Result.IsError}, nil
}

func overPOST(url, name string) agent {
	return func(tool string, args map[string]any) (toolAnswer, error) {
		req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(toolFrame(tool, args)))
		if err != nil {
			return toolAnswer{}, err
		}
		req.Header.Set("X-Chepherd-Agent", name)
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

func overWS(t *testing.T, url, name string) agent {
	t.Helper()
	c, _, err := websocket.DefaultDialer.Dial(url+"?agent="+name, nil)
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
func overStdio(t *testing.T, url, name string) agent {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestBridgeWritesOneLinePerMessage$")
	cmd.Env = append(os.Environ(), "CHEPHERD_AGENT_NAME="+name, "TEST_BRIDGE_URL="+url)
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

// everyWay connects one agent over each way into the server.
func everyWay(t *testing.T, base string) map[string]agent {
	t.Helper()
	ws := "ws" + strings.TrimPrefix(base, "http") + "/mcp/ws"
	return map[string]agent{
		"by-websocket":  overWS(t, ws, "by-websocket"),
		"by-streamable": overPOST(base+"/mcp", "by-streamable"),
		"by-rpc":        overPOST(base+"/mcp/rpc", "by-rpc"),
		"by-stdio":      overStdio(t, ws, "by-stdio"),
	}
}

// keepCalling lets an agent call a short tool again and again, with a pause in
// between, until the test ends.
func keepCalling(t *testing.T, url, name string, pause time.Duration) {
	t.Helper()
	done := make(chan struct{})
	var wg sync.WaitGroup
	call := overPOST(url, name)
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

// runtimeWith starts one shell per name, each in a team of its own.
func runtimeWith(t *testing.T, roles map[string]runtime.Role) *runtime.Runtime {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	rt, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	for name, role := range roles {
		if _, _, err := rt.Spawn(runtime.SpawnSpec{
			Name: name, AgentSlug: "sovereign-shell", Team: name + "-team", Role: role, Cwd: t.TempDir(),
			AgentArgs: []string{"-c", "cat > /dev/null"},
		}); err != nil {
			t.Fatalf("spawn %s: %v", name, err)
		}
		t.Cleanup(func() { _ = rt.Stop(name) })
	}
	return rt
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
	rt := runtimeWith(t, map[string]runtime.Role{"bob": runtime.RoleWorker})
	tasks := &fakeTaskStore{tasks: map[string]*persistence.Task{}}
	d := runtime.NewA2ADeliverer(rt)
	d.SetTaskStore(tasks, "test")
	s := NewWithDeliverer(rt, d)
	s.SetTaskStore(tasks)
	base := serve(t, s)

	typedTo, _ := rt.Get("bob")
	if _, err := typedTo.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	keepCalling(t, base+"/mcp", "somebody-else", 20*time.Millisecond)
	bob := overPOST(base+"/mcp", "bob")
	var wg sync.WaitGroup
	for name, call := range everyWay(t, base) {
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
	bob := overPOST("http://"+s.ExtraListenerAddrs()[0]+"/mcp", "bob")
	eve := overPOST("http://"+s.httpListener.Addr().String()+"/mcp/rpc", "eve")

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
	rt := runtimeWith(t, map[string]runtime.Role{"bob": runtime.RoleWorker})
	agents := everyWay(t, serve(t, New(rt)))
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
					{"set_review_axis", map[string]any{"target": "bob", "axis": fmt.Sprint(name, i), "note": name}},
					{"alert_human", map[string]any{"body": name}},
					{"send_to_session", map[string]any{"name": "operator", "body": name}},
					// One that names itself keeps the name it gave.
					{"alert_human", map[string]any{"body": "for " + name, "from": "for " + name}},
				} {
					if got, err := call(c.tool, c.args); err != nil || got.IsError {
						t.Errorf("%s: %s: %+v, %v", name, c.tool, got, err)
						return
					}
				}
				// It has no workspace, and the answer says who has none.
				if got, err := call("graph_explain", map[string]any{"node": "x"}); err != nil || !strings.Contains(got.Text, name) {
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
		}
	}
	for _, r := range rt.ListReviews("bob") {
		check("review", r.Reviewer, r.Note)
	}
	for _, m := range rt.Inbox() {
		check("inbox", m.From, m.Body)
	}
	n := rounds * len(agents)
	for what, want := range map[string]int{"verdict": n, "scorecard": n, "review": n, "inbox": 3 * n} {
		if named[what] != want {
			t.Errorf("%d records of kind %s, want %d", named[what], what, want)
		}
	}
}

// An agent has its own role and its own team, not those of the agent that called
// just before.
func TestAnAgentActsWithItsOwnRole(t *testing.T) {
	rt := runtimeWith(t, map[string]runtime.Role{
		"boss": runtime.RoleShepherd, "hand": runtime.RoleWorker, "bob": runtime.RoleWorker,
	})
	base := serve(t, New(rt))
	keepCalling(t, base+"/mcp", "boss", 0)
	keepCalling(t, base+"/mcp/rpc", "boss", 0)
	hand := overPOST(base+"/mcp", "hand")
	for range 100 {
		if got, err := hand("stop_session", map[string]any{"name": "bob"}); err != nil || !strings.Contains(got.Text, "authority denied") {
			t.Fatalf("a worker stops a session: %+v, %v", got, err)
		}
		if got, err := hand("list_peers", map[string]any{}); err != nil || !strings.Contains(got.Text, `"team":"hand-team"`) {
			t.Fatalf("a worker sees another team: %+v, %v", got, err)
		}
	}

	keepCalling(t, base+"/mcp", "hand", 0)
	keepCalling(t, base+"/mcp/rpc", "hand", 0)
	if got, err := overPOST(base+"/mcp", "boss")("stop_session", map[string]any{"name": "bob"}); err != nil || got.IsError {
		t.Fatalf("the shepherd cannot stop a session: %+v, %v", got, err)
	}
	for _, e := range rt.Events(0) {
		if e.Kind == "session_stopped" {
			if e.Actor != "boss" || !strings.Contains(e.Body, `orchestrator "boss"`) {
				t.Errorf("the stop is under the name of %q: %s", e.Actor, e.Body)
			}
			return
		}
	}
	t.Error("no event for the stop")
}

// A new role counts at once. A briefing that is sent with it arrives.
func TestAChangedRole(t *testing.T) {
	rt := runtimeWith(t, map[string]runtime.Role{"boss": "orchestrator", "hand": runtime.RoleWorker})
	base := serve(t, New(rt))
	may := func(name string, want bool) {
		t.Helper()
		got, err := overPOST(base+"/mcp", name)("stop_session", map[string]any{"name": "nobody"})
		if err != nil || strings.Contains(got.Text, "authority denied") == want {
			t.Errorf("%s may stop a session: %v, want %v (%s, %v)", name, !want, want, got.Text, err)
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

	args := map[string]any{"agent": "hand", "team": "hand-team", "role": "tester", "brief_override": "look twice"}
	if got, err := overPOST(base+"/mcp", "hand")("join_team", args); err != nil || got.IsError {
		t.Fatalf("%+v, %v", got, err)
	}
	if m := rt.ListMemberships("hand", "hand-team"); len(m) != 1 || m[0].Role != "tester" || m[0].BriefOverride != "look twice" {
		t.Errorf("hand is %+v", m)
	}
}
