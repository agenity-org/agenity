package drive

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/drive/drivetest"
)

// longLine is the line to another computer. It can be away for a while: then what the program prints waits there, and what is
// typed waits here, up to some bytes. After that nothing more can be typed.
type longLine struct {
	*near
	mu    sync.Mutex
	some  *sync.Cond
	away  bool
	most  int
	waits []byte
}

func (l *longLine) Read(b []byte) (int, error) {
	n, err := l.near.Read(b)
	l.mu.Lock()
	defer l.mu.Unlock()
	for l.away && err == nil {
		l.some.Wait()
	}
	return n, err
}

func (l *longLine) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.away {
		return l.near.Write(b)
	}
	if len(l.waits)+len(b) > l.most {
		return 0, errors.New("no more can be typed until the line is back")
	}
	l.waits = append(l.waits, b...)
	return len(b), nil
}

func (l *longLine) goes() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.away = true
}

func (l *longLine) comes() (typed int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	typed = len(l.waits)
	_, _ = l.near.Write(l.waits)
	l.away, l.waits = false, nil
	l.some.Broadcast()
	return typed
}

// farRig is an agent on another computer. noticed is how long it takes until somebody notices that its line is away.
func farRig(t *testing.T, noticed time.Duration, env ...string) (*rig, *longLine) {
	t.Helper()
	change(t, &whoEach, 200*time.Millisecond)
	change(t, &lineIsAway, noticed)
	l := &longLine{most: 60 << 10}
	l.some = sync.NewCond(&l.mu)
	r := newRig(t, func(s *Spec) { l.near = s.Line.(*near); s.Line = l }, env...)
	r.until("that it takes messages", is(Opened, ""))
	return r, l
}

// Somebody stops the agent while there is no line to its computer. The program cannot answer to that, and does not hang.
func TestSomebodyStopsItWhileTheLineIsAway(t *testing.T) {
	change(t, &cancelWithin, time.Second)
	r, l := farRig(t, 400*time.Millisecond)
	r.tell("m1", "say 3", "wait 20s", "say 3")
	r.until("that it speaks", is(Said, ""))
	l.goes()
	if err := r.acp.Cancel(context.Background(), r.id); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	l.comes()
	if got := r.ended("m1"); got != Cancelled {
		t.Errorf("it ended with %q", got)
	}
	if noted := only(r.all(), Noted); len(noted) > 0 {
		t.Errorf("a program was disturbed that could not answer:\n%s", show(noted))
	}
	r.same()
}

// What is written while there is no line waits here, once, and also when that is more than the line takes.
func TestMessagesWaitWhileTheLineIsAway(t *testing.T) {
	change(t, &callPatience, 800*time.Millisecond)
	r, l := farRig(t, 400*time.Millisecond)
	r.tell("m1", "say 3")
	r.ended("m1")
	l.goes()
	long := "# " + strings.Repeat("x", 25<<10)
	r.tell("m2", long, "say 2")
	time.Sleep(2 * time.Second)
	l.mu.Lock()
	if n := len(l.waits); n < 25<<10 || n > 35<<10 {
		t.Errorf("%d bytes wait for the line, and the message has 25 thousand", n)
	}
	l.mu.Unlock()
	r.tell("m3", long, "say 2") // it joins, or waits
	r.tell("m4", long, "say 2") // it too
	time.Sleep(time.Second)
	l.comes()
	if got := r.ended("m2"); got != Done {
		t.Errorf("m2 ended with %q", got)
	}
	r.answered("m3")
	r.answered("m4")
	if n := len(slices.DeleteFunc(only(r.all(), TurnEnded), func(e Event) bool { return strings.Contains(string(e.Data), `"reason":"done"`) })); n > 0 {
		t.Errorf("%d turns did not end by themselves", n)
	}
	if noted := only(r.all(), Noted); len(noted) > 0 {
		t.Errorf("a program was disturbed that could not answer:\n%s", show(noted))
	}
	r.same()
}

// A turn that the program has begun by itself, and that no word ends: it is over when the program is still. Without a
// line nobody knows whether it is.
func TestItsOwnTurnGoesOnWhileTheLineIsAway(t *testing.T) {
	change(t, &stillWithout, time.Second)
	r, l := farRig(t, 2*time.Second, drivetest.Plain+"=steer") // the time of the turn is over before that
	r.tell("m1", "say 2", "later 400ms")
	r.until("its own turn", func(e Event) bool { return e.Kind == TurnBegan && strings.HasPrefix(e.About, "own:") })
	l.goes()
	time.Sleep(3 * time.Second)
	l.comes()
	r.until("the end of its own turn", func(e Event) bool { return e.Kind == TurnEnded && strings.HasPrefix(e.About, "own:") })
	time.Sleep(300 * time.Millisecond)
	all := r.all()
	if got := only(all, TurnEnded); len(got) != 2 {
		t.Errorf("it has ended %d turns, and there were 2:\n%s", len(got), show(all))
	}
	if last := only(all, Said); len(last) == 0 || last[len(last)-1].N > only(all, TurnEnded)[1].N {
		t.Errorf("it speaks after the end of its turn:\n%s", show(all))
	}
}

