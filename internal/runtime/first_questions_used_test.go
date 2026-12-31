package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/runtime/knock"
)

// printsRecorded puts a claude-code into the PATH that prints a recording, each
// step after as many keys as were pressed for it, and then does what end says. In
// place of the recorded number of a message it prints the one that it got.
// It starts slowly. It notes every key, and its terminal.
func printsRecorded(t *testing.T, steps []step, end string) (keys func() string, terminal func() string) {
	t.Helper()
	if _, err := os.Stat("/usr/bin/claude"); err == nil {
		t.Skip("a real claude-code lies at /usr/bin/claude and would run in place of the script")
	}
	dir := t.TempDir()
	script := fmt.Sprintf("#!/bin/sh\ncd '%s'\nprintf '%%s %%s' \"$TERM\" \"$TERM_PROGRAM\" > terminal\nstty raw -echo\n: > keys\nsleep 1\n", dir)
	for i, s := range steps {
		if n := len(s[0]); n > 0 {
			script += fmt.Sprintf("dd bs=1 count=%d >> keys 2>/dev/null\n", n)
		}
		write(t, filepath.Join(dir, fmt.Sprint(i)), s[1])
		script += fmt.Sprintf(`sed "s/01a2a6a7-7b95-7edc-816f-b80cf7237469/$(sed -n 's/.*taskID=\([^ ]*\) .*/\1/p' keys)/g" %d`+"\n", i)
	}
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script+end+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	read := func(name string) func() string {
		return func() string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
	}
	return read("keys"), read("terminal")
}

// Whoever starts an agent, its questions are answered, and what somebody sends it
// during its start arrives after that. Its Enter used to answer the question.
func TestAMessageWaitsForTheStart(t *testing.T) {
	// The daemon was started on a text console, or in an editor.
	t.Setenv("TERM", "linux")
	t.Setenv("TERM_PROGRAM", "vscode")
	r, _ := sharedHomeRuntime(t)
	r.otherStartTime = 0
	keys, terminal := printsRecorded(t, recorded(t, "2.1.357", "folder-yes", "bypass"), "cat >> keys")
	_, sess, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", ClaudeTokenID: connected(t, r, "work"), Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("ann") })
	if err := r.PokePrompt(Doer{}, "ann", "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := NewA2ADeliverer(r).Deliver(context.Background(), a2a.Message{
		ContextID: "ann", From: "bob", Role: "user", Kind: "message", Parts: []a2a.Part{{Kind: "text", Text: "second"}},
	}); err != nil {
		t.Fatal(err)
	}
	const answers = down + enter + down + enter
	if !r.AwaitStart(sess, "ann") || keys()[:min(len(answers), len(keys()))] != answers {
		t.Errorf("the start is over, and the agent got %q, want %q first", keys(), answers)
	}
	for end := time.Now().Add(20 * time.Second); strings.Count(keys(), enter) < 4 && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
	}
	sent, ok := strings.CutPrefix(keys(), answers)
	if !ok || strings.Count(sent, enter) != 2 || !strings.HasSuffix(sent, enter) || !strings.Contains(sent, "first") || !strings.Contains(sent, "[agenity-knock ") {
		t.Errorf("the agent got %q, want its answers and then two messages", keys())
	}
	if got := terminal(); got != "xterm-256color " {
		t.Errorf("TERM and TERM_PROGRAM of the agent are %q", got)
	}
}

