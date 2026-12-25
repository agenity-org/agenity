package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/persistence"
)

// Of a message that an agent never got, because it ended while it started, the task says so.
func TestAMessageForOneThatEndsWhileItStarts(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	d := NewA2ADeliverer(r)
	d.SetTaskStore(p.store.Tasks(), "daemon")
	write(t, filepath.Join(p.bin, "slow.asks"), "Do you trust the files in this folder?\n")
	_, s, err := r.Spawn(SpawnSpec{Name: "slow", AgentSlug: "claude-code", Team: "crew", Cwd: p.folder})
	ok(t, err)
	task, err := d.Deliver(t.Context(), a2a.Message{Role: "user", Kind: "message", From: "operator", ContextID: "slow", Parts: []a2a.Part{{Kind: "text", Text: "do the work"}}})
	ok(t, err)
	if _, starting := answering.Load(s); !starting {
		t.Fatal("it does not start any more")
	}
	ok(t, r.Stop("slow"))
	var was a2a.Task
	until(t, "the task has failed", func() bool {
		rec, err := p.store.Tasks().Get(t.Context(), task.ID)
		ok(t, err, json.Unmarshal(rec.OutputBlob, &was))
		return rec.State == string(a2a.TaskStateFailed)
	})
	if was.Status.State != a2a.TaskStateFailed || was.ID != task.ID {
		t.Errorf("its answer: %+v", was)
	}
}

// A message is stored also when its sender hangs up while it is on its way.
func TestAMessageWhoseSenderIsGone(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	d := NewA2ADeliverer(r)
	d.SetTaskStore(p.store.Tasks(), "daemon")
	_, _, err := r.Spawn(SpawnSpec{Name: "dev", AgentSlug: "claude-code", Team: "crew", Cwd: p.folder})
	ok(t, err)
	gone, hangUp := context.WithCancel(t.Context())
	hangUp()
	task, err := d.Deliver(gone, a2a.Message{Role: "user", Kind: "message", From: "operator", ContextID: "dev", Parts: []a2a.Part{{Kind: "text", Text: "do the work"}}})
	ok(t, err)
	if rec, err := p.store.Tasks().Get(t.Context(), task.ID); err != nil || rec == nil {
		t.Errorf("the agent gets it, and its task is %+v, %v", rec, err)
	}
}

// slowTasks is a store that takes a moment to keep the end of a task.
type slowTasks struct {
	persistence.TaskRepository
	refuses *atomic.Bool // it is closed
	late    atomic.Bool
}

func (s *slowTasks) Save(ctx context.Context, rec *persistence.Task) error {
	if rec.State == string(a2a.TaskStateFailed) {
		time.Sleep(300 * time.Millisecond)
	}
	if s.refuses.Load() {
		s.late.Store(true)
		return errors.New("the store is closed")
	}
	return s.TaskRepository.Save(ctx, rec)
}

// The same when Agenity ends while the agent starts: it waits until that is stored, and
// not longer.
func TestAMessageForOneThatStartsWhenAgenityEnds(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	d := NewA2ADeliverer(r)
	tasks := &slowTasks{TaskRepository: p.store.Tasks(), refuses: new(atomic.Bool)}
	d.SetTaskStore(tasks, "daemon")
	write(t, filepath.Join(p.bin, "slow.asks"), "Do you trust the files in this folder?\n")
	_, s, err := r.Spawn(SpawnSpec{Name: "slow", AgentSlug: "claude-code", Team: "crew", Cwd: p.folder})
	ok(t, err)
	var ids []string
	for range 3 {
		task, err := d.Deliver(t.Context(), a2a.Message{Role: "user", Kind: "message", From: "operator", ContextID: "slow", Parts: []a2a.Part{{Kind: "text", Text: "do the work"}}})
		ok(t, err)
		ids = append(ids, task.ID)
	}
	if _, starting := answering.Load(s); !starting {
		t.Fatal("it does not start any more")
	}
	begin := time.Now()
	r.Shutdown(15 * time.Second)
	if took := time.Since(begin); took > 12*time.Second {
		t.Errorf("the end took %s", took)
	}
	tasks.refuses.Store(true)
	for _, id := range ids {
		if rec, err := p.store.Tasks().Get(t.Context(), id); err != nil || rec.State != string(a2a.TaskStateFailed) {
			t.Errorf("the task is %+v, %v", rec, err)
		}
	}
	time.Sleep(time.Second)
	if tasks.late.Load() {
		t.Error("something was written after the end")
	}
}
