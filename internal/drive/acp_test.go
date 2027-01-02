package drive

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"

	"github.com/agenity-org/agenity/internal/drive/drivetest"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// terminal runs a carrier with a made-up program in a real terminal. An Agenity can come and go in
// front of it.
type terminal struct {
	f    *os.File
	cmd  *exec.Cmd
	done chan struct{}

	mu   sync.Mutex
	to   *near
	harm func([]byte) []byte // what the line does to a piece
	far  bool                // it says all once more to each Agenity that comes, as one on another computer does
	all  []byte
}

// near is the end of the terminal at which an Agenity sits.
type near struct {
	t      *terminal
	before *bytes.Reader
	r      *io.PipeReader
	w      *io.PipeWriter
}

func (n *near) Read(b []byte) (int, error) {
	if n.before.Len() > 0 {
		return n.before.Read(b)
	}
	return n.r.Read(b)
}
func (n *near) Write(b []byte) (int, error) { return n.t.f.Write(b) }
func (n *near) Close() error                { n.t.cut(); return nil }

func startTerminal(t testing.TB, dir string, env ...string) *terminal {
	t.Helper()
	cmd := exec.Command(os.Args[0], filepath.Join(dir, "lines"), os.Args[0])
	cmd.Env = append(append(os.Environ(), testAs+"=carrier", drivetest.Dir+"="+dir), env...)
	f, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	term := &terminal{f: f, cmd: cmd, done: make(chan struct{})}
	go func() {
		defer close(term.done)
		b := make([]byte, 32<<10)
		for {
			n, err := f.Read(b)
			term.mu.Lock()
			to, piece := term.to, b[:n]
			if term.harm != nil {
				piece = term.harm(slices.Clone(piece))
			}
			term.all = append(term.all, piece...)
			term.mu.Unlock()
			if to != nil && len(piece) > 0 {
				_, _ = to.w.Write(piece) // it fails when that Agenity has gone, and then this piece is lost
			}
			if err != nil {
				term.cut()
				_ = cmd.Wait()
				return
			}
		}
	}()
	t.Cleanup(term.end)
	return term
}

func (t *terminal) attach() *near {
	r, w := io.Pipe()
	t.mu.Lock()
	defer t.mu.Unlock()
	n := &near{t: t, before: bytes.NewReader(nil), r: r, w: w}
	if t.far {
		n.before = bytes.NewReader(slices.Clone(t.all))
	}
	t.to = n
	return n
}

// cut takes the Agenity away that sits here now.
func (t *terminal) cut() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.to != nil {
		_ = t.to.w.Close()
		_ = t.to.r.Close()
		t.to = nil
	}
}

func (t *terminal) end() {
	_ = t.cmd.Process.Kill()
	t.cut() // whoever sits here may have stopped to read, and the last piece would wait for that for ever
	<-t.done
	_ = t.f.Close()
}

// mortal is the log as one Agenity sees it. When that dies, it dies before it stores something, or
// right after that.
type mortal struct {
	persistence.ConversationRepository
	dead  atomic.Bool
	after atomic.Bool
	fails atomic.Int32
}

func (m *mortal) Append(ctx context.Context, id string, state []byte, events []persistence.ConversationEvent) ([]persistence.ConversationEvent, error) {
	if m.fails.Add(-1) >= 0 {
		return nil, errors.New("the disk is full")
	}
	if m.dead.Load() && !m.after.Swap(false) {
		return nil, errors.New("sql: database is closed")
	}
	added, err := m.ConversationRepository.Append(ctx, id, state, events)
	if m.dead.Load() {
		return nil, errors.New("sql: database is closed")
	}
	return added, err
}

type rig struct {
	testing.TB
	dir  string
	env  []string
	log  persistence.ConversationRepository
	term *terminal
	acp  *ACP
	sees *mortal
	id   Conversation
	spec func(*Spec)
}

