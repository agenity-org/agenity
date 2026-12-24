package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/agent"
)

// Close waits for a briefing that is just being written: a test removes the folder next.
func TestCloseWaitsForABriefing(t *testing.T) {
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.containerRuntime = &BareExecRuntime{}
	home := t.TempDir()
	homeFiles.Lock() // so it stands in the middle
	r.scheduleBriefingRegen("s", SpawnSpec{Name: "a", Team: "crew", AgentSlug: "qwen-code"}, home)
	time.Sleep(1500 * time.Millisecond)
	closed := make(chan struct{})
	go func() { r.Close(); close(closed) }()
	select {
	case <-closed:
		t.Error("Close came back before the briefing was written")
	case <-time.After(300 * time.Millisecond):
	}
	homeFiles.Unlock()
	<-closed
	if _, err := os.Stat(filepath.Join(home, ".qwen", "QWEN.md")); err != nil && !t.Failed() {
		t.Error(err)
	}
}

// An agent can end by itself just before Close, or after it. Close waits until the first
// end is noted, and the second is not written any more.
func TestCloseWaitsUntilTheEndOfAnAgentIsNoted(t *testing.T) {
	dir := t.TempDir()
	r, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	runs := func(name string) *agent.Agent {
		a := agent.New("sovereign-shell", name, "")
		if err := r.agentRegistry.Save(a); err != nil {
			t.Fatal(err)
		}
		if err := r.agentRegistry.AttachSession(a.ID, name); err != nil {
			t.Fatal(err)
		}
		r.UpsertSessionInfoForTest(&SessionInfo{ID: name, Name: name})
		r.mu.Lock()
		r.sessionToAgent[name] = a.ID
		r.mu.Unlock()
		if a, err = r.agentRegistry.Get(a.ID); err != nil {
			t.Fatal(err)
		}
		return a
	}
	ended := func(a *agent.Agent) bool {
		a, err := r.agentRegistry.Get(a.ID)
		if err != nil || len(a.Sessions) != 1 {
			t.Fatalf("%+v, %v", a, err)
		}
		return a.Sessions[0].DetachedAt != nil
	}
	before, after := runs("before"), runs("after")

	// Whoever reads a pipe waits for what comes, so the end stands in the middle.
	pipe := filepath.Join(dir, "agents-registry", before.ID.String()+".json")
	if err := os.Remove(pipe); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Skip("no named pipes here")
	}
	go r.markExited("before")
	record, err := os.OpenFile(pipe, os.O_WRONLY, 0) // opens when it is read
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	go func() { r.Close(); close(closed) }()
	select {
	case <-closed:
		t.Error("Close came back before the end of the agent was noted")
	case <-time.After(300 * time.Millisecond):
	}
	if err := json.NewEncoder(record).Encode(before); err != nil {
		t.Error(err)
	}
	record.Close()
	<-closed
	if !t.Failed() && !ended(before) {
		t.Error("its end is not noted")
	}
	r.markExited("after")
	if ended(after) {
		t.Error("written after Close")
	}
}

// One that is not due yet is not written any more, and Close does not wait for its time.
func TestCloseDropsABriefingThatIsNotDue(t *testing.T) {
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.containerRuntime = &BareExecRuntime{}
	home := t.TempDir()
	for range 3 { // each takes the place of the one before
		r.scheduleBriefingRegen("s", SpawnSpec{Name: "a", Team: "crew", AgentSlug: "qwen-code"}, home)
	}
	closed := make(chan struct{})
	go func() { r.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(20 * time.Second):
		t.Fatal("Close waits for a briefing that nobody writes")
	}
	time.Sleep(1200 * time.Millisecond)
	if left, err := os.ReadDir(home); err != nil || len(left) != 0 {
		t.Errorf("written after Close: %v, %v", left, err)
	}
}
