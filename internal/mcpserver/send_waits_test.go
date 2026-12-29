package mcpserver

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/runtime"
)

type hears struct{ status a2a.TaskStatus }

func (a hears) Deliver(context.Context, a2a.Message) (*a2a.Task, error) {
	return &a2a.Task{ID: "7", Status: a.status}, nil
}

// The agent that sends a message hears that it waits, or why it was refused.
func TestSendToSessionSaysWhatBecomesOfTheMessage(t *testing.T) {
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1") // look for no podman and no Docker
	s, r := newServerWithRuntime(t)
	for _, name := range []string{"ann", "bob"} {
		if _, _, err := r.Spawn(runtime.SpawnSpec{Name: name, AgentSlug: "sovereign-shell", Team: "crew", Cwd: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = r.Stop(name) })
	}
	says := func(text string) *a2a.Message {
		return &a2a.Message{Parts: []a2a.Part{{Kind: "text", Text: text}}}
	}
	for want, status := range map[string]a2a.TaskStatus{
		`{"ok":true,"taskId":"7"}`:                       {State: a2a.TaskStateWorking},
		`{"note":"it waits","ok":true,"taskId":"7"}`:     {State: a2a.TaskStateWorking, Message: says("it waits")},
		`{"note":"not allowed","ok":false,"taskId":"7"}`: {State: a2a.TaskStateRejected, Message: says("not allowed")},
	} {
		s.deliverer = hears{status}
		resp := sendToSession(s, "bob", "ann", "x")
		if got, _ := json.Marshal(resp.Result); resp.Error != nil || string(got) != want {
			t.Errorf("%s, %+v; want %s", got, resp.Error, want)
		}
	}
}