func newRig(t testing.TB, spec func(*Spec), env ...string) *rig {
	t.Helper()
	db, err := sqlite.NewStore(context.Background(), filepath.Join(t.TempDir(), "agenity.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	r := &rig{TB: t, dir: t.TempDir(), env: env, log: db.Conversations(), spec: spec}
	t.Cleanup(func() { // the end of the terminal is an event too, and it has to be in the log before that closes and its folder goes
		if r.acp != nil {
			select {
			case <-r.acp.Done(r.id):
			case <-time.After(10 * time.Second):
			}
		}
	})
	r.term = startTerminal(t, r.dir, env...)
	r.comes()
	return r
}

// comes starts an Agenity in front of the terminal.
func (r *rig) comes() {
	r.Helper()
	r.sees = &mortal{ConversationRepository: r.log}
	r.acp = NewACP(r.sees)
	s := Spec{ID: r.id, Agent: "nova", Program: "made", Dir: "/work", Line: r.term.attach(),
		Rule: func(d AsksData) (Answer, bool) { return AllowOnce(d, "it is its own box") }}
	if r.spec != nil {
		r.spec(&s)
	}
	id, err := r.acp.Open(context.Background(), s)
	if err != nil {
		r.Fatal(err)
	}
	r.id = id
}

// goes ends it, in the middle of whatever it does.
func (r *rig) goes(after bool) {
	r.sees.after.Store(after)
	r.sees.dead.Store(true)
	r.term.cut()
	select {
	case <-r.acp.Done(r.id):
	case <-time.After(20 * time.Second):
		r.Fatal("the conversation does not end with its Agenity")
	}
}

func (r *rig) tell(id string, does ...string) {
	r.Helper()
	if err := r.acp.Send(context.Background(), r.id, Message{ID: id, From: "operator", Text: "message " + id + "\n" + strings.Join(does, "\n")}); err != nil {
		r.Fatal(err)
	}
}

func (r *rig) all() (all []Event) {
	r.Helper()
	for after := int64(0); ; after = all[len(all)-1].N {
		rows, err := r.log.Read(context.Background(), string(r.id), after, 1000)
		if err != nil {
			r.Fatal(err)
		}
		if len(rows) == 0 {
			return all
		}
		for _, row := range rows {
			all = append(all, fromRow(row))
		}
	}
}

// until waits for the first event that fits.
func (r *rig) until(what string, fits func(Event) bool) Event {
	r.Helper()
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	events, err := r.acp.Events(ctx, r.id, 0)
	if err != nil {
		r.Fatal(err)
	}
	for e := range events {
		if fits(e) {
			return e
		}
	}
	r.Fatalf("it did not come: %s. This is what came:\n%s", what, show(r.all()))
	return Event{}
}

func is(kind, about string) func(Event) bool {
	return func(e Event) bool { return e.Kind == kind && (about == "" || e.About == about) }
}

func (r *rig) ended(id string) (reason string) {
	r.Helper()
	var d EndedData
	r.until("the end of the turn "+id, is(TurnEnded, id)).Read(&d)
	return d.Reason
}

// answered waits until the program has answered a message, in a turn of its own or in the one that it went into.
func (r *rig) answered(id string) {
	r.Helper()
	r.until("the answer to "+id, func(e Event) bool { return e.About == id && (e.Kind == TurnEnded || e.Kind == WasRead) })
}

func show(all []Event) string {
	var b strings.Builder
	if len(all) > 40 {
		fmt.Fprintf(&b, "(%d events before these)\n", len(all)-40)
		all = all[len(all)-40:]
	}
	for _, e := range all {
		fmt.Fprintf(&b, "%4d %-11s %-30s turn=%-10s %.80q %.120s\n", e.N, e.Kind, e.About, e.Turn, e.Text, e.Data)
	}
	return b.String()
}

func kinds(all []Event) (is []string) {
	for _, e := range all {
		is = append(is, e.Kind)
	}
	return is
}

func only(all []Event, kind string) (is []Event) {
	for _, e := range all {
		if e.Kind == kind {
			is = append(is, e)
		}
	}
	return is
}

func texts(all []Event, kind string) map[string]string {
	is := map[string]string{}
	for _, e := range only(all, kind) {
		is[e.About] += e.Text
	}
	return is
}

func (r *rig) pid() int {
	r.Helper()
	b, _ := os.ReadFile(filepath.Join(r.dir, "pid"))
	pid, _ := strconv.Atoi(string(b))
	return pid
}

func TestATurn(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "think 3", "say 4", "tool c1", "ask c2", "say 2")
	if got := r.ended("m1"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	all := r.all()
	want := []string{Told, Opened, TurnBegan, Thought, Said, ToolBegan, ToolEnded, Asks, Answered, ToolBegan, ToolEnded, Said, Used, TurnEnded}
	got := slices.Compact(kinds(all))
	if i, j := slices.Index(got, Told), slices.Index(got, Opened); i > j { // whichever was first
		got[i], got[j] = got[j], got[i]
	}
	if !slices.Equal(got, want) {
		t.Errorf("events\n got %v\nwant %v\n%s", got, want, show(all))
	}
	last := all[len(all)-1]
	if last.Text != "wörd0 wörd1 " {
		t.Errorf("the last words are %q", last.Text)
	}
	if last.Who.Agent != "nova" || last.Who.Version != "7.7" || last.Who.Model != "made/one" {
		t.Errorf("who: %+v", last.Who)
	}
	var used UsedData
	if only(all, Used)[0].Read(&used); used.In != 100 || used.Out != 20 {
		t.Errorf("used: %+v", used)
	}
	for _, e := range all[1:] {
		if e.Turn != "m1" && e.Kind != Opened && e.Kind != Told {
			t.Errorf("%s belongs to the turn %q", e.Kind, e.Turn)
		}
	}
	if end := only(all, ToolEnded)[0]; !strings.HasPrefix(end.Text, "out of c1@") {
		t.Errorf("what came out: %q", end.Text)
	}
	if r.acp.Now(r.id).Turn {
		t.Error("it still counts as at work")
	}
}

func TestItDiesInATurn(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "say 30", "tool c1", "die")
	r.tell("m2", "say 3")
	if got := r.ended("m1"); got != Cut && got != Done {
		t.Errorf("the turn ended with %q", got)
	}
	r.answered("m2")
	r.same()
}

// same compares the log with what the program has kept.
func (r *rig) same() {
	r.Helper()
	all := r.all()
	bad := func(says string, args ...any) {
		r.Helper()
		r.Errorf(says, args...)
	}
	ids := map[string]bool{}
	for i, e := range all {
		if e.N != int64(i+1) {
			bad("the number %d comes after %d", e.N, i)
		}
		if ids[e.ID] {
			bad("%s is there twice", e.ID)
		}
		ids[e.ID] = true
	}
	kept := r.kept()
	said, thought := texts(all, Said), texts(all, Thought)
	began, ended, own := map[string]int{}, map[string]int{}, map[string]string{}
	for _, e := range only(all, ToolBegan) {
		began[e.About]++
		var d ToolData
		if e.Read(&d); len(d.Paths) == 1 {
			own[e.About] = d.Paths[0]
		}
	}
	for _, e := range only(all, ToolEnded) {
		ended[e.About]++
	}
	tools, saids, thoughts := map[string]int{}, 0, 0
	for _, k := range kept {
		switch k.Kind {
		case "said", "thought":
			in := said
			if k.Kind == "thought" {
				in = thought
				thoughts++
			} else {
				saids++
			}
			if in[k.ID] != k.Text {
				bad("%s\n in the log %q\n it said    %q", k.ID, in[k.ID], k.Text)
			}
		case "tool":
			id, _, _ := strings.Cut(k.ID, "@")
			tools[id]++
			about := aboutCall(id, tools[id])
			if began[about] != 1 || ended[about] != 1 {
				bad("the call %s (%s) began %d times and ended %d times", about, k.ID, began[about], ended[about])
			} else if own[about] != k.ID {
				r.Fatalf("the call %s is %s in the log, and the program made %s then\n%s", about, own[about], k.ID, around(all, kept, about, k.ID))
			}
		}
	}
	if len(said) != saids || len(thought) != thoughts {
		bad("the log has %d answers and %d thoughts, the program said %d and %d", len(said), len(thought), saids, thoughts)
	}
	r.heard(kept, all)
	calls := 0
	for _, n := range tools {
		calls += n
	}
	if len(began) != calls || len(ended) != calls {
		bad("%d calls began and %d ended, and there were %d", len(began), len(ended), calls)
	}
}

// around is what stands in the log, and in what the program has kept, around something.
func around(all []Event, kept []drivetest.Kept, about, id string) string {
	const lines = 14
	var b strings.Builder
	i := max(slices.IndexFunc(all, func(e Event) bool { return e.About == about }), 0)
	b.WriteString("the log:\n" + show(all[max(i-lines, 0):min(i+lines, len(all))]) + "the program:\n")
	i = max(slices.IndexFunc(kept, func(k drivetest.Kept) bool { return k.ID == id || nameOf(k.Text) == id }), 0)
	for _, k := range kept[max(i-lines, 0):min(i+lines, len(kept))] {
		fmt.Fprintf(&b, "     %-8s %-45s %-10s %.60q\n", k.Kind, k.ID, k.Over, k.Text)
	}
	return b.String()
}

// The proof that nothing is lost and nothing comes twice: the program, the carrier or Agenity dies, or somebody
// ends the turn, at any moment, a hundred times, and at the end the log says what the program said.
func TestAHundredDeaths(t *testing.T) {
	deaths := 100
	if testing.Short() {
		deaths = 15
	}
	seed := uint64(time.Now().UnixNano())
	if s, err := strconv.ParseUint(os.Getenv("DRIVE_TEST_SEED"), 10, 64); err == nil {
		seed = s
	}
	t.Logf("DRIVE_TEST_SEED=%d", seed)
	by := rand.New(rand.NewPCG(seed, 1))
	r := newRig(t, nil)
	far := by.IntN(2) == 0
	r.term.far = far
	n := 0
	tells := func() {
		n++
		r.tell("m"+strconv.Itoa(n), "think 4", "say 25", "tool c1", "say 10", "ask c2", "tool c1", "say 15")
	}
	how := map[string]int{}
	for range deaths {
		tells()
		if by.IntN(3) == 0 {
			tells()
		}
		time.Sleep(time.Duration(by.IntN(90_000)) * time.Microsecond)
		switch by.IntN(5) {
		case 0, 1:
			if pid := r.pid(); pid > 0 {
				how["program"]++
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		case 2: // the computer of the agent, with all in it
			how["carrier"]++
			r.term.end()
			<-r.acp.Done(r.id)
			r.term = startTerminal(t, r.dir, r.env...)
			r.term.far = far
			r.comes()
		case 3:
			how["Agenity"]++
			r.goes(by.IntN(2) == 0)
			time.Sleep(time.Duration(by.IntN(60_000)) * time.Microsecond) // the program works on
			r.comes()
		case 4:
			how["Esc"]++
			if err := r.acp.Cancel(context.Background(), r.id); err != nil {
				t.Fatal(err)
			}
		}
	}
	tells()
	// The rest is the work of more than a hundred messages. On a full computer it takes minutes, but something new comes all the time.
	over, last := map[string]bool{}, time.Now()
	for after := int64(0); len(over) < n; {
		rows, err := r.log.Read(context.Background(), string(r.id), after, 1000)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			e := fromRow(row)
			if after = e.N; e.Kind == TurnEnded || e.Kind == SteeredNow {
				over[e.About] = true
			}
		}
		switch {
		case len(rows) > 0:
			last = time.Now()
		case time.Since(last) > 60*time.Second:
			t.Fatalf("%d of %d messages came to an end, and nothing new comes\n%s", len(over), n, show(r.all()))
		default:
			time.Sleep(50 * time.Millisecond)
		}
	}
	cut := len(slices.DeleteFunc(only(r.all(), TurnEnded), func(e Event) bool { return !strings.Contains(string(e.Data), Cut) }))
	r.quiet()
	r.same()
	t.Logf("%v deaths, %d messages, %d turns were cut, %d events, far: %v", how, n, cut, len(r.all()), far)
	if cut == 0 {
		t.Error("no death was in a turn, so this proves nothing")
	}
}

// quiet waits until nothing runs any more.
func (r *rig) quiet() {
	r.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if r.rests() {
			before := len(r.all())
			time.Sleep(300 * time.Millisecond)
			if r.rests() && len(r.all()) == before {
				return
			}
		}
	}
	r.Fatalf("a turn still runs: %+v\n%s", r.acp.Now(r.id), show(r.all()))
}

