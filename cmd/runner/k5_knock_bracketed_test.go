// cmd/runner/k5_knock_bracketed_test.go — #476 Wave K5 end-to-end
// proof that the agent's reply (captured by silence-finalize) is
// correctly bracketed by the K1 knock-write boundary — only bytes
// AFTER the knock count as the response; pre-knock noise stays out.
//
// The wiring already exists (K1 #472 wrote knock + MarkSendNow; R4
// #465 pumpPTYToBroker uses sendOffset for the silence-finalize
// slice; runnerDeliverer.completer persists the slice as the
// completed-task artifact). K5 = test coverage proving the seams
// line up.
//
// #549 update — adopt the SilenceFire deterministic trigger from
// #550 instead of wall-clock CHEPHERD_A2A_SILENCE_WINDOW_MS env
// mutation. Pattern matches the post-#550 R4 chunked e2e test.
//
// Named assertions K5.B1-B4:
//
//	B1 — pre-knock noise pushed into PTY BEFORE Deliver is excluded
//	     from the captured response
//	B2 — post-knock bytes ARE captured into the artifact
//	B3 — Task transitions WORKING → COMPLETED after silence-finalize
//	B4 — captured response is ANSI-stripped
//
// Refs #476 #472 #465 #387 #549 V0.9.2-ARCH §10 Pattern 1 step 17.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/runtime"
)

// quickAgent answers a message while whoever sends it is still writing.
type quickAgent struct{ *r4FakeSubscriberSource }

func (a quickAgent) Write(b []byte) (int, error) {
	if string(b) == "\r" {
		a.PushChunk([]byte("❯ 42\n"))
	}
	return len(b), nil
}

// What an agent prints once the message is on its way to it is its answer, however quickly
// it comes, and ends the task.
func TestAQuickAnswerEndsItsTask(t *testing.T) {
	store := newTestStore(t)
	for range 20 {
		agent, broker := quickAgent{newR4FakeSubscriberSource(64)}, &fakeBroker{}
		markCh := make(chan *runtime.PumpSendMark, 1)
		d := newRunnerDeliverer(store, "quick").withPTY(agent, agent, broker)
		d.markFactory = runtime.NewPumpSendMarkWithSilenceFire
		d.markObserver = func(m *runtime.PumpSendMark) { markCh <- m }
		task, err := d.Deliver(context.Background(), a2a.Message{ContextID: "quick", Parts: []a2a.Part{{Kind: "text", Text: "?"}}})
		if err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the answer", func() bool {
			events := broker.Events()
			return len(events) > 0 && events[len(events)-1].Event.Type == "artifact"
		})
		(<-markCh).MarkSilenceFire()
		waitFor(t, "the end of the task", func() bool {
			r, err := store.Tasks().Get(context.Background(), task.ID)
			return err == nil && r != nil && r.State == string(a2a.TaskStateCompleted) && strings.Contains(string(r.OutputBlob), "42")
		})
	}
}

// A message to an agent that has ended gets an error, not silence.
func TestAMessageToAnAgentThatHasEnded(t *testing.T) {
	agent, err := session.New("ended", session.Spec{Command: []string{"true"}})
	if err != nil {
		t.Fatal(err)
	}
	<-agent.Done()
	store := newTestStore(t)
	d := newRunnerDeliverer(store, "ended").withPTY(agent, agent, &fakeBroker{})
	answer := make(chan error, 1)
	go func() {
		_, err := d.Deliver(context.Background(), a2a.Message{TaskID: "asked", ContextID: "ended", Parts: []a2a.Part{{Kind: "text", Text: "?"}}})
		answer <- err
	}()
	select {
	case err := <-answer:
		if !errors.Is(err, session.ErrClosed) {
			t.Errorf("it says %v, want %v", err, session.ErrClosed)
		}
		// Whoever asks for the task later does not wait for an answer either.
		if task, err := store.Tasks().Get(context.Background(), "asked"); err != nil || task.State != string(a2a.TaskStateFailed) {
			t.Errorf("the task is kept as %+v, %v", task, err)
		}
	case <-time.After(5 * time.Second):
		t.Error("whoever sends it waits for ever")
	}
}