// Somebody writes several messages to an agent that has just been started. It gets them
// one by one and in this order, also the one that comes when its start is over and the
// others have still to be typed.
func TestMessagesKeepTheirOrder(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	keys, _ := printsRecorded(t, recorded(t, "2.1.357", "folder-yes", "bypass"), "cat >> keys")
	if _, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", ClaudeTokenID: connected(t, r, "work"), Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("ann") })
	deliverer, want := NewA2ADeliverer(r), ""
	send := func() (id string) {
		t.Helper()
		task, err := deliverer.Deliver(context.Background(), a2a.Message{
			ContextID: "ann", From: "bob", Role: "user", Kind: "message", Parts: []a2a.Part{{Kind: "text", Text: "x"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		want += strings.TrimSpace(knock.FormatKnock(task.ID, "bob")) + enter
		return task.ID
	}
	arrives := func(what string) {
		t.Helper()
		for end := time.Now().Add(30 * time.Second); !strings.Contains(keys(), what); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("the agent got %q and not %q", keys(), what)
			}
		}
	}
	first := send()
	send()
	send()
	arrives(first)
	last := []string{send(), send()}
	for _, id := range last {
		arrives(id + " from=bob]" + enter)
	}
	if got := strings.TrimPrefix(keys(), down+enter+down+enter); got != want {
		t.Errorf("the agent got\n%q, want\n%q", got, want)
	}
}

// Also of another program, which shows no prompt of claude-code: whoever goes on with the work of somebody gets
// that text first, and what the person writes in the same moment after it.
func TestASecondMessageDuringTheStartOfAnotherProgram(t *testing.T) {
	dir := t.TempDir()
	s, err := session.New("two", session.Spec{Cwd: dir, Command: []string{"/bin/sh", "-c", "stty raw -echo; sleep 1; echo 'Build · flash'; cat > keys"}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	answering.Store(s, &underWay{words: "Build · flash"})
	r := new(Runtime)
	for _, text := range []string{"first\r", "second\r"} {
		if waits, err := r.afterStart(s, text, func() error { _, err := s.Inject([]byte(text)); return err }, nil); err != nil || !waits {
			t.Fatalf("%q waits: %v, %v", text, waits, err)
		}
	}
	keys := ""
	for end := time.Now().Add(15 * time.Second); keys != "first\rsecond\r" && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		b, _ := os.ReadFile(filepath.Join(dir, "keys"))
		keys = string(b)
	}
	if keys != "first\rsecond\r" {
		t.Errorf("the agent got %q", keys)
	}
	if _, kept := answering.Load(s); kept {
		t.Error("it is still noted as one that starts, and nobody can write to it")
	}
}

// claude-code takes an Enter and a text that comes with it for one pasted text, and sends
// neither. So a message comes a moment after the Enter of a person, or of the message
// before it.
func TestAMessageDoesNotComeWithAnEnter(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	r.otherStartTime = 0
	_, sess, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "sovereign-shell", Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("ann") })
	enter := time.Now()
	if _, err := sess.Write([]byte("/clear\r")); err != nil {
		t.Fatal(err)
	}
	for _, behind := range []string{"the Enter of a person", "another message"} {
		if _, err := r.afterStart(sess, "x", func() error {
			if since := time.Since(enter); since < 100*time.Millisecond {
				t.Errorf("a message comes %s after %s", since, behind)
			}
			enter = time.Now()
			_, err := sess.Inject([]byte("x\r"))
			return err
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
}

// With the Enter key held down, or a program that presses it all the time, the call of a
// sender does not stand.
func TestAnEnterKeyThatIsHeldDown(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	_, sess, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "sovereign-shell", Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("ann") })
	up, held := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(held)
		for {
			select {
			case <-up:
				return
			case <-time.After(20 * time.Millisecond):
				_, _ = sess.Write([]byte("\r"))
			}
		}
	}()
	time.Sleep(100 * time.Millisecond)
	for range 3 {
		began := time.Now()
		waits, err := r.afterStart(sess, "x", func() error { return nil }, nil)
		if took := time.Since(began); err != nil || waits || took > 2*time.Second {
			t.Errorf("after %s: waits %v, %v", took, waits, err)
		}
	}
	close(up)
	<-held
}

// Messages that come at the same moment are typed one after the other, and also those that
// had to wait come a moment after the Enter before them.
func TestMessagesOfTheSameMoment(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	_, sess, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "sovereign-shell", Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("ann") })
	var typing atomic.Bool
	var enter atomic.Int64
	var sent sync.WaitGroup
	for range 4 {
		sent.Add(1)
		go r.afterStart(sess, "x", func() error {
			defer sent.Done()
			if typing.Swap(true) {
				t.Error("two messages are typed at a time")
			}
			defer typing.Store(false)
			if since := time.Since(time.UnixMilli(enter.Load())); since < 100*time.Millisecond {
				t.Errorf("a message comes %s after the Enter of another", since)
			}
			time.Sleep(20 * time.Millisecond)
			enter.Store(time.Now().UnixMilli())
			_, err := sess.Inject([]byte("x\r"))
			return err
		}, nil)
	}
	sent.Wait()
}

// Whoever sends a message hears that it waits, and what is stored does not say so: it
// would still say it when the agent has the message.
func TestTheSenderHearsThatAMessageWaits(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	printsRecorded(t, recorded(t, "2.1.357", "folder-yes", "bypass"), "cat >> keys")
	d := NewA2ADeliverer(r)
	for name, waits := range map[string]bool{"claude-code": true, "sovereign-shell": false} {
		if _, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: name, ClaudeTokenID: connected(t, r, "work"), Cwd: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = r.Stop(name) })
		task, err := d.Deliver(context.Background(), a2a.Message{
			ContextID: name, From: "bob", Role: "user", Kind: "message", Parts: []a2a.Part{{Kind: "text", Text: "x"}},
		})
		if err != nil || task.Status.State != a2a.TaskStateWorking || (task.Status.Message != nil) != waits {
			t.Errorf("%s: the sender hears %+v, %v; it waits: %v", name, task.Status, err, waits)
		}
	}
}

func TestASlowStartIsSaidOnce(t *testing.T) {
	for takes, want := range map[time.Duration]int{sayWaits - time.Second: 0, time.Hour: 1} {
		synctest.Test(t, func(t *testing.T) {
			var said atomic.Int32
			if !sayWhenSlow(func() bool { time.Sleep(takes); return true }, func() { said.Add(1) }) {
				t.Error("the answer is lost")
			}
			time.Sleep(time.Hour)
			if int(said.Load()) != want {
				t.Errorf("a start of %s was said %d times, want %d", takes, said.Load(), want)
			}
		})
	}
}

