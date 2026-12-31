// internal/mcpserver/get_task_test.go — #473 Wave K2 unit tests for
// the agenity.get_task MCP tool.
//
// Named assertions K2.G1-G5:
//
//	G1 — Happy path: caller matches task.ContextID → returns task
//	     envelope + input message
//	G2 — Forbidden: caller != task.ContextID → -32004
//	G3 — Not-found: unknown taskID → -32603
//	G4 — Missing arg: empty taskID → -32602
//	G5 — Store not wired: nil taskStore → -32000
//
// Refs #473.
package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
)

// fakeTaskStore implements persistence.TaskRepository with an
// in-memory map. Returns ErrNotFound shape via nil + nil to match
// the get_task handler's expectation.
type fakeTaskStore struct {
	mu    sync.Mutex
	tasks map[string]*persistence.Task
}

func (f *fakeTaskStore) Get(_ context.Context, id string) (*persistence.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tasks[id]
	if !ok {
		return nil, nil
	}
	return t, nil
}
func (f *fakeTaskStore) Save(_ context.Context, t *persistence.Task) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tasks[t.ID] = t
	return nil
}
func (f *fakeTaskStore) List(_ context.Context, _ persistence.TaskListOpts) ([]*persistence.Task, error) {
	return nil, nil
}
func (f *fakeTaskStore) Delete(_ context.Context, _ string) error { return nil }

// dispatch helper — invokes tools/call with the named tool + args
// + caller. Returns the response error code (or 0 on success) +
// inner result map.
//
// For tools/call paths the dispatch wraps the result in an MCP
// content envelope (content[0].text = JSON-stringified inner). For
// isError=true the inner contains {"error": "<msg>"}. To extract
// the underlying handler's -32xxx code we go DIRECT through
// toolCallDirect — bypasses the content-wrapper but exposes the
// raw rpcErr code.
func dispatchGetTask(s *Server, caller, taskID string) (int, map[string]any) {
	args := json.RawMessage(`{"taskID":"` + taskID + `"}`)
	inner := s.toolCallDirect(nil, "get_task", args, who{runtime.Caller{Name: caller}, true})
	if inner.Error != nil {
		return inner.Error.Code, nil
	}
	out, _ := inner.Result.(map[string]any)
	return 0, out
}

func seedTask(taskID, contextID, fromCaller string) *persistence.Task {
	msg := a2a.Message{
		Role:      "user",
		ContextID: contextID,
		Parts:     []a2a.Part{{Kind: "text", Text: "hello"}},
	}
	inputBlob, _ := json.Marshal(msg)
	task := &a2a.Task{
		ID:        taskID,
		ContextID: contextID,
		Kind:      "task",
		Status:    a2a.TaskStatus{State: a2a.TaskStateWorking},
	}
	outputBlob, _ := json.Marshal(task)
	return &persistence.Task{
		ID:         taskID,
		State:      "working",
		Method:     "message/send",
		InputBlob:  inputBlob,
		OutputBlob: outputBlob,
	}
}

type twoPeople struct{}

// eveWasFirst are the same people after the installation has named Ada: until then Eve was the first person.
type eveWasFirst struct {
	twoPeople
	until time.Time
}

func (e eveWasFirst) NameOf(id string) string {
	if id == "p-eve" {
		return "Eve"
	}
	return e.twoPeople.NameOf(id)
}

func (e eveWasFirst) WhoIs(id string, at time.Time) string {
	if id == "" && at.Before(e.until) {
		return "p-eve"
	}
	return id
}

func (twoPeople) Several() bool                           { return true }
func (twoPeople) IsHere(string) bool                      { return true }
func (twoPeople) WhoseSubscription(string) (string, bool) { return "", true }
func (twoPeople) WhoseAccount(string) string              { return "" }
func (twoPeople) NameOf(id string) string                 { return map[string]string{"": "Ada", "p-1": "Grace"}[id] }
func (twoPeople) WhoIs(id string, _ time.Time) string     { return id }