func (r *rig) rests() bool {
	now := r.acp.Now(r.id)
	return now.Open && !now.Turn && now.Waits == 0
}

func TestAgenityDiesInAReplay(t *testing.T) {
	r := newRig(t, nil, drivetest.Plain+"=hurry")
	r.tell("m1", "say 5", "tool c1", "say 5", "unsent 4", "die")
	r.until("the death", func(e Event) bool { return e.Kind == Noted && strings.HasPrefix(e.ID, "ended:") })
	time.Sleep(350 * time.Millisecond) // it says the message and the first answer again
	r.goes(true)
	r.comes()
	if got := r.ended("m1"); got != Cut {
		t.Errorf("it ended with %q", got)
	}
	r.same()
}

// The program forgets a call that it has said. The next one with the same ID is another one, now
// and after each later death.
func TestItForgetsACall(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "tool c1", "unkept c1")
	r.ended("m1")
	for i, m := range []string{"m2", "m3", "m4"} {
		r.tell(m, "tool c1", "die")
		if got := r.ended(m); got != Cut {
			t.Errorf("%s ended with %q", m, got)
		}
		r.quiet()
		var calls []string
		for _, e := range only(r.all(), ToolEnded) {
			calls = append(calls, fmt.Sprint(e.About, " ", strings.Contains(string(e.Data), `"ok":true`)))
		}
		want := []string{"c1 true", "c1#2 false", "c1#3 true", "c1#4 true", "c1#5 true"}[:3+i]
		if !slices.Equal(calls, want) {
			t.Fatalf("after %s the calls are %v, not %v", m, calls, want)
		}
	}
}

