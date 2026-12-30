// internal/runtimehttp/tasks_endpoint_test.go — pins the GET
// /api/v1/tasks endpoint shape introduced for the #225 row G2 A2A
// Inbox dashboard tab. Asserts:
//   - GET returns 200 + {"tasks": []} when no TaskStore is wired
//   - GET returns 200 + {"tasks": [...]} with the seeded task view
//     when TaskStore is wired
//   - Non-GET returns 405
//
// Refs #225 row G2.
package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

func TestTasksList_NoStoreReturnsEmpty(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer((&Server{}).Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/v1/tasks")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	tasks, _ := body["tasks"].([]any)
	if len(tasks) != 0 {
		t.Errorf("tasks = %v, want empty", tasks)
	}
}

func TestTasksList_ReturnsSeededTasks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := sqlite.NewStore(ctx, filepath.Join(t.TempDir(), "g2.db"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()
	if err := store.Tasks().Save(ctx, &persistence.Task{
		ID: "task-seeded", RunnerSID: "runner-1", State: "working",
		Method: "message/send",
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	srv := httptest.NewServer((&Server{TaskStore: store.Tasks()}).Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/v1/tasks")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	tasks, _ := body["tasks"].([]any)
	if len(tasks) != 1 {
		t.Fatalf("tasks len = %d, want 1: %v", len(tasks), tasks)
	}
	first, _ := tasks[0].(map[string]any)
	if first["id"] != "task-seeded" || first["method"] != "message/send" {
		t.Errorf("task fields = %v, want id=task-seeded method=message/send", first)
	}
}

func TestTasksList_RejectsNonGET(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer((&Server{}).Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/api/v1/tasks", "application/json", nil)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", resp.StatusCode)
	}
}

// Who waits for an answer of an agent: the newest messages count, not the first that there ever were.
func TestTasksListSaysWhoWaitsForAnAnswer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := sqlite.NewStore(ctx, filepath.Join(t.TempDir(), "asked.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	began := time.Now().Add(-time.Hour).UTC()
	n := 0
	say := func(from, to, text string) {
		n++
		in, _ := json.Marshal(a2a.Message{From: from, ContextID: to, Parts: []a2a.Part{{Kind: "text", Text: text}}})
		if err := store.Tasks().Save(ctx, &persistence.Task{ID: fmt.Sprintf("t-%04d", n), RunnerSID: "r", State: "TASK_STATE_COMPLETED", Method: "message/send",
			InputBlob: in, CreatedAt: began.Add(time.Duration(n) * time.Second), UpdatedAt: began}); err != nil {
			t.Fatal(err)
		}
	}
	for range 60 { // more than one page of old ones
		say("writer", "lead", "old")
	}
	say("lead", "tester", "please try the page")
	say("tester", "lead", "it works")
	say("lead", "tester", strings.Repeat("ö", 400))
	say("operator", "tester", "how far are you?")
	say("tester", "writer", "a word to somebody else")
	srv := httptest.NewServer((&Server{TaskStore: store.Tasks()}).Handler())
	defer srv.Close()
	get := func(query string) (all []struct {
		From, To, Text string
		Answered       bool
	}) {
		resp, err := http.Get(srv.URL + "/api/v1/tasks" + query)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body := map[string]any{"tasks": &all}
		raw := struct{ Tasks json.RawMessage }{}
		if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw.Tasks, body["tasks"]); err != nil {
			t.Fatal(err)
		}
		return all
	}
	to := get("?to=tester")
	if len(to) != 2 || to[0].From != "lead" || to[0].Answered || to[1].Text != "please try the page" || !to[1].Answered {
		t.Errorf("what the tester was asked: %+v", to)
	}
	if got := len([]rune(to[0].Text)); got != 282 {
		t.Errorf("a long one has %d letters, want 280 and its mark", got)
	}
	if all := get(""); len(all) != 50 || all[0].To != "writer" {
		t.Errorf("the newest stand first: %d, %+v", len(all), all[0])
	}
}
