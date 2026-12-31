package mcpserver

import (
	"bufio"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
)

// answers is the status for a list of the tools over one of the ways into the server.
func answers(t *testing.T, method, url, token string) int {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// An agent gets in with its own credential, from its start to its end, and counts
// as itself under the name that it has by then. Whether there is a person's token
// makes no difference to that.
func TestTheToolServerKnowsAnAgentByItsCredential(t *testing.T) {
	for what, persons := range map[string]string{"with a token of the person": "the-token-of-the-person", "in the mode none": ""} {
		t.Run(what, func(t *testing.T) {
			rt := newRuntime(t)
			s := New(rt)
			s.keepAliveInterval = 20 * time.Millisecond
			s.SetAuthToken(persons)
			base := serve(t, s)
			ways := []string{base + "/mcp", base + "/mcp/rpc"}
			check := func(when, token string, want int) {
				t.Helper()
				for _, way := range ways {
					if got := answers(t, http.MethodPost, way, token); got != want {
						t.Errorf("%s: %s answers %d, want %d", when, way, got, want)
					}
				}
			}
			alice, dir := startIn(t, rt, "alice", runtime.RoleWorker)
			check("nothing is shown", "", http.StatusUnauthorized)
			check("something invented is shown", alice+"x", http.StatusUnauthorized)
			check("alice runs", alice, http.StatusOK)
			if persons != "" {
				check("the person", persons, http.StatusOK)
			}
			for header, want := range map[string]int{alice: http.StatusOK, alice + "x": http.StatusUnauthorized} { // of older clients
				req, _ := http.NewRequest(http.MethodPost, base+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
				req.Header.Set("X-Chepherd-Token", header)
				if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != want {
					t.Errorf("X-Chepherd-Token: %v, %v, want %d", resp, err, want)
				}
			}
			for _, way := range []string{"/mcp", "/mcp/ws"} {
				if got := answers(t, http.MethodGet, base+way, ""); got != http.StatusUnauthorized {
					t.Errorf("GET %s answers %d without a credential", way, got)
				}
			}

			// Two that stay open.
			c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(base, "http")+"/mcp/ws", http.Header{"Authorization": {"Bearer " + alice}})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			onOpen := func(tool string, args map[string]any) (toolAnswer, error) {
				if err := c.WriteMessage(websocket.TextMessage, toolFrame(tool, args)); err != nil {
					return toolAnswer{}, err
				}
				_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
				_, b, err := c.ReadMessage()
				if err != nil {
					return toolAnswer{}, err
				}
				return readAnswer(b)
			}
			req, _ := http.NewRequest(http.MethodGet, base+"/mcp", nil)
			req.Header.Set("Authorization", "Bearer "+alice)
			stream, err := http.DefaultClient.Do(req)
			if err != nil || stream.StatusCode != http.StatusOK {
				t.Fatalf("the stream: %v, %v", stream, err)
			}
			defer stream.Body.Close()
			lines := bufio.NewReader(stream.Body)
			for n := 0; n < 3; {
				line, err := lines.ReadString('\n')
				if err != nil {
					t.Fatalf("the stream of an agent that runs ends: %v", err)
				}
				if strings.Contains(line, "keepalive") {
					n++
				}
			}

			// After a rename it counts under the new name, on an open connection too, and
			// may go on saying the old one.
			if err := rt.Rename(runtime.Doer{}, "alice", "carol"); err != nil {
				t.Fatal(err)
			}
			if got, err := onOpen("alert_human", map[string]any{"body": "open"}); err != nil || got.IsError {
				t.Errorf("on the open connection: %+v, %v", got, err)
			}
			for _, says := range []string{"", "alice", "carol", "bob", "bob"} {
				if got, err := overPOST(base+"/mcp", alice, says)("alert_human", map[string]any{"body": "says " + says}); err != nil || got.IsError {
					t.Errorf("says %q: %+v, %v", says, got, err)
				}
			}
			if in := rt.Inbox(); len(in) != 6 {
				t.Errorf("%d messages, want 6", len(in))
			}
			for _, m := range rt.Inbox() {
				if m.From != "carol" {
					t.Errorf("%q is from %q", m.Body, m.From)
				}
			}
			events := 0
			for _, e := range rt.Events(0) {
				if e.Kind == "other_name" {
					events++
					if e.Actor != "carol" || e.Meta["sent"] != "bob" {
						t.Errorf("the event: %+v", e)
					}
				}
			}
			if events != 1 {
				t.Errorf("%d events for the other name, want 1", events)
			}

			// The first message of `agenity mcp` names an agent too; the answer names the right one.
			if err := c.WriteMessage(websocket.TextMessage, []byte(`{"jsonrpc":"2.0","id":1,"method":"$/chepherd/identify","params":{"agent":"bob"}}`)); err != nil {
				t.Fatal(err)
			}
			if _, b, err := c.ReadMessage(); err != nil || !strings.Contains(string(b), `"agent":"carol"`) {
				t.Errorf("the open connection says that it is bob: %s, %v", b, err)
			}

			// A restart: the old one is refused, the new one works.
			if _, err := rt.Restart(runtime.Doer{}, "carol"); err != nil {
				t.Fatal(err)
			}
			second := credentialIn(t, dir)
			check("the credential of the start before", alice, http.StatusUnauthorized)
			check("the one of this start", second, http.StatusOK)
			if got, err := onOpen("alert_human", map[string]any{"body": "after the end"}); !websocket.IsCloseError(err, websocket.ClosePolicyViolation) {
				t.Errorf("the open connection of the start before: %+v, %v", got, err)
			}
			ended := make(chan error, 1)
			go func() { _, err := io.Copy(io.Discard, lines); ended <- err }()
			select {
			case <-ended:
			case <-time.After(10 * time.Second):
				t.Error("the stream of the start before stays open")
			}
			if err := rt.Stop("carol"); err != nil {
				t.Fatal(err)
			}
			check("after the stop", second, http.StatusUnauthorized)
		})
	}
}

// The runner's tool server has no runtime. One token is for all, and without one
// everybody may call.
func TestTheRunnerKeepsItsOneToken(t *testing.T) {
	for _, token := range []string{"", "the-token-of-the-runner"} {
		s := New(nil)
		s.SetAuthToken(token)
		s.SetTaskStore(&fakeTaskStore{tasks: map[string]*persistence.Task{"task-1": seedTask("task-1", "bob", "alice")}})
		base := serve(t, s)
		if got, err := overPOST(base+"/mcp", token, "bob")("get_task", map[string]any{"taskID": "task-1"}); err != nil || got.IsError {
			t.Errorf("token %q: bob cannot read his task: %+v, %v", token, got, err)
		}
		if want := http.StatusUnauthorized; token != "" && answers(t, http.MethodPost, base+"/mcp", "another") != want {
			t.Errorf("the runner takes another token")
		}
	}
}