func TestADeathWithAMessageInTheTurn(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "say 3", "gets 2", "die")
	r.until("the first words", is(Said, ""))
	r.tell("m2", "say 4")
	r.tell("m3", "say 5")
	r.ended("m1")
	r.quiet()
	r.same()
}

func TestAMessageGoesIntoTheTurn(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "say 3", "gets 1", "say 2")
	r.until("the first words", is(Said, ""))
	r.tell("m2", "say 4")
	r.tell("m2", "say 4") // the same one once more
	if got := r.ended("m1"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	r.quiet()
	all := r.all()
	if got := only(all, SteeredNow); len(got) != 1 || got[0].About != "m2" || got[0].Turn != "m1" {
		t.Errorf("it went into the turn: %+v", got)
	}
	if got := only(all, TurnEnded); len(got) != 1 {
		t.Errorf("%d turns ended", len(got))
	}
	r.same()
}

func TestWithoutThatItIsTheNextTurn(t *testing.T) {
	r := newRig(t, nil, drivetest.Plain+"=steer")
	r.tell("m1", "wait 200ms", "say 2")
	r.tell("m2", "say 4")
	r.ended("m2")
	if err := r.acp.Steer(context.Background(), r.id, Message{ID: "m3", Text: "x"}); !errors.Is(err, ErrNotOffered) {
		t.Errorf("into a turn: %v", err)
	}
	all := r.all()
	if got := only(all, TurnEnded); len(got) != 2 || got[0].About != "m1" || got[1].About != "m2" {
		t.Errorf("turns:\n%s", show(all))
	}
	r.same()
}