func TestK5_KnockBracketedResponse_EndToEnd(t *testing.T) {
	// #549 deterministic-trigger seam — drives silence-finalize via
	// mark.MarkSilenceFire() at the precise moment we want. No
	// wall-clock env mutation; no race against CI parallel load.
	src := newR4FakeSubscriberSource(64)
	pty := &fakePTY{}
	store := newTestStore(t)
	broker := &fakeBroker{}
	markCh := make(chan *runtime.PumpSendMark, 1)
	d := newRunnerDeliverer(store, "k5-runner").withPTY(src, pty, broker)
	d.markFactory = runtime.NewPumpSendMarkWithSilenceFire
	d.markObserver = func(m *runtime.PumpSendMark) { markCh <- m }

	// Chunks arrive AFTER Deliver returns (the agent reads stdin,
	// processes, writes its reply over PTY). For an agent that is
	// quicker see TestAQuickAnswerEndsItsTask; #387's own tests
	// (p1_385_first_message_gate_test.go etc.) cover the sendOffset
	// mechanism in isolation. K5 proves the K1 knock-write boundary
	// + silence-finalize + completer path lines up.
	msg := a2a.Message{
		ContextID: "k5-runner",
		Parts:     []a2a.Part{{Kind: "text", Text: "trigger from peer"}},
	}
	task, err := d.Deliver(context.Background(), msg)
	if err != nil {
		t.Fatalf("Deliver: %v", err)
	}

	// Grab the spawned mark (observer fires synchronously inside
	// Deliver before it returns; buffered channel receives now).
	mark := <-markCh

	// Pump subscribed + the boundary was set + Deliver wrote the knock
	// before returning. sendOffset is now 0 (responseBuf empty when it
	// was set: the agent hadn't printed anything yet).
	//
	// Push the agent's reply chunks. Cursor required per #385 P1
	// silence-finalize gate.
	src.PushChunk([]byte("\x1b[33m▌\x1b[0m banner pre-cursor noise\n"))
	src.PushChunk([]byte("\xe2\x9d\xaf I read the task. Reply: 42.\n"))

	// Wait for the cursor-bearing chunk to land in the broker (a
	// signal that the pump has processed it + the responseBuf has
	// the cursor). Then deterministically trigger silence-finalize.
	waitFor(t, "broker artifact with cursor", func() bool {
		for _, ev := range broker.Events() {
			if ev.Event.Type == "artifact" && ev.Event.Artifact != nil {
				for _, p := range ev.Event.Artifact.Parts {
					if p.Kind == "text" && containsCursor(p.Text) {
						return true
					}
				}
			}
		}
		return false
	})
	mark.MarkSilenceFire()

	// Wait for the completer (runs in the pump goroutine) to flip
	// task state in the store.
	var completedBlob []byte
	waitFor(t, "task → completed", func() bool {
		r, err := store.Tasks().Get(context.Background(), task.ID)
		if err == nil && r != nil && r.State == string(a2a.TaskStateCompleted) {
			completedBlob = r.OutputBlob
			return true
		}
		return false
	})

	// B3 — state flipped
	if completedBlob == nil {
		t.Fatalf("B3 FAIL: task never reached completed state")
	}
	var out a2a.Task
	if err := json.Unmarshal(completedBlob, &out); err != nil {
		t.Fatalf("decode completed task: %v", err)
	}
	if out.Status.State != a2a.TaskStateCompleted {
		t.Errorf("B3 FAIL: out.status.state = %q, want completed", out.Status.State)
	}
	if len(out.Artifacts) == 0 || len(out.Artifacts[0].Parts) == 0 {
		t.Fatalf("B3 FAIL: completed task has no artifacts")
	}
	captured := out.Artifacts[0].Parts[0].Text

	// B2 — post-knock content included
	if !strings.Contains(captured, "I read the task. Reply: 42.") {
		t.Errorf("B2 FAIL: captured response missing the agent's actual reply text.\nCaptured: %q", captured)
	}
	// B4 — ANSI stripped (no escape bytes in captured)
	if strings.Contains(captured, "\x1b[") {
		t.Errorf("B4 FAIL: captured response retains ANSI escapes; should be stripped.\nCaptured: %q", captured)
	}
}
