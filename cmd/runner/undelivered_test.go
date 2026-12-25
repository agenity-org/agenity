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
	t.Run("the caller has gone", func(t *testing.T) {
		ctx, gone := context.WithCancel(context.Background())
		defer gone()
		w := &failingWriter{r4FakeSubscriberSource: newR4FakeSubscriberSource(64), at: 1, before: gone}
		b := &fakeBroker{}
		d := newRunnerDeliverer(newTestStore(t), "s").withPTY(w, w, b)
		if _, err := d.Deliver(ctx, ask("s")); err == nil {
			t.Error("no error")
		}
		sameEnd(t, d, b, a2a.TaskStateFailed)
	})

	t.Run("the agent says something and ends before Enter", func(t *testing.T) {
		w := &failingWriter{r4FakeSubscriberSource: newR4FakeSubscriberSource(64), at: 2}
		w.before = func() {
			w.PushChunk([]byte("Good bye\n"))
			w.Close()
			time.Sleep(100 * time.Millisecond) // it would count as the answer in that time
		}
		b := &fakeBroker{}
		d := newRunnerDeliverer(newTestStore(t), "s").withPTY(w, w, b)
		if _, err := d.Deliver(context.Background(), ask("s")); err == nil {
			t.Error("no error")
		}
		sameEnd(t, d, b, a2a.TaskStateFailed)
	})

	t.Run("only Enter is refused, and the agent prints something", func(t *testing.T) {
		w := &failingWriter{r4FakeSubscriberSource: newR4FakeSubscriberSource(64), at: 2}
		b := &fakeBroker{}
		gone := make(chan struct{})
		d := newRunnerDeliverer(newTestStore(t), "s").withPTY(untilGone{w.r4FakeSubscriberSource, gone}, w, b)
		marks := make(chan *runtime.PumpSendMark, 1)
		d.markFactory = runtime.NewPumpSendMarkWithSilenceFire
		d.markObserver = func(m *runtime.PumpSendMark) { marks <- m }
		if _, err := d.Deliver(context.Background(), ask("s")); err == nil {
			t.Error("no error")
		}
		sameEnd(t, d, b, a2a.TaskStateFailed) // at once
		w.PushChunk([]byte("\u276f late\n"))
		waitFor(t, "the output", func() bool { e := b.Events(); return e[len(e)-1].Event.Type == "artifact" })
		(<-marks).MarkSilenceFire()
		<-gone
		sameEnd(t, d, b, a2a.TaskStateFailed)
	})
}