func TestSomebodyEndsATurn(t *testing.T) {
	r := newRig(t, func(s *Spec) { s.Rule = nil })
	r.tell("m1", "say 2", "ask c1", "still")
	r.until("the question", is(Asks, ""))
	if err := r.acp.Cancel(context.Background(), r.id); err != nil {
		t.Fatal(err)
	}
	if got := r.ended("m1"); got != Cancelled {
		t.Errorf("it ended with %q", got)
	}
	r.tell("m2", "say 1")
	if got := r.ended("m2"); got != Done {
		t.Errorf("the next one ended with %q", got)
	}
}

func TestAQuestionIsAnsweredOnce(t *testing.T) {
	r := newRig(t, func(s *Spec) { s.Rule = nil })
	r.tell("m1", "ask c1", "say 2")
	asks := r.until("the question", is(Asks, ""))
	if asks.Text != "run c1" {
		t.Errorf("it asks for %q", asks.Text)
	}
	key := strings.TrimPrefix(asks.ID, "asks:")
	ctx := context.Background()
	if err := r.acp.Answer(ctx, r.id, key, Answer{Option: "forever"}); err == nil {
		t.Error("it took an answer that it does not offer")
	}
	if err := r.acp.Answer(ctx, r.id, key, Answer{Option: "once", By: "ada", Why: "yes"}); err != nil {
		t.Error(err)
	}
	if err := r.acp.Answer(ctx, r.id, key, Answer{Option: "reject", By: "ada"}); err == nil {
		t.Error("it took a second answer")
	}
	r.ended("m1")
	all := r.all()
	if a, q := only(all, Answered), only(all, Asks); len(a) != 1 || len(q) != 1 {
		t.Errorf("%d questions and %d answers", len(q), len(a))
	}
	if end := only(all, ToolEnded); len(end) != 1 || !strings.Contains(string(end[0].Data), `"ok":true`) {
		t.Errorf("the call: %+v", end)
	}
}

