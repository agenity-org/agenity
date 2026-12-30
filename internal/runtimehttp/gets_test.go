package runtimehttp

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// everythingKept is what lies in a folder, and what stands in the tables of the database.
func everythingKept(t *testing.T, dir, db string) map[string]string {
	t.Helper()
	all := map[string]string{}
	if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		text := "a folder"
		if !d.IsDir() {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			text = string(b)
		}
		all[path] = text
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rows := func(from *sql.DB, query string) (out [][]any) {
		found, err := from.Query(query)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = found.Close() }()
		columns, _ := found.Columns()
		for found.Next() {
			row, to := make([]any, len(columns)), make([]any, len(columns))
			for i := range row {
				to[i] = &row[i]
			}
			if err := found.Scan(to...); err != nil {
				t.Fatal(err)
			}
			out = append(out, row)
		}
		return out
	}
	store, err := sql.Open("sqlite", "file:"+db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	for _, table := range rows(store, "SELECT name FROM sqlite_master WHERE type = 'table'") {
		name := fmt.Sprint(table[0])
		for i, row := range rows(store, `SELECT * FROM "`+name+`"`) {
			all[fmt.Sprintf("table %s, row %d", name, i)] = fmt.Sprint(row)
		}
	}
	return all
}

// A GET only shows something. A foreign page can bring a browser to send one, and a
// program that looks for a team that does not exist makes none by that.
func TestAGETChangesNothing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("CHEPHERD_REGISTER_DIR", noVoiceOutside(t))
	state, db := t.TempDir(), filepath.Join(t.TempDir(), "agenity.db")
	store, err := sqlite.NewStore(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	rt, err := runtime.New(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	seedAgent(t, rt, "worker", "crew", "worker")
	s := New(rt)
	s.ChannelStore, s.TaskStore, s.SessionStore = store.Channels(), store.Tasks(), store.Sessions()
	s.AgentCardStore, s.GrantStore, s.AuditEventStore = store.AgentCards(), store.Grants(), store.AuditEvents()
	server := httptest.NewServer(s.Handler())
	t.Cleanup(server.Close)

	// Every route, from the source, so that a new one is looked at too.
	var paths []string
	files, _ := filepath.Glob("*.go")
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`mux\.Handle(?:Func)?\("(/[^"]*)"`).FindAllSubmatch(source, -1) {
			path := string(m[1])
			if path == "/api-v08/" || path == "/api/v1/kanban" || path == "/api/v1/kanban/ticket" { // the same again; it asks a git server
				continue
			}
			paths = append(paths, path)
			if !strings.HasSuffix(path, "/") {
				continue
			}
			for _, name := range []string{"unknown", "worker", "crew"} {
				paths = append(paths, path+name)
				for _, sub := range []string{"messages", "ticket-mentions", "canon", "lead", "stream", "agent-card", "peer-status", "attach", "repos", "refresh"} {
					paths = append(paths, path+name+"/"+sub)
				}
			}
		}
	}
	if len(paths) < 400 || !slices.Contains(paths, "/api/v1/teams/unknown/messages") {
		t.Fatalf("only %d addresses found", len(paths))
	}
	paths = append(paths, "/api/v1/transcript?teams=unknown,crew", "/api/v1/folders/git-info?cwd="+state, "/api/v1/discovery/repos?token-id=unknown")

	// The daemon writes the text of a team by itself, soon after an agent has come. That is no GET.
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, text, err := rt.TeamText("crew"); err == nil && text != "" {
			break
		} else if time.Now().After(end) {
			t.Fatalf("the daemon has not written the text of the team: %v", err)
		}
	}
	// As if nobody had saved anything yet.
	for _, folder := range []string{"teams", "workspaces"} {
		if err := os.RemoveAll(filepath.Join(state, folder)); err != nil {
			t.Fatal(err)
		}
	}
	before := everythingKept(t, state, db)
	for _, path := range paths {
		ctx, enough := context.WithTimeout(t.Context(), 20*time.Second)
		r, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("X-Agenity-Page", "1") // not one of the few
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		if resp.Header.Get("Content-Type") != "text/event-stream" { // that has no end
			_, _ = io.Copy(io.Discard, resp.Body)
		}
		enough()
		_ = resp.Body.Close()
		after := everythingKept(t, state, db)
		for name, text := range after {
			if old, there := before[name]; !there || old != text {
				t.Errorf("GET %s: %s is new or different: %.200q", path, name, text)
			}
		}
		for name := range before {
			if _, there := after[name]; !there {
				t.Errorf("GET %s: %s is gone", path, name)
			}
		}
		before = after
	}
}

// A GET does not make the folders any more, so whoever saves something first does.
func TestTheFirstThingThatIsSavedIsKept(t *testing.T) {
	s, _, state := bareServer(t)
	seedAgent(t, s.rt, "worker", "crew", "worker")
	server := httptest.NewServer(s.Handler())
	t.Cleanup(server.Close)
	for path, body := range map[string]string{"/api/v1/workspaces/mine": `{"name":"first view"}`, "/api/v1/teams/crew/canon": `{"body":"first text"}`} {
		for _, folder := range []string{"teams", "workspaces"} {
			if err := os.RemoveAll(filepath.Join(state, folder)); err != nil {
				t.Fatal(err)
			}
		}
		var got string
		for _, method := range []string{http.MethodPut, http.MethodGet} {
			r, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			resp, err := http.DefaultClient.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			text, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if got = string(text); resp.StatusCode != http.StatusOK {
				t.Errorf("%s %s: %d %s", method, path, resp.StatusCode, got)
			}
		}
		if !strings.Contains(got, "first ") {
			t.Errorf("%s: %s", path, got)
		}
	}
}

