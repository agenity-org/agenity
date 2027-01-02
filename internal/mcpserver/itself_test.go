package mcpserver

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
)

// notes writes down what Agenity itself asks for.
type notes struct{ asked chan string }

func (n notes) note(words ...string) (any, error) {
	n.asked <- strings.Join(words, "|")
	return map[string]any{"ok": true}, nil
}
func (n notes) Projects(context.Context) (any, error) { return n.note("projects") }
func (n notes) PassOn(_ context.Context, to, text string, quote *string, _ *[]string, _ bool) (any, error) {
	return n.note("pass_on", to, text, quoteOf(quote))
}
func quoteOf(quote *string) string {
	if quote == nil {
		return "(forgotten)"
	}
	return *quote
}
func (n notes) NewProject(_ context.Context, p runtime.NewProject) (any, error) {
	return n.note("new_project", p.Name, p.Goal, quoteOf(p.Quote), p.Repository, p.Git, fmt.Sprint(p.Second))
}
func (n notes) Answers(to string, ids *[]string, words string) {
	if ids != nil {
		_, _ = n.note("answers", to, strings.Join(*ids, " "), words)
	}
}
func (n notes) Connect(_ context.Context, agent string) (any, error) { return n.note("connect", agent) }

// Agenity itself has its four tools and nothing else, and nobody else has them: by the credential
// that each agent was started with.
func TestWhatAgenityItselfMayDo(t *testing.T) {
	rt := newRuntime(t)
	asAnn, asBob := start(t, rt, "ann", runtime.RoleWorker), start(t, rt, "bob", runtime.RoleWorker)
	bin := t.TempDir() // a Claude Code whose hooks call tools
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho '2.1.357 (Claude Code)'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	finished := true
	if err := rt.ChangeSetup(nil, nil, &finished); err != nil {
		t.Fatal(err)
	}
	go rt.KeepItself(t.Context(), runtime.ItselfHooks{
		Runs:     func(string) (string, string, bool) { return "telling", "", true },
		Briefing: func(string) string { return "x" }, Answer: func(string, string) {},
	})
	asItself := credentialIn(t, filepath.Join(rt.StateDir(), "workspaces", "agenity-itself"))
	tasks := &fakeTaskStore{tasks: map[string]*persistence.Task{}}
	d := runtime.NewA2ADeliverer(rt)
	d.SetTaskStore(tasks, "test")
	s, n := NewWithDeliverer(rt, d), notes{make(chan string, 9)}
	s.SetTaskStore(tasks)
	s.SetItself(n)
	base := serve(t, s) + "/mcp"

	itself, ann := overPOST(base, asItself, "ann"), overPOST(base, asAnn, runtime.Itself) // the name that a call gives counts for nothing
	words := map[string]any{"name": "bob", "to": "@bob", "agent": "bob", "text": "hello", "quote": "Say hello.", "goal": "g", "repository": "ada/r", "git": "github.com", "second": true, "body": "hello"}
	asks := map[string]string{"projects": "projects", "pass_on": "pass_on|bob|hello|Say hello.", "new_project": "new_project|bob|g|Say hello.|ada/r|github.com|true", "connect": "connect|bob"}
	for tool := range rights {
		if tool == "said" {
			continue // Claude Code calls it for every agent
		}
		if onlyItself(tool) {
			if a, err := itself(tool, words); err != nil || a.IsError {
				t.Errorf("Agenity itself cannot use %s: %+v %v", tool, a, err)
			} else if asked := <-n.asked; asked != asks[tool] {
				t.Errorf("%s has asked for %s", tool, asked)
			}
			if a, err := ann(tool, words); err != nil || !a.IsError || !strings.Contains(a.Text, "unknown tool") {
				t.Errorf("another agent uses %s: %+v %v", tool, a, err)
			}
		} else if a, err := itself(tool, words); err != nil || !a.IsError || !strings.Contains(a.Text, "has only the tools") {
			t.Errorf("Agenity itself uses %s: %+v %v", tool, a, err)
		}
	}
	if len(n.asked) > 0 {
		t.Errorf("somebody else has asked for %s", <-n.asked)
	}
	// A quote that is empty is on purpose, and one that is not there is forgotten.
	for _, tool := range []string{"pass_on", "new_project"} {
		without := map[string]any{"name": "bob", "to": "bob", "text": "hello", "goal": "g"}
		for _, want := range []string{"(forgotten)", "||"} {
			if a, err := itself(tool, without); err != nil || a.IsError {
				t.Fatalf("%s: %+v %v", tool, a, err)
			}
			if asked := <-n.asked + "|"; !strings.Contains(asked, want) {
				t.Errorf("%s has asked for %s, want %s", tool, asked, want)
			}
			without["quote"] = ""
		}
	}

	lists := func(credential string) (names []string) {
		req, _ := http.NewRequest(http.MethodPost, base, bytes.NewReader([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)))
		req.Header.Set("Authorization", "Bearer "+credential)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		for _, m := range regexp.MustCompile(`"name":"agenity\.(\w+)"`).FindAllSubmatch(b, -1) {
			names = append(names, string(m[1]))
		}
		return names
	}
	if got := lists(asItself); !slices.Equal(got, []string{"projects", "pass_on", "new_project", "connect"}) {
		t.Errorf("Agenity itself sees the tools %v", got)
	}
	if got := lists(asBob); !slices.Contains(got, "ticket") || !slices.Contains(got, history.Door) || slices.ContainsFunc(got, onlyItself) {
		t.Errorf("another agent sees the tools %v", got)
	}

	// One that only says how big a ticket is has none at all.
	sits, err := rt.SitDown(runtime.Seat{Program: "telling"}, "You say how big it is.")
	if err != nil {
		t.Fatal(err)
	}
	defer sits.End()
	asSeat := credentialIn(t, filepath.Join(rt.StateDir(), "workspaces", "agenity-seats"))
	if got := lists(asSeat); len(got) != 0 {
		t.Errorf("a seat sees the tools %v", got)
	}
	seat := overPOST(base, asSeat, "ann")
	for tool := range rights {
		if a, err := seat(tool, words); tool != "said" && (err != nil || !a.IsError || !strings.Contains(a.Text, "you have no tools here")) {
			t.Errorf("a seat uses %s: %+v %v", tool, a, err)
		}
	}
	if len(n.asked) > 0 {
		t.Errorf("a seat has asked for %s", <-n.asked)
	}

	// The page shows it to the person beside the agents. An agent has it in no list, does not see its
	// screen, and cannot stop it.
	for _, tool := range []string{"list", "list_peers", "list_teams", "list_memberships", "economy"} {
		if a, err := ann(tool, map[string]any{}); err != nil || a.IsError || strings.Contains(a.Text, runtime.Itself) {
			t.Errorf("an agent uses %s: %+v %v", tool, a, err)
		}
	}
	for _, tool := range []string{"read_pane", "peer_status", "get_peer_card", "stop_session", "pause"} {
		if a, err := ann(tool, map[string]any{"name": runtime.Itself, "agent": runtime.Itself, "peer": runtime.Itself}); err != nil || !a.IsError {
			t.Errorf("an agent uses %s on Agenity itself: %+v %v", tool, a, err)
		}
	}

	// Another project is reached through Agenity, and the refusal says so.
	asCat := t.TempDir()
	if _, _, err := rt.Spawn(runtime.SpawnSpec{Name: "cat", AgentSlug: "telling", Team: "cats", Role: runtime.RoleWorker, Cwd: asCat}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Stop("cat") })
	if a, err := overPOST(base, credentialIn(t, asCat), "")("send_to_session", words); err != nil || !a.IsError || !strings.Contains(a.Text, `to \"Agenity\"`) && !strings.Contains(a.Text, `to "Agenity"`) {
		t.Errorf("an agent is not told how to reach another project: %+v %v", a, err)
	}
	if a, err := ann("send_to_session", map[string]any{"name": runtime.Itself, "body": "what does bob do?"}); err != nil || a.IsError {
		t.Errorf("an agent cannot write to Agenity: %+v %v", a, err)
	}

	// Claude Code calls the same tool before a message is heard and at the end of the turn. Only the
	// second one is an answer.
	hears := func() bool { by, _, ok := rt.PassesOn(); return ok && by.From == "ann" }
	for end := time.Now().Add(20 * time.Second); !hears(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("Agenity does not hear the agent")
		}
	}
	if a, err := itself("said", map[string]any{"turn": "begins"}); err != nil || a.IsError || !hears() {
		t.Errorf("the turn is over before it has begun: %+v %v", a, err)
	}
	if a, err := itself("said", map[string]any{"text": "He sleeps."}); err != nil || a.IsError || hears() {
		t.Errorf("the turn is not over after its last words: %+v %v", a, err)
	}

	// It answers each message of an agent, so an agent that never stops is not heard any more.
	var before, after int
	for range mostToItself + 2 { // one was sent above
		a, err := ann("send_to_session", map[string]any{"name": runtime.Itself, "body": "I have a project of my own, and I go on with it as you said."})
		if err != nil || a.IsError {
			t.Fatalf("ann writes to Agenity itself: %+v %v", a, err)
		}
		if strings.Contains(a.Text, "Not sent: ") && strings.Contains(a.Text, `"delivered":false`) {
			after++
		} else if after == 0 {
			before++
		}
	}
	if before != mostToItself-1 || after != 3 {
		t.Errorf("%d messages were sent, and %d were not", before, after)
	}
}