// Nobody has to write to an agent, or to wait for it, to get its questions answered.
func TestAnAgentThatNobodyWritesTo(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	keys, _ := printsRecorded(t, recorded(t, "2.1.357", "folder-yes", "bypass"), "cat >> keys")
	if _, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", ClaudeTokenID: connected(t, r, "work"), Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("ann") })
	const answers = down + enter + down + enter
	for end := time.Now().Add(20 * time.Second); keys() != answers && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
	}
	if keys() != answers {
		t.Errorf("the agent got %q, want %q", keys(), answers)
	}
}

// The first Enter of a message only made a new line in the input.
func TestAMessageThatWaitedIsSent(t *testing.T) {
	for recording, send := range map[string]func(r *Runtime) error{
		"typed-first": func(r *Runtime) error { return r.PokePrompt(Doer{}, "ann", "first") },
		"typed-with-enter": func(r *Runtime) error {
			_, err := NewA2ADeliverer(r).Deliver(context.Background(), a2a.Message{
				ContextID: "ann", From: "bob", Role: "user", Kind: "message", Parts: []a2a.Part{{Kind: "text", Text: "x"}},
			})
			return err
		},
	} {
		t.Run(recording, func(t *testing.T) {
			r, _ := sharedHomeRuntime(t)
			steps := recorded(t, "2.1.357", recording)
			keys, _ := printsRecorded(t, steps, "cat >> keys")
			if _, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", ClaudeTokenID: connected(t, r, "work"), Cwd: t.TempDir()}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = r.Stop("ann") })
			if err := send(r); err != nil {
				t.Fatal(err)
			}
			want := len(steps[1][0] + enter) // a message of an agent has a new number each time
			for end := time.Now().Add(20 * time.Second); len(keys()) < want && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			}
			if got := keys(); len(got) != want || !strings.HasSuffix(got, enter+enter) {
				t.Errorf("the agent got %q, want %q and one more Enter", got, steps[1][0])
			}
		})
	}
}

// A person types right behind the message, before Agenity looks at the input.
func TestNoEnterForWhatAPersonTypes(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	steps := recorded(t, "2.1.357", "typed-first")[:2] // the message stands there and stays
	keys, _ := printsRecorded(t, steps, "cat >> keys")
	_, sess, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", ClaudeTokenID: connected(t, r, "work"), Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("ann") })
	_, _ = new(Runtime).afterStart(sess, steps[1][0], func() error {
		_, _ = sess.Inject([]byte(steps[1][0]))
		go func() { _, _ = sess.Write([]byte("do not")) }() // it goes through when the message stands there
		return nil
	}, nil)
	want := steps[1][0] + "do not"
	for end := time.Now().Add(20 * time.Second); len(keys()) < len(want) && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
	}
	time.Sleep(3 * enterPause)
	if keys() != want {
		t.Errorf("the agent got %q, want %q and no Enter", keys(), want)
	}
}

// While a person has to answer, a shepherd gets no message: its Enter would choose
// what is marked. When it ends there, its loop ends too.
func TestAShepherdThatIsNotReadyGetsNothing(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	r.shepherdStartTime, r.otherStartTime = 0, 0
	keys, _ := printsRecorded(t, recorded(t, "2.1.357", "two-tool-servers")[:1], "stty min 0 time 20; cat >> keys") // it ends after 2 s without a key
	_, sess, err := r.Spawn(SpawnSpec{Name: "shepherd", AgentSlug: "claude-code", ClaudeTokenID: connected(t, r, "work"), Role: RoleShepherd, Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("shepherd") })
	loop := make(chan struct{})
	go func() { r.shepherdLoop(sess, "shepherd"); close(loop) }()
	select {
	case <-loop:
	case <-time.After(20 * time.Second):
		t.Error("the loop still runs")
	}
	if keys() != "" {
		t.Errorf("the shepherd got %q", keys())
	}
	for _, info := r.Get("shepherd"); info != nil; _, info = r.Get("shepherd") {
		time.Sleep(20 * time.Millisecond) // its end is still being written into the test's folder
	}
}

// An agent that is no claude-code gets its time, and nothing when it has ended.
func TestAwaitStartOfAnotherAgent(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	for command, want := range map[string]bool{"sleep 60": true, "exit 0": false} {
		r.otherStartTime = time.Second
		s, err := session.New("other", session.Spec{Command: []string{"/bin/sh", "-c", command}})
		if err != nil {
			t.Fatal(err)
		}
		if !want {
			r.otherStartTime = time.Minute
		}
		if got := r.AwaitStart(s, "other"); got != want {
			t.Errorf("%s: %v, want %v", command, got, want)
		}
		_ = s.Close()
	}
}