// talk is what the page gets for a team.
func talk(t *testing.T, server, team string) (code int, members, bodies []string) {
	t.Helper()
	resp, err := http.Get(server + "/api/v1/teams/" + team + "/messages")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var got struct {
		Channel  struct{ Members []string }
		Messages []struct{ Body string }
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Channel.Members == nil || got.Messages == nil {
		t.Errorf("%s: the page wants lists, also empty ones", team)
	}
	for _, m := range got.Messages {
		bodies = append(bodies, m.Body)
	}
	return resp.StatusCode, got.Channel.Members, bodies
}

func TestAnUnknownTeamHasAnEmptyTalk(t *testing.T) {
	server, _, rt, _ := newTestServerWithRT(t)
	seedAgent(t, rt, "worker", "crew", "worker")
	rt.HumanInbox("runtime", "[failure] for all teams")
	for team, want := range map[string]struct{ members, bodies []string }{
		"unknown": {nil, nil},
		"crew":    {[]string{"operator", "worker"}, []string{"for all teams"}},
	} {
		code, members, bodies := talk(t, server.URL, team)
		if code != http.StatusOK || !slices.Equal(members, want.members) || !slices.Equal(bodies, want.bodies) {
			t.Errorf("%s: %d, members %q, messages %q", team, code, members, bodies)
		}
	}
}

// Agents write to each other while no page is open. When they have ended, what they
// wrote is still shown with their team, and with no other.
func TestTheTalkOfAgentsThatEndedStays(t *testing.T) {
	s, server, _ := agentThatRuns(t, 0, "sleep 60")
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "agenity.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	s.ChannelStore, s.TaskStore = store.Channels(), store.Tasks()
	if _, _, err := s.rt.Spawn(runtime.SpawnSpec{Name: "reader", AgentSlug: "sovereign-shell", Team: "crew", Cwd: t.TempDir(), AgentArgs: []string{"-c", "sleep 60"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.rt.CreateTeam("others", "", runtime.TopologyMesh); err != nil {
		t.Fatal(err)
	}
	deliverer := runtime.NewA2ADeliverer(s.rt)
	deliverer.SetTaskStore(store.Tasks(), "daemon")
	deliverer.OnMessage(RememberMembers(s.rt, store.Channels()))
	if _, err := deliverer.Deliver(t.Context(), a2a.Message{Role: "user", Kind: "message", From: "worker", ContextID: "reader", Parts: []a2a.Part{{Kind: "text", Text: "done"}}}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"worker", "reader"} {
		if err := s.rt.Stop(name); err != nil {
			t.Fatal(err)
		}
	}
	for end := time.Now().Add(20 * time.Second); len(s.rt.TeamMembers("crew")) > 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the agent did not end")
		}
	}
	for team, want := range map[string][]string{"crew": {"done"}, "others": nil} {
		if code, members, bodies := talk(t, server.URL, team); code != http.StatusOK || !slices.Equal(bodies, want) {
			t.Errorf("%s: %d, members %q, messages %q, want %q", team, code, members, bodies, want)
		}
	}
}

// What asks a provider with a stored key is not for everybody without end.
func TestOnlyThePageAsksProvidersWithoutEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) { // it has a clock of its own
		for _, asksNobody := range []bool{true, false} {
			asked := 0
			few := fewFromPrograms(asksNobody)
			routes := []http.HandlerFunc{
				few(func(http.ResponseWriter, *http.Request) { asked++ }),
				few(func(http.ResponseWriter, *http.Request) { asked++ }),
			}
			times := func(n int, header map[string]string) (passed int, last *httptest.ResponseRecorder) {
				asked = 0
				for i := range n {
					r := httptest.NewRequest(http.MethodGet, "/", nil)
					for name, value := range header {
						r.Header.Set(name, value)
					}
					last = httptest.NewRecorder()
					routes[i%2](last, r)
				}
				return asked, last
			}
			want := 10
			if !asksNobody {
				want = 50
			}
			got, last := times(50, nil)
			if got != want {
				t.Errorf("a program, nobody signs in %v: %d of 50 pass", asksNobody, got)
			}
			if asksNobody && (last.Code != http.StatusTooManyRequests || last.Header().Get("Retry-After") != "60" || !strings.Contains(last.Body.String(), "ten times in a minute")) {
				t.Errorf("the answer: %d %v %s", last.Code, last.Header(), last.Body)
			}
			for _, page := range []map[string]string{{"X-Agenity-Page": "1"}, {"Sec-Fetch-Site": "same-origin"}} {
				if got, _ := times(50, page); got != 50 {
					t.Errorf("the page with %v: %d of 50 pass", page, got)
				}
			}
			time.Sleep(59 * time.Second)
			if got, _ := times(50, nil); asksNobody && got != 0 {
				t.Errorf("before the minute is over: %d pass", got)
			}
			time.Sleep(time.Second)
			if got, _ := times(50, nil); got != want {
				t.Errorf("a minute later: %d of 50 pass, want %d", got, want)
			}
		}
	})
}