// The line takes no more until it is back, and nobody gives up for that.
func TestTheLineIsFullWhileItIsAway(t *testing.T) {
	change(t, &callPatience, 800*time.Millisecond)
	change(t, &writeAgain, 100*time.Millisecond)
	r, l := farRig(t, 400*time.Millisecond)
	r.tell("m1", "say 3")
	r.ended("m1")
	l.mu.Lock()
	l.most, l.away = 10<<10, true
	l.mu.Unlock()
	r.tell("m2", "# "+strings.Repeat("x", 25<<10), "say 2")
	time.Sleep(1500 * time.Millisecond)
	if typed := l.comes(); typed > 10<<10 {
		t.Errorf("%d bytes were typed, and the line takes 10 thousand", typed)
	}
	if got := r.ended("m2"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	r.same()
}

// The terminal of another computer begins from the start for an Agenity that comes back, with each old word of the carrier.
func TestTheNextAgenityHearsAllOnceMore(t *testing.T) {
	r := newRig(t, nil)
	r.term.far = true
	r.tell("m1", "say 25", "tool c1", "wait 1s", "say 3")
	r.until("the call", is(ToolEnded, ""))
	r.goes(false)
	r.comes()
	if got := r.ended("m1"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	r.tell("m2", "say 2")
	r.ended("m2")
	r.goes(false)
	r.comes()
	r.tell("m3", "say 2")
	r.ended("m3")
	r.same()
}

// Whoever reads the log from there on has to know that the agent takes messages. But it has not gone on when its program ended
// meanwhile, and on the computer of Agenity it ends with it.
func TestItHasGoneOnOnlyWhenItRan(t *testing.T) {
	for name, c := range map[string]struct {
		far       bool
		meanwhile func(r *rig)
		again     int
	}{
		"it works on":                      {false, func(*rig) {}, 1},
		"it works on, on another computer": {true, func(*rig) {}, 1},
		"its computer went off": {false, func(r *rig) {
			r.term.end()
			r.term = startTerminal(r, r.dir, r.env...)
		}, 0},
		"its program is another one": {true, func(r *rig) {
			was := r.pid()
			_ = syscall.Kill(was, syscall.SIGKILL)
			for end := time.Now().Add(20 * time.Second); r.pid() == was; time.Sleep(10 * time.Millisecond) {
				if time.Now().After(end) {
					r.Fatal("no other program came")
				}
			}
		}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, nil)
			r.term.far = c.far
			r.tell("m1", "say 2", "wait 1s", "say 3")
			r.until("a word", is(Said, ""))
			r.goes(false)
			c.meanwhile(r)
			r.comes()
			if got, want := r.ended("m1"), map[int]string{0: Cut, 1: Done}[c.again]; got != want {
				t.Errorf("it ended with %q and not with %q", got, want)
			}
			r.tell("m2", "say 1")
			r.ended("m2")
			var opened, again int
			for _, e := range only(r.all(), Opened) {
				var d OpenedData
				e.Read(&d)
				if opened++; d.Again {
					again++
				}
			}
			if opened != 2 || again != c.again {
				t.Errorf("it opened %d times, and %d times it had gone on\n%s", opened, again, show(r.all()))
			}
		})
	}
}

// The line was away for an hour, and the program has said more than the carrier gives on at once. So the carrier answers before the
// answer of the program is here, and that one has its whole time once more.
func TestAnAnswerBehindMuchElseIsWaitedFor(t *testing.T) {
	now := time.Now()
	before := now.Add(-time.Hour)
	one := &talk{
		opened: true, attached: true, begun: true, expect: 6, heard: before, helloSeen: before, awaits: before.Add(time.Minute), askedWho: now,
		st:    state{Store: "s", Kept: 5, Run: "r", Stage: stageOpen},
		tolds: map[string]*sent{"cancel:1": {at: before, again: before, took: before, most: 30 * time.Second}},
	}
	one.looks(now)
	if one.hung != "" {
		t.Fatal("it is ended while its line is away")
	}
	one.helloed("s", "90000", "r", true, now)
	one.looks(now.Add(time.Second))
	if one.hung != "" {
		t.Fatal("it is ended, and its answer is on the way")
	}
	later := now.Add(31 * time.Second)
	one.helloed("s", "90000", "r", true, later)
	one.looks(later.Add(time.Second))
	if one.hung != "r" {
		t.Error("its carrier answers, and it does not: nobody ends it")
	}
}

// The word of the carrier that is no answer can be an old one, so somebody asks at once whether the program still runs.
func TestSomebodyAsksWhetherItStillRuns(t *testing.T) {
	now := time.Now()
	one := &talk{me: "this-one", found: "r", askedWho: now, st: state{Store: "s", Kept: 5, Run: "r", Stage: stageOpen}, tolds: map[string]*sent{}}
	one.helloed("s", "5", "r", false, now)
	if !slices.ContainsFunc(one.sends, func(b []byte) bool { return bytes.Equal(b, frame("who", "this-one")) }) {
		t.Errorf("it says %q", one.sends)
	}
}
