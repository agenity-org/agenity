package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/runtime"
)

// ends are the states with which the stream said that a task has ended.
func (b *fakeBroker) ends() (states []a2a.TaskState) {
	for _, e := range b.Events() {
		if e.Event.Type == "done" {
			states = append(states, e.Event.Task.Status.State)
		}
	}
	return states
}

// sameEnd waits for the end of the task "asked": what is kept and what the stream says are
// the same, and it says so once. It returns what is kept as the answer.
func sameEnd(t *testing.T, d *runnerDeliverer, b *fakeBroker, want a2a.TaskState) string {
	t.Helper()
	waitFor(t, "the end in the stream", func() bool { return len(b.ends()) > 0 })
	kept, err := d.store.Tasks().Get(context.Background(), "asked")
	if err != nil {
		t.Fatal(err)
	}
	if said := b.ends(); !slices.Equal(said, []a2a.TaskState{want}) || kept.State != string(want) {
		t.Errorf("the stream says %v, kept is %s, want %s", said, kept.State, want)
	}
	return string(kept.OutputBlob)
}

func ask(sid string) a2a.Message {
	return a2a.Message{TaskID: "asked", ContextID: sid, Parts: []a2a.Part{{Kind: "text", Text: "?"}}}
}

// rpc calls a method and returns the answer.
func rpc(t *testing.T, h http.Handler, method, params string) string {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/a2a/s/jsonrpc", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`)))
	return w.Body.String()
}

// How an agent ends says how the task of its message ends. These are real programs in real
// terminals, and such a terminal repeats what is typed into it.
func TestATaskEndsAsItsAgentEnded(t *testing.T) {
	for _, c := range []struct {
		name, program string
		want          a2a.TaskState
		answer        string
	}{
		{"it answers", "read a; read b; echo 42", a2a.TaskStateCompleted, "42"},
		{"it ends without a word", "read a; read b", a2a.TaskStateFailed, ""},
		{"it ends with an error in the middle", "read a; read b; echo half; exit 3", a2a.TaskStateFailed, "half"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			agent, err := session.New("s", session.Spec{Command: []string{"sh", "-c", c.program}})
			if err != nil {
				t.Fatal(err)
			}
			b := &fakeBroker{}
			d := newRunnerDeliverer(newTestStore(t), "s").withPTY(agent, agent, b)
			if _, err := d.Deliver(context.Background(), ask("s")); err != nil {
				t.Fatal(err)
			}
			kept := sameEnd(t, d, b, c.want)
			if !strings.Contains(kept, c.answer) || (c.answer == "") == strings.Contains(kept, "artifacts") {
				t.Errorf("the kept answer is %s, want %q", kept, c.answer)
			}
		})
	}
}

// lastWords is an agent that answers and has ended before anybody reads the answer.
type lastWords struct{ *r4FakeSubscriberSource }

func (a lastWords) Write(b []byte) (int, error) {
	if string(b) == "\r" {
		for _, word := range []string{"It ", "is ", "42\n"} {
			a.PushChunk([]byte(word))
		}
		a.Close()
	}
	return len(b), nil
}

func TestTheLastWordsOfAnAgentAreItsAnswer(t *testing.T) {
	for range 20 {
		agent, b := lastWords{newR4FakeSubscriberSource(64)}, &fakeBroker{}
		d := newRunnerDeliverer(newTestStore(t), "s").withPTY(agent, agent, b)
		if _, err := d.Deliver(context.Background(), ask("s")); err != nil {
			t.Fatal(err)
		}
		if kept := sameEnd(t, d, b, a2a.TaskStateCompleted); !strings.Contains(kept, "It is 42") {
			t.Fatalf("the kept answer is %s", kept)
		}
	}
}

// What an agent printed before the message is no answer, also when it has ended by then. Its
// terminal can take the message for a moment longer.
func TestAnAgentThatEndsBeforeTheMessageHasNotAnswered(t *testing.T) {
	agent := &failingWriter{r4FakeSubscriberSource: newR4FakeSubscriberSource(64)}
	agent.PushChunk([]byte("Welcome \u276f\n"))
	agent.Close()
	b := &fakeBroker{}
	d := newRunnerDeliverer(newTestStore(t), "s").withPTY(agent, agent, b)
	if _, err := d.Deliver(context.Background(), ask("s")); err != nil {
		t.Fatal(err)
	}
	sameEnd(t, d, b, a2a.TaskStateFailed)
}