// Of several people an agent reads who has written to it, by the name alone. What another agent sends has none.
func TestAMessageNamesItsPerson(t *testing.T) {
	rt, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	s, store := New(rt), &fakeTaskStore{tasks: map[string]*persistence.Task{}}
	s.SetTaskStore(store)
	for id, m := range map[string]a2a.SavedMessage{
		"first": {Message: a2a.Message{ContextID: "bob", From: "operator"}},
		"hers":  {Message: a2a.Message{ContextID: "bob", From: "operator"}, Person: "p-1"},
		"agent": {Message: a2a.Message{ContextID: "bob", From: "ann"}},
	} {
		blob, _ := json.Marshal(m)
		store.tasks[id] = &persistence.Task{ID: id, InputBlob: blob, OutputBlob: []byte("{}")}
	}
	reads := func(want map[string]any) {
		t.Helper()
		for id, name := range want {
			_, got := dispatchGetTask(s, "bob", id)
			if b, _ := json.Marshal(got); got == nil || got["person"] != name || strings.Contains(string(b), "p-1") {
				t.Errorf("%s: %s, want the name %v and no ID", id, b, name)
			}
		}
	}
	reads(map[string]any{"first": nil, "hers": nil, "agent": nil}) // one person needs no name
	rt.KnowPeople(twoPeople{})
	reads(map[string]any{"first": "Ada", "hers": "Grace", "agent": nil})
	rt.KnowPeople(eveWasFirst{until: time.Now()}) // what waited since then is not of Ada
	reads(map[string]any{"first": "Eve", "hers": "Grace", "agent": nil})
}

func TestK2_G1_HappyPath_RecipientCallerSucceeds(t *testing.T) {
	s := New(nil)
	store := &fakeTaskStore{tasks: map[string]*persistence.Task{
		"task-1": seedTask("task-1", "runner-bob", "alpha"),
	}}
	s.SetTaskStore(store)

	code, inner := dispatchGetTask(s, "runner-bob", "task-1")
	if code != 0 {
		t.Fatalf("G1 FAIL: code = %d, want 0 (success); inner=%+v", code, inner)
	}
	if inner == nil {
		t.Fatalf("G1 FAIL: empty inner result")
	}
	taskEnv, _ := inner["task"].(map[string]any)
	if taskEnv == nil {
		t.Fatalf("G1 FAIL: inner.task missing; inner=%+v", inner)
	}
	if taskEnv["id"] != "task-1" {
		t.Errorf("G1 FAIL: task.id = %v, want task-1", taskEnv["id"])
	}
}

func TestK2_G2_Forbidden_NonRecipientCaller(t *testing.T) {
	s := New(nil)
	store := &fakeTaskStore{tasks: map[string]*persistence.Task{
		"task-1": seedTask("task-1", "runner-bob", "alpha"),
	}}
	s.SetTaskStore(store)

	code, _ := dispatchGetTask(s, "eve-attacker", "task-1")
	if code != -32004 {
		t.Errorf("G2 FAIL: code = %d, want -32004 (forbidden)", code)
	}
}

func TestK2_G3_NotFound_UnknownTaskID(t *testing.T) {
	s := New(nil)
	s.SetTaskStore(&fakeTaskStore{tasks: map[string]*persistence.Task{}})

	code, _ := dispatchGetTask(s, "anyone", "ghost-task")
	if code != -32603 {
		t.Errorf("G3 FAIL: code = %d, want -32603 (not found)", code)
	}
}

func TestK2_G4_MissingArg_EmptyTaskID(t *testing.T) {
	s := New(nil)
	s.SetTaskStore(&fakeTaskStore{tasks: map[string]*persistence.Task{}})

	code, _ := dispatchGetTask(s, "anyone", "")
	if code != -32602 {
		t.Errorf("G4 FAIL: code = %d, want -32602 (invalid params)", code)
	}
}

func TestK2_G5_StoreNotWired_TaskStoreNil(t *testing.T) {
	s := New(nil)
	// SetTaskStore intentionally NOT called.
	code, _ := dispatchGetTask(s, "anyone", "task-1")
	if code != -32000 {
		t.Errorf("G5 FAIL: code = %d, want -32000 (store not wired)", code)
	}
}
