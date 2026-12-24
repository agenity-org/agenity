package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/runtime"
)

// failingWriter is an agent's terminal that does not take the write with the number at.
type failingWriter struct {
	*r4FakeSubscriberSource
	at, n  int
	before func()
}

func (w *failingWriter) Write(b []byte) (int, error) {
	if w.n++; w.n != w.at {
		return len(b), nil
	}
	if w.before != nil {
		w.before()
	}
	return 0, errors.New("the terminal takes nothing")
}

// A message that did not reach its agent is a failed task, also when nobody waits for
// it any more, and whatever the agent prints afterwards.
func TestAMessageThatIsNotDeliveredStaysFailed(t *testing.T) {
	msg := a2a.Message{TaskID: "asked", ContextID: "s", Parts: []a2a.Part{{Kind: "text", Text: "?"}}}
	kept := func(d *runnerDeliverer) string {
		task, err := d.store.Tasks().Get(context.Background(), "asked")
		if err != nil {
			t.Fatal(err)
		}
		return task.State
	}

	t.Run("the caller has gone", func(t *testing.T) {
		ctx, gone := context.WithCancel(context.Background())
		defer gone()
		w := &failingWriter{r4FakeSubscriberSource: newR4FakeSubscriberSource(64), at: 1, before: gone}
		d := newRunnerDeliverer(newTestStore(t), "s").withPTY(w, w, &fakeBroker{})
		if _, err := d.Deliver(ctx, msg); err == nil {
			t.Error("no error")
		}
		if s := kept(d); s != string(a2a.TaskStateFailed) {
			t.Errorf("the task is kept as %s", s)
		}
	})

	t.Run("only Enter is refused, and the agent prints something", func(t *testing.T) {
		w := &failingWriter{r4FakeSubscriberSource: newR4FakeSubscriberSource(64), at: 2}
		b := &fakeBroker{}
		d := newRunnerDeliverer(newTestStore(t), "s").withPTY(w, w, b)
		marks := make(chan *runtime.PumpSendMark, 1)
		d.markFactory = runtime.NewPumpSendMarkWithSilenceFire
		d.markObserver = func(m *runtime.PumpSendMark) { marks <- m }
		if _, err := d.Deliver(context.Background(), msg); err == nil {
			t.Error("no error")
		}
		w.PushChunk([]byte("\u276f late\n"))
		last := func(kind string) func() bool {
			return func() bool { e := b.Events(); return len(e) > 0 && e[len(e)-1].Event.Type == kind }
		}
		waitFor(t, "the output", last("artifact"))
		(<-marks).MarkSilenceFire()
		waitFor(t, "the end of the stream", last("done"))
		time.Sleep(100 * time.Millisecond) // what would complete the task comes after the end
		if s := kept(d); s != string(a2a.TaskStateFailed) {
			t.Errorf("the task is kept as %s", s)
		}
	})
}