func TestAQuestionWaitsWhileAgenityIsAway(t *testing.T) {
	r := newRig(t, func(s *Spec) { s.Rule = nil })
	r.tell("m1", "ask c1", "say 2")
	asks := r.until("the question", is(Asks, ""))
	r.goes(false)
	r.comes()
	if err := r.acp.Answer(context.Background(), r.id, strings.TrimPrefix(asks.ID, "asks:"), Answer{Option: "once", By: "ada"}); err != nil {
		t.Fatal(err)
	}
	if got := r.ended("m1"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	r.same()
}

// Agenity ends while a call waits for its answer. The next call with the same ID is another one.
func TestACallWaitsWhileAgenityIsAway(t *testing.T) {
	r := newRig(t, func(s *Spec) { s.Rule = nil })
	r.tell("m1", "tool c1", "ask c1", "tool c1", "say 2")
	asks := r.until("the question", is(Asks, ""))
	r.goes(false)
	r.comes()
	if err := r.acp.Answer(context.Background(), r.id, strings.TrimPrefix(asks.ID, "asks:"), Answer{Option: "once", By: "ada"}); err != nil {
		t.Fatal(err)
	}
	if got := r.ended("m1"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	r.same()
}

// An agent on another computer works on while there is no Agenity. Nobody can answer it then, so
// the carrier does, and the log says so afterwards.
func TestItWorksOnAlone(t *testing.T) {
	r := newRig(t, func(s *Spec) { s.Rule = nil }, testAlone+"=300ms")
	r.tell("m1", "wait 200ms", "ask c1", "ask c2", "say 2")
	r.until("that it begins", is(TurnBegan, "m1"))
	r.goes(false)
	time.Sleep(1500 * time.Millisecond)
	r.comes()
	if got := r.ended("m1"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	answers := only(r.all(), Answered)
	if len(answers) != 2 || !strings.Contains(string(answers[0].Data), "Agenity was away") {
		t.Errorf("answers: %+v", answers)
	}
	r.same()
}

func TestAPersonHasTime(t *testing.T) {
	r := newRig(t, func(s *Spec) { s.Rule = nil })
	r.tell("m1", "ask c1")
	asks := r.until("the question", is(Asks, ""))
	time.Sleep(700 * time.Millisecond)
	if n := len(only(r.all(), Answered)); n > 0 {
		t.Fatal("somebody answered for the person")
	}
	if err := r.acp.Answer(context.Background(), r.id, strings.TrimPrefix(asks.ID, "asks:"), Answer{Option: "reject", By: "ada"}); err != nil {
		t.Fatal(err)
	}
	r.ended("m1")
	if end := only(r.all(), ToolEnded); len(end) != 1 || strings.Contains(string(end[0].Data), `"ok":true`) {
		t.Errorf("the call: %+v", end)
	}
}

func TestItSaysThingsTwice(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "twice", "say 2", "tool c1", "tool c1", "ask c1")
	r.tell("m2", "twice", "tool c1")
	r.until("the end of all", func(e Event) bool { return e.Kind == TurnEnded })
	r.quiet()
	all := r.all()
	var calls []string
	for _, e := range only(all, ToolBegan) {
		calls = append(calls, e.About)
	}
	if want := []string{"c1", "c1#2", "c1#3", "c1#4"}; !slices.Equal(calls, want) {
		t.Errorf("the calls are %v, not %v", calls, want)
	}
	r.same()
}

func TestRubbish(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "rubbish", "say 2", "nameless some", "nameless  thing")
	if got := r.ended("m1"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	all := r.all()
	if len(only(all, Noted)) < 2 {
		t.Errorf("nothing says what came:\n%s", show(all))
	}
	if got := only(all, TurnEnded)[0].Text; got != "some thing" {
		t.Errorf("the last words are %q", got)
	}
}

func TestAHundredMegabytes(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "big 100", "say 2")
	if got := r.ended("m1"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	noted := only(r.all(), Noted)
	if len(noted) != 1 || !strings.Contains(noted[0].Text, "10485") || len(noted[0].Text) > 1000 {
		t.Errorf("what came: %.300v", noted)
	}
	files, _ := filepath.Glob(filepath.Join(r.dir, "lines", "*"))
	for _, f := range files {
		if i, err := os.Stat(f); err == nil && i.Size() > mostLine {
			t.Errorf("%s has %d bytes", f, i.Size())
		}
	}
	r.same()
}

func TestManyPiecesInASmallWindow(t *testing.T) {
	r := newRig(t, nil, testWindow+"=2000")
	r.tell("m1", "say 1500", "tool c1", "say 1500")
	r.ended("m1")
	r.same()
	if n := len(only(r.all(), Said)); n > 600 {
		t.Errorf("%d events for two answers", n)
	}
}

func TestTheLineLosesSomething(t *testing.T) {
	r := newRig(t, nil)
	r.until("that it takes messages", is(Opened, ""))
	var n atomic.Int32
	r.term.mu.Lock()
	r.term.harm = func(b []byte) []byte {
		switch i := n.Add(1); {
		case i > 60: // it is mended
		case i%7 == 0:
			return nil
		case i%5 == 0 && len(b) > 10:
			b[len(b)/2] ^= 0x15
		case i%4 == 0:
			return append(b, "\r\nsomebody shouts\r\n"...)
		}
		return b
	}
	r.term.mu.Unlock()
	r.tell("m1", "say 300", "tool c1", "ask c2", "say 100")
	if got := r.ended("m1"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	if n.Load() < 10 {
		t.Errorf("only %d pieces came", n.Load())
	}
	r.same()
}

func change[T any](t *testing.T, at *T, to T) {
	was := *at
	*at = to
	t.Cleanup(func() { *at = was })
}

func TestItHangs(t *testing.T) {
	change(t, &callPatience, 1500*time.Millisecond)
	change(t, &quietTurn, 500*time.Millisecond)
	r := newRig(t, nil)
	r.tell("m1", "say 3", "deaf")
	r.until("that it hangs", is(Noted, ""))
	if err := os.Remove(filepath.Join(r.dir, "deaf")); err != nil {
		t.Fatal(err)
	}
	if got := r.ended("m1"); got != Cut {
		t.Errorf("it ended with %q", got)
	}
	r.tell("m2", "say 2")
	if got := r.ended("m2"); got != Done {
		t.Errorf("the next one ended with %q", got)
	}
	r.same()
}

func TestALongTurnIsNotAHangingOne(t *testing.T) {
	change(t, &callPatience, 400*time.Millisecond)
	change(t, &quietTurn, 200*time.Millisecond)
	r := newRig(t, nil)
	r.tell("m1", "wait 2s", "say 3")
	if got := r.ended("m1"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	if noted := only(r.all(), Noted); len(noted) > 0 {
		t.Errorf("somebody disturbed it: %+v", noted)
	}
}

func TestATurnOfItsOwn(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "say 2", "later 400ms")
	var d EndedData
	r.until("the end", is(TurnEnded, "m1")).Read(&d)
	if d.Helpers != 1 {
		t.Errorf("%d helpers work", d.Helpers)
	}
	r.until("the end of its own turn", func(e Event) bool { return e.Kind == TurnEnded && strings.HasPrefix(e.About, "own:") })
	all := r.all()
	if got := only(all, TurnEnded); len(got) != 2 || got[1].Text != "wörd0 wörd1 wörd2 wörd3 wörd4 " {
		t.Errorf("turns:\n%s", show(all))
	}
	r.tell("m2", "say 1")
	if got := r.ended("m2"); got != Done {
		t.Errorf("it ended with %q", got)
	}
}

func TestNothingIsLeft(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "limit", "wait 50ms", "limit", "wait 50ms", "say 2", "broke insufficient balance")
	if got := r.ended("m1"); got != Broke {
		t.Errorf("it ended with %q", got)
	}
	all := r.all()
	limits := only(all, Limit)
	var first, second LimitData
	if len(limits) == 2 {
		limits[0].Read(&first)
		limits[1].Read(&second)
	}
	if first.Status != 429 || first.Until.IsZero() || !second.Over {
		t.Errorf("limits: %+v", limits)
	}
	var f FailedData
	if failed := only(all, Failed); len(failed) != 1 {
		t.Errorf("failed: %+v", failed)
	} else if failed[0].Read(&f); f.Class != OfLimit || !strings.Contains(failed[0].Text, "insufficient balance") {
		t.Errorf("failed: %+v %s", f, failed[0].Text)
	}
}

func TestWithoutALog(t *testing.T) {
	change(t, &storeAgain, 100*time.Millisecond)
	r := newRig(t, nil)
	r.until("that it takes messages", is(Opened, ""))
	r.sees.fails.Store(3)
	sent := make(chan error, 1)
	go func() { sent <- r.acp.Send(context.Background(), r.id, Message{ID: "m1", Text: "message m1\nsay 2"}) }()
	time.Sleep(250 * time.Millisecond)
	select {
	case err := <-sent:
		t.Errorf("it says that the message is stored: %v", err)
	default:
	}
	files, _ := filepath.Glob(filepath.Join(r.dir, "*.kept"))
	if b, _ := os.ReadFile(files[0]); strings.Contains(string(b), "message m1") {
		t.Error("the program has a message that the log does not have")
	}
	if got := r.ended("m1"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	r.same()
}

func TestProgramsThatCannotDoIt(t *testing.T) {
	for name, env := range map[string]string{"it cannot say it again": drivetest.Plain + "=load", "it begins anew each time": drivetest.Plain + "=load,resume"} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, nil, env)
			r.tell("m1", "say 3", "die")
			if got := r.ended("m1"); got != Cut {
				t.Errorf("it ended with %q", got)
			}
			r.tell("m2", "say 1")
			if got := r.ended("m2"); got != Done {
				t.Errorf("it ended with %q", got)
			}
		})
	}
}

