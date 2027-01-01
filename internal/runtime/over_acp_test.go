package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/drive/drivetest"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/register"
)

const asMadeUp = "RUNTIME_TEST_MADE_UP"

// The test binary is also what carries a conversation, as the program of Agenity is, and the made-up program.
func init() {
	if os.Getenv(asMadeUp) != "" {
		os.Exit(drivetest.Run())
	}
	if len(os.Args) == 3 && os.Args[1] == SpeakACPCommand {
		code, err := drive.Carry(os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}
}

// spokenHouse is a work house whose Agenity talks with OpenCode.
type spokenHouse struct {
	*workHouse
	program string // where the made-up one keeps what is said
}

func newSpokenHouse(t *testing.T) *spokenHouse {
	t.Helper()
	h := &spokenHouse{workHouse: newWorkHouse(t), program: t.TempDir()}
	h.speaks(true)
	h.talks()
	h.before = h.talks
	h.freezes = func() func() { // the program dies with its Agenity, and so does what carries it
		var all []int
		h.r.spoken.mu.Lock()
		for _, o := range h.r.spoken.on {
			all = append(all, o.sess.PID())
		}
		h.r.spoken.mu.Unlock()
		for i := 0; i < len(all); i++ { // the carrier first: it would start the program again
			all = append(all, halts(t, all[i])...)
		}
		program := t.TempDir()
		ok(t, os.CopyFS(program, os.DirFS(h.program)))
		h.program = program
		h.speaks(true)
		return func() {
			for _, pid := range all {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	}
	return h
}

// halts stops a process where it is, and says whom it has started. Nobody else knows those: a program that begins just now has not said a word
// yet. One that nobody stops works on after the death of its Agenity, in a folder that the next one does not know.
func halts(t *testing.T, pid int) (started []int) {
	t.Helper()
	if pid <= 1 || syscall.Kill(pid, syscall.SIGSTOP) != nil {
		return nil // it has ended
	}
	threads := fmt.Sprintf("/proc/%d/task/*/", pid)
	until(t, "the process stands still", func() bool { // else it can start one more, and write one more line
		all, _ := filepath.Glob(threads + "status")
		return !slices.ContainsFunc(all, func(one string) bool {
			is, _ := os.ReadFile(one)
			_, state, _ := strings.Cut(string(is), "\nState:\t")
			return state != "" && !strings.ContainsAny(state[:1], "TtZX")
		})
	})
	all, _ := filepath.Glob(threads + "children")
	for _, one := range all {
		is, _ := os.ReadFile(one)
		for _, child := range strings.Fields(string(is)) {
			n, err := strconv.Atoi(child)
			ok(t, err)
			started = append(started, n)
		}
	}
	return started
}

func (h *spokenHouse) talks() {
	d := h.d
	h.r.TalkOverACP(Spoken{Log: h.store.Conversations(), Again: d.Again, Person: func(m a2a.Message) error {
		_, err := d.Deliver(context.Background(), m)
		return err
	}})
}

// speaks puts an OpenCode there that speaks ACP, or one of before that did not. In its terminal it is the one of the work house.
func (h *spokenHouse) speaks(acp bool) {
	h.t.Helper()
	program, _ := register.Current().Program("opencode")
	source, _ := sourceOf(program, "deepseek/deepseek-flash")
	exe, err := os.Executable()
	ok(h.t, err)
	speaks := `exec env ` + asMadeUp + `=1 ` + drivetest.Dir + `=` + h.program + `/"$CHEPHERD_AGENT_NAME" ` + exe
	if !acp {
		speaks = `echo "acp? I know no such word."; exit 1`
	}
	write(h.t, filepath.Join(h.bin, "opencode"), `#!/bin/sh
[ "$1" = acp ] && { mkdir -p `+h.program+`/"$CHEPHERD_AGENT_NAME"; `+speaks+`; }
sleep 0.3
echo ready
echo '`+readyWords(program, source)+`'
while read -r line; do
	printf '%s: %s\n' "$CHEPHERD_AGENT_NAME" "$line" >> `+h.bin+`/heard
done
`)
	ok(h.t, os.Chmod(filepath.Join(h.bin, "opencode"), 0o755))
}

func (h *spokenHouse) bob() *spoke {
	h.t.Helper()
	_, _, err := h.r.SpawnFor(h.as("lead"), SpawnSpec{Name: "bob", Team: "crew", Role: RoleWorker, Cwd: h.folder, AgentSlug: "opencode", StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-flash"}})
	ok(h.t, err)
	return h.open("bob")
}

// open waits until an agent takes messages over ACP.
func (h *spokenHouse) open(name string) (o *spoke) {
	h.t.Helper()
	until(h.t, name+" takes messages", func() bool {
		s, _ := h.r.Get(name)
		if s == nil {
			return false
		}
		o = h.r.overOf(s.ID)
		return o != nil && h.r.spoken.acp.Now(o.conv).Open
	})
	return o
}

// got are the messages as the program of an agent has got them.
func (h *spokenHouse) got(name string) (all []string) {
	files, _ := filepath.Glob(filepath.Join(h.program, name, "*.kept"))
	for _, f := range files {
		for _, k := range drivetest.KeptBy(f) {
			if k.Kind == "user" {
				all = append(all, k.Text)
			}
		}
	}
	return all
}

func (h *spokenHouse) ended(o *spoke, message string) {
	h.t.Helper()
	until(h.t, "the turn of "+message+" is over", func() bool {
		all, err := h.store.Conversations().Read(h.t.Context(), string(o.conv), 0, 100000)
		ok(h.t, err)
		return slices.ContainsFunc(all, func(e persistence.ConversationEvent) bool { return e.Kind == drive.TurnEnded && e.Turn == message })
	})
}

// wanted is the row of an agent as it is now. What the daemon changes in it later is not in there.
func (h *spokenHouse) wanted(name string) desired {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	d := *h.r.wantedLocked(name)
	if d.took != nil {
		t := *d.took
		d.took = &t
	}
	return d
}

// What an agent hears, that it works, that it is done and what it says at the end: all without a key typed
// and without a look at its screen.
func TestAnAgentThatIsSpokenWith(t *testing.T) {
	h := newSpokenHouse(t)
	o := h.bob()
	if d := h.wanted("bob"); !d.work.Turn.IsZero() {
		t.Error("it works before it was told anything")
	}
	id := h.says("lead", "bob", "say 3\ntool c1\nwait 1s\nsay 2", false)
	until(t, "it works", func() bool { return !h.wanted("bob").work.Turn.IsZero() })
	for _, info := range h.r.List() {
		if info.Name == "bob" && (info.IdleSeconds > 1 || info.Exited) {
			t.Errorf("in its turn it is still for %v seconds", info.IdleSeconds)
		}
	}
	h.ended(o, id)
	until(t, "Agenity knows that it is done", func() bool { d := h.wanted("bob"); return d.work.Turn.IsZero() && !d.over.IsZero() })
	if d := h.wanted("bob"); len(d.work.Unread) > 0 || d.worked.IsZero() {
		t.Errorf("it has read all and worked, and is %+v, worked %v", d.work, d.worked)
	}
	got := h.got("bob")
	if len(got) != 1 {
		t.Fatalf("it was told %q", got)
	}
	has(t, "bob", got[0], id, "from=lead", "send_to_session", "tool c1")
	if typed := h.heard("bob"); len(typed) > 0 {
		t.Errorf("something was typed for it: %q", typed)
	}
	until(t, "it stands on the screen", func() bool { return strings.Contains(string(o.sess.RingSnapshot()), "wörd2") })
	has(t, "who looks into its terminal", string(o.sess.RingSnapshot()), "takes messages", "lead", "say 3", "run c1", "wörd1")
	hasNot(t, "who looks into its terminal", string(o.sess.RingSnapshot()), "\x1e", `"jsonrpc"`, "agenity-message")
}

// The person writes in the terminal and not in the chat, and stops the agent with Esc.
func TestThePersonTypesToASpokenAgent(t *testing.T) {
	h := newSpokenHouse(t)
	o := h.bob()
	_, err := o.sess.Write([]byte("say 2x\x7f\n"))
	ok(t, err)
	_, err = o.sess.Write([]byte("still\r"))
	ok(t, err)
	until(t, "it has the message", func() bool { return len(h.got("bob")) == 1 })
	has(t, "bob", h.got("bob")[0], "from=operator", "say 2\nstill", "This is the person")
	until(t, "it works", o.works)
	_, err = o.sess.Write([]byte{0x1b})
	ok(t, err)
	until(t, "it has stopped", func() bool { return !o.works() })
	until(t, "Agenity knows it", func() bool { return h.wanted("bob").work.Turn.IsZero() })
	if d := h.wanted("bob"); d.work.Cut != nil {
		t.Errorf("who was stopped by the person is told to go on: %+v", d.work.Cut)
	}
}

// Agenity ends in the middle of a turn, with a message that waits. The next one goes on with the same
// conversation, the message comes once, and the agent is told once to go on.
func TestASpokenAgentGoesOnAfterARestart(t *testing.T) {
	for _, end := range []string{"killed", "told to stop"} {
		t.Run(end, func(t *testing.T) {
			h := newSpokenHouse(t)
			o := h.bob()
			first := h.says("lead", "bob", "say 5\nstill", false)
			until(t, "it says something", func() bool { return strings.Contains(string(o.sess.RingSnapshot()), "wörd4") })
			h.again(end)
			now := h.open("bob")
			if now.conv != o.conv {
				t.Errorf("the conversation is another one")
			}
			second := h.says("lead", "bob", "say 6", false)
			h.ended(now, second)
			until(t, "it was told to go on", func() bool { return slices.Contains(h.names(), "bob") })
			until(t, "it has heard that", func() bool { return len(h.got("bob")) == 3 })
			until(t, "it is done", func() bool { return !now.works() })
			got := h.got("bob")
			for id, n := range map[string]int{first: 1, second: 1, "from=Agenity": 1} {
				if c := strings.Count(strings.Join(got, "\n"), id); c != n {
					t.Errorf("%s came %d times in %q", id, c, got)
				}
			}
			for _, info := range h.r.List() {
				if info.Name == "bob" && (!info.Resumed || info.Note != "") {
					t.Errorf("it goes on, and the list says %v, %q", info.Resumed, info.Note)
				}
			}
			if files, _ := filepath.Glob(filepath.Join(h.program, "bob", "*.kept")); len(files) != 1 {
				t.Errorf("the program has %d conversations", len(files))
			}
			has(t, "who looks into its terminal", string(now.sess.RingSnapshot()), "wörd4", "wörd5") // what was said before stands there
		})
	}
}

// An order waits behind another one when Agenity ends. The driver gives it once the agent is back, so what Agenity tells it
// afterwards does not say it once more: the agent would do it twice.
func TestAnOrderThatWaitedIsNotQuotedAgain(t *testing.T) {
	for _, end := range []string{"killed", "told to stop"} {
		t.Run(end, func(t *testing.T) {
			h := newSpokenHouse(t)
			o := h.bob()
			h.says("lead", "bob", "say 5\nstill", false)
			until(t, "it says something", func() bool { return strings.Contains(string(o.sess.RingSnapshot()), "wörd4") })
			second := h.says("lead", "bob", "say 6", false)
			h.again(end)
			now := h.open("bob")
			h.ended(now, second)
			told := ""
			until(t, "it was told to go on", func() bool {
				for _, m := range h.got("bob") {
					if strings.Contains(m, "from=Agenity") {
						told = m
					}
				}
				return told != ""
			})
			has(t, "bob", told, "## A newer order", "say 5")
			hasNot(t, "bob", told, "say 6", second)

			until(t, "it has nothing to do", now.rests)
			last := now.noted.Load()
			now.noted.Store(last - 1) // as if Agenity had not come to the last thing yet
			if now.rests() {
				t.Error("it counts as at rest, and Agenity has not noted all that it did")
			}
			now.noted.Store(last)
		})
	}
}

// Its program dies on its own.
func TestTheProgramOfASpokenAgentDies(t *testing.T) {
	h := newSpokenHouse(t)
	o := h.bob()
	id := h.says("lead", "bob", "say 3\ndie", false)
	h.ended(o, id)
	until(t, "it was told to go on", func() bool { return slices.Contains(h.names(), "bob") })
	until(t, "it has heard that", func() bool { return len(h.got("bob")) == 2 })
	has(t, "bob", h.got("bob")[1], "## Your last order", "say 3") // it was cut off in that, so it is no newer one
	hasNot(t, "bob", h.got("bob")[1], "## A newer order")
	if now, _ := h.r.Get("bob"); now != o.sess {
		t.Error("the agent was started anew, and only its program had ended")
	}
}

// An update of the program, or another one of that name, does not know the protocol: the agent works
// in its terminal as before, and has its message.
func TestAProgramThatDoesNotSpeak(t *testing.T) {
	h := newSpokenHouse(t)
	h.speaks(false)
	_, _, err := h.r.SpawnFor(h.as("lead"), SpawnSpec{Name: "bob", Team: "crew", Role: RoleWorker, Cwd: h.folder, AgentSlug: "opencode", StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-flash"}})
	ok(t, err)
	var id string
	until(t, "it takes a message", func() bool { // while it is started anew the sender hears that it is to try again
		task, err := h.d.Deliver(t.Context(), a2a.Message{Role: "user", Kind: "message", From: "lead", ContextID: "bob", Parts: []a2a.Part{{Kind: "text", Text: "Read the old code."}}})
		if err == nil {
			id = task.ID
		} else if !errors.Is(err, ErrBusy) {
			t.Fatal(err)
		}
		return err == nil
	})
	h.listens("bob")
	until(t, "it has the message in its terminal", func() bool { return strings.Contains(strings.Join(h.heard("bob"), "\n"), id) })
	s, _ := h.r.Get("bob")
	if h.r.overOf(s.ID) != nil {
		t.Error("it is still spoken with")
	}
	time.Sleep(500 * time.Millisecond)
	if all := h.heard("bob"); len(all) != 1 {
		t.Errorf("the message came %d times: %q", len(all), all)
	}
}

// Why there is no answer stands beside the agent, and is gone with the next answer.
func TestASpokenAgentWithoutAnAnswer(t *testing.T) {
	h := newSpokenHouse(t)
	h.bob()
	halt := func() string {
		for _, info := range h.r.List() {
			if info.Name == "bob" && info.Halt != nil {
				return string(info.Halt.Kind)
			}
		}
		return ""
	}
	h.says("lead", "bob", "broke Insufficient balance", false)
	until(t, "the page says that the plan is used up", func() bool { return halt() == string(HaltPlan) })
	h.says("lead", "bob", "say 2", false)
	until(t, "that is over", func() bool { return halt() == "" })
}

// Words of Agenity itself come the same way, and are no message of somebody.
func TestAgenityHasAWordWithASpokenAgent(t *testing.T) {
	h := newSpokenHouse(t)
	h.bob()
	h.says("lead", "bob", "say 1", true)
	before := h.wanted("bob")
	ok(t, h.r.PokePrompt(itDoes, "bob", "say 1"))
	until(t, "it has heard that", func() bool { return len(h.got("bob")) == 2 })
	has(t, "bob", h.got("bob")[1], "updated working instructions")
	if after := h.wanted("bob"); after.wish != before.wish {
		t.Errorf("that counts as a message of somebody: %+v, and before %+v", after.wish, before.wish)
	}
	if typed := h.heard("bob"); len(typed) > 0 {
		t.Errorf("something was typed for it: %q", typed)
	}
}

func TestAProgramInItsTerminal(t *testing.T) {
	var said []string
	stopped := 0
	got := make(chan string, 10)
	stops := make(chan struct{}, 10)
	v := newView(nil, func(_, text string, _ bool) { got <- text }, func() { stops <- struct{}{} })
	read := func() string {
		v.mu.Lock()
		defer v.mu.Unlock()
		text := string(v.out)
		v.out = nil
		return text
	}
	types := func(parts ...string) {
		for _, p := range parts {
			if _, err := v.Write([]byte(p)); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(20 * time.Millisecond)
		for len(got) > 0 {
			said = append(said, <-got)
		}
		for len(stops) > 0 {
			<-stops
			stopped++
		}
	}
	wants := func(texts ...string) {
		t.Helper()
		if !slices.Equal(said, texts) {
			t.Errorf("it was told %q, want %q", said, texts)
		}
		said = nil
	}
	types("Grü", "\xc3", "\x9f dich\r") // a sign in two pieces
	wants("Grüß dich")
	types("one\ntwo\r", "\r", "  \r")
	wants("one\ntwo")
	types("wrong\x15right\x1b[D\x1b[200~ a\r\nb \x1b[20", "1~c\r")
	wants("right a\nb c")
	types("\x1b[200~all in one\x1b[201~\r")
	wants("all in one")
	if stopped > 0 {
		t.Error("a key of another kind has stopped it")
	}
	types("abc\x03")
	if stopped > 0 {
		t.Error("Ctrl-C stops the agent, and only the line was meant")
	}
	types("\x03", "\x1b")
	if wants(); stopped != 2 {
		t.Errorf("it was stopped %d times, want 2", stopped)
	}
	read()

	// What comes in while somebody types does not cut the line in two.
	event := func(kind, about, text string) drive.Event { return drive.Event{Kind: kind, About: about, Text: text} }
	types("half a l")
	v.tells(event(drive.Said, "m1", "The first line.\nAnd half "))
	if text := read(); !strings.Contains(text, "The first line.") || strings.Contains(text, "And half") || !strings.HasSuffix(text, "› half a l") {
		t.Errorf("while somebody types there stands %q", text)
	}
	types("ine\r")
	if text := read(); !strings.Contains(text, "And half ") {
		t.Errorf("then there stands %q", text)
	}
	wants("half a line")

	// An agent repeats what it has read. A terminal does not do what stands there.
	v.tells(event(drive.Said, "m2", "\x1b]0;evil\x07\x1b[2Jclean\u009b"))
	if text := read(); strings.Contains(text, "\x1b") || strings.Contains(text, "\x07") || strings.Contains(text, "\u009b") || !strings.Contains(text, "clean") {
		t.Errorf("a terminal gets %q", text)
	}

	// A call that was cut off did not work, and nobody has said why.
	for why, line := range map[string]string{"": "did not work" + normal, "no such file": "did not work: no such file" + normal} {
		if v.tells(event(drive.ToolEnded, "c1", why)); !strings.Contains(read(), line) {
			t.Errorf("a call that ended with %q is not %q", why, line)
		}
	}
}

// Two work in one folder, and the one that Agenity talks with ends its step first. It has said so, and nobody can say then whose the files are,
// so it is looked at when the other one is still.
func TestAStepOfASpokenAgentThatEndsBesideAnotherOne(t *testing.T) {
	old := stillFor
	stillFor = 500 * time.Millisecond
	t.Cleanup(func() { stillFor = old })
	h := newSpokenHouse(t)
	h.r.HoldMethod(t.Context(), func(context.Context, string, time.Time, map[int]bool) (bool, error) { return false, nil })
	in := t.TempDir() // without their lead: beside it the step would be the lead's
	git(t, in, "init", "-q", "-b", "main")
	for _, spec := range []SpawnSpec{
		{Name: "bob", AgentSlug: "opencode", StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-flash"}},
		{Name: "beside", AgentSlug: "sovereign-shell", AgentArgs: []string{"-c", "while :; do echo at work; sleep 0.1; done"}},
	} {
		spec.Team, spec.Role, spec.Cwd, spec.ByPerson = "crew", RoleWorker, in, true
		_, _, err := h.r.Spawn(spec)
		ok(t, err)
	}
	o := h.open("bob")
	t.Cleanup(func() { _ = h.r.Stop("beside") })
	until(t, "the other one works", func() bool { sess, _ := h.r.Get("beside"); return sess != nil && len(sess.RingSnapshot()) > 0 })
	missing := func() int {
		return strings.Count(strings.Join(h.got("bob"), "\n"), "This is Agenity, not the person")
	}
	before := missing()
	id := h.says("lead", "bob", "say 3\nwait 1s", false)
	write(t, filepath.Join(in, "index.html"), "x")
	late := time.Now().Add(2 * time.Second) // the look counts in seconds
	ok(t, os.Chtimes(filepath.Join(in, "index.html"), late, late))
	h.ended(o, id)
	h.isDone(o)
	h.r.looksAtSteps(t.Context())
	if d := h.wanted("bob"); !d.unlooked || missing() != before {
		t.Fatalf("the files can be of the other one, and it is told %q (waits: %v)", h.got("bob"), d.unlooked)
	}
	ok(t, h.r.Stop("beside"))
	until(t, "it hears what is missing", func() bool { h.r.looksAtSteps(t.Context()); return missing() > before })
}