// canceling gives the deliverer the way of the endpoint to cancel a task.
func canceling(t *testing.T, d *runnerDeliverer, b *fakeBroker) (cancel func() (canceled bool)) {
	t.Helper()
	router := a2a.NewRouter()
	bodies := &a2a.MethodBodies{Store: d.store, RunnerSID: "s", PublishFn: func(id string, ev a2a.StreamEvent) { b.Publish(id, ev) }}
	if err := bodies.Register(router); err != nil {
		t.Fatal(err)
	}
	return func() bool { return !strings.Contains(rpc(t, router, "tasks/cancel", `{"id":"asked"}`), `"error"`) }
}

// A canceled task stays canceled when the agent answers later.
func TestACanceledTaskStaysCanceled(t *testing.T) {
	agent, b := newR4FakeSubscriberSource(64), &fakeBroker{}
	gone := make(chan struct{})
	d := newRunnerDeliverer(newTestStore(t), "s").withPTY(untilGone{agent, gone}, &fakePTY{}, b)
	marks := make(chan *runtime.PumpSendMark, 1)
	d.markFactory = runtime.NewPumpSendMarkWithSilenceFire
	d.markObserver = func(m *runtime.PumpSendMark) { marks <- m }
	if _, err := d.Deliver(context.Background(), ask("s")); err != nil {
		t.Fatal(err)
	}
	cancel := canceling(t, d, b)
	if !cancel() {
		t.Fatal("it cannot be canceled")
	}
	agent.PushChunk([]byte("\u276f 42\n"))
	waitFor(t, "the output", func() bool { e := b.Events(); return e[len(e)-1].Event.Type == "artifact" })
	(<-marks).MarkSilenceFire()
	<-gone
	sameEnd(t, d, b, a2a.TaskStateCanceled)
	if cancel() {
		t.Error("it can be canceled twice")
	}
}

// Of an answer and a cancel in the same moment one counts, and whoever canceled is told
// which.
func TestAnAnswerAndACancelInTheSameMoment(t *testing.T) {
	store := newTestStore(t)
	for range 100 {
		b := &fakeBroker{}
		d := newRunnerDeliverer(store, "s")
		task, err := d.Deliver(context.Background(), ask("s"))
		if err != nil {
			t.Fatal(err)
		}
		cancel, want := canceling(t, d, b), a2a.TaskStateCanceled
		var both sync.WaitGroup
		both.Add(2)
		var canceled bool
		go func() { defer both.Done(); canceled = cancel() }()
		go func() {
			defer both.Done()
			if state := d.answered(*task, "42"); state != "" {
				b.Publish(task.ID, a2a.StreamEvent{Type: "done", Task: &a2a.Task{Status: a2a.TaskStatus{State: state}}})
			}
		}()
		both.Wait()
		if !canceled {
			want = a2a.TaskStateCompleted
		}
		sameEnd(t, d, b, want)
	}
}

// untilGone tells when the pump has left the agent.
type untilGone struct {
	*r4FakeSubscriberSource
	gone chan struct{}
}

func (u untilGone) Unsubscribe(*session.Subscriber) { close(u.gone) }

// The end of a task can be asked for at the endpoint itself: its stream hears of a cancel.
func TestTheEndpointSaysThatATaskWasCanceled(t *testing.T) {
	agent, err := session.New("s", session.Spec{Command: []string{"sh", "-c", "read a; read b; read c; echo late"}})
	if err != nil {
		t.Fatal(err)
	}
	e, err := startA2AEndpoint("127.0.0.1:0", "s", "", "", "", t.TempDir(), agent, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	h := e.Handler()
	if sent := rpc(t, h, "message/send", `{"message":{"taskId":"asked","contextId":"s","parts":[{"kind":"text","text":"?"}]}}`); strings.Contains(sent, `"error"`) {
		t.Fatal(sent)
	}
	stream, err := e.broker.Subscribe("asked")
	if err != nil {
		t.Fatal(err)
	}
	if canceled := rpc(t, h, "tasks/cancel", `{"id":"asked"}`); !strings.Contains(canceled, string(a2a.TaskStateCanceled)) {
		t.Fatal(canceled)
	}
	if n := e.broker.SubscriptionCount(); n != 0 {
		t.Errorf("the stream %s goes on after the end of its task", stream)
	}
	if _, err := agent.Write([]byte("go on\n")); err != nil {
		t.Fatal(err)
	}
	<-agent.Done()
	time.Sleep(200 * time.Millisecond) // what would complete the task comes after its end
	if kept := rpc(t, h, "tasks/get", `{"id":"asked"}`); !strings.Contains(kept, string(a2a.TaskStateCanceled)) {
		t.Errorf("after the answer: %s", kept)
	}
}