func TestAMessageThatKills(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "say 1")
	r.ended("m1")
	r.tell("poison", "never kept")
	if got := r.ended("poison"); got != Broke {
		t.Errorf("it ended with %q", got)
	}
	if got := only(r.all(), NotTaken); len(got) != 1 || got[0].About != "poison" {
		t.Errorf("nobody says so: %+v", got)
	}
	r.tell("m2", "say 1")
	if got := r.ended("m2"); got != Done {
		t.Errorf("the next one ended with %q", got)
	}
}

func TestAProgramThatSpeaksNoACP(t *testing.T) {
	change(t, &callPatience, 500*time.Millisecond)
	t.Run("another tongue", func(t *testing.T) {
		unfit := make(chan error, 2)
		newRig(t, func(s *Spec) { s.Unfit = func(why error) { unfit <- why } }, "DRIVE_TEST_RUDE=yes")
		select {
		case why := <-unfit:
			t.Log(why)
		case <-time.After(20 * time.Second):
			t.Fatal("nobody hears of it")
		}
	})
	t.Run("not there", func(t *testing.T) {
		db, err := sqlite.NewStore(context.Background(), filepath.Join(t.TempDir(), "agenity.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		dir := t.TempDir()
		out, in := io.Pipe()
		back, to := io.Pipe()
		c := &Carrier{Dir: dir, Command: []string{"/nowhere/at/all"}, In: back, Out: in}
		ended := make(chan int, 1)
		go func() { code, _ := c.Run(context.Background()); _ = in.Close(); ended <- code }()
		unfit := make(chan error, 2)
		a := NewACP(db.Conversations())
		if _, err := a.Open(context.Background(), Spec{Agent: "nova", Program: "made", Line: struct {
			io.Reader
			io.WriteCloser
		}{out, to}, Unfit: func(why error) { unfit <- why }}); err != nil {
			t.Fatal(err)
		}
		if code := <-ended; code != 127 {
			t.Errorf("it ended with %d", code)
		}
		if why := <-unfit; !strings.Contains(why.Error(), "no such file") {
			t.Errorf("why: %v", why)
		}
	})
}

func TestAnOlderAgenityTypes(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "say 3", "still")
	r.until("its first words", is(Said, ""))
	pid := r.pid()
	r.goes(false)
	line := r.term.attach()
	if _, err := io.WriteString(line, "\x1b[200~A message for you: chepherd-knock taskID=abc\x1b[201~\r"); err != nil {
		t.Fatal(err)
	}
	seen := make(chan bool, 1)
	go func() {
		var all strings.Builder
		b := make([]byte, 4096)
		for {
			n, err := line.Read(b)
			all.Write(b[:n])
			if strings.Contains(all.String(), "the program in its terminal") {
				seen <- true
				return
			}
			if err != nil {
				seen <- false
				return
			}
		}
	}()
	select {
	case ok := <-seen:
		if !ok {
			t.Error("the terminal ended")
		}
	case <-time.After(20 * time.Second):
		t.Error("it does not start in its terminal")
	}
	if err := syscall.Kill(pid, 0); err == nil {
		t.Error("the program over ACP still runs beside it")
	}
}
