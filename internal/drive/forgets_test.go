package drive

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/drive/drivetest"
)

// newHome ends the computer of the agent and begins another one, on which neither the carrier nor the program finds anything of before.
func (r *rig) newHome() {
	r.Helper()
	r.term.end()
	<-r.acp.Done(r.id)
	r.dir = r.TempDir()
	r.term = startTerminal(r, r.dir, r.env...)
	r.comes()
}

// lines are the messages that the program of now has got.
func (r *rig) lines() (all []string) {
	files, _ := filepath.Glob(filepath.Join(r.dir, "*.kept"))
	for _, f := range files {
		for _, k := range drivetest.KeptBy(f) {
			if k.Kind == "user" {
				all = append(all, k.Text)
			}
		}
	}
	return all
}

func (r *rig) times(what string) (n int) {
	r.Helper()
	for _, e := range only(r.all(), Noted) {
		n += strings.Count(e.Text, what)
	}
	return n
}

// A conversation of which its program knows nothing any more goes on as a new one, and takes what is said to it: at once, and also
// when somebody writes a while later. The next start goes on with the new one.
func TestItsHomeIsMadeAnew(t *testing.T) {
	for name, after := range map[string]time.Duration{"at once": 0, "after 0.2 s": 200 * time.Millisecond, "after 1 s": time.Second, "after 3 s": 3 * time.Second} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, nil)
			var first, now OpenedData
			r.until("that it takes messages", is(Opened, "")).Read(&first) // and nobody ever asks it anything
			r.newHome()
			r.newHome()
			time.Sleep(after)
			r.tell("m1", "say 2")
			if got := r.ended("m1"); got != Done {
				t.Errorf("it ended with %q", got)
			}
			if got := r.lines(); len(got) != 1 {
				t.Errorf("it has got %q", got)
			}
			opened := only(r.all(), Opened)
			if opened[len(opened)-1].Read(&now); now.Resumed || now.Session == first.Session || now.Session == "" {
				t.Errorf("first %+v, and now %+v", first, now)
			}

			r.term.end() // and now it keeps its home
			<-r.acp.Done(r.id)
			r.term = startTerminal(t, r.dir, r.env...)
			r.comes()
			r.tell("m2", "say 2")
			r.ended("m2")
			var next OpenedData
			opened = only(r.all(), Opened)
			if opened[len(opened)-1].Read(&next); !next.Resumed || next.Session != now.Session {
				t.Errorf("it went on with %+v after %+v", next, now)
			}
			if got := r.lines(); len(got) != 2 {
				t.Errorf("it has got %q", got)
			}
		})
	}
}

// The same beside Agenity, without a computer that goes away: somebody clears the home, or an update of the program does not know what
// the last one has kept. The carrier has all its lines then. A turn runs, and a message waits behind it.
func TestItForgetsInTheMiddle(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "say 3", "still")
	r.until("its first words", is(Said, ""))
	r.tell("m2", "say 2")
	r.loses()
	if got := r.ended("m1"); got != Cut {
		t.Errorf("the turn that ran ended with %q", got)
	}
	r.answered("m2")
	r.tell("m3", "say 1")
	if got := r.ended("m3"); got != Done {
		t.Errorf("the next one ended with %q", got)
	}
	if n := r.times("begins a new one"); n != 1 {
		t.Errorf("it began anew %d times", n)
	}
}

// cannot lets the program begin no new conversation the next n times, as on a full disk.
func (r *rig) cannot(n int) {
	r.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, drivetest.Full), []byte(strconv.Itoa(n)), 0o600); err != nil {
		r.Fatal(err)
	}
}

// loses takes away what the program has kept, and ends it.
func (r *rig) loses() {
	r.Helper()
	_ = syscall.Kill(r.pid(), syscall.SIGSTOP) // else it writes one more line, and that would be a conversation again
	files, _ := filepath.Glob(filepath.Join(r.dir, "*.kept"))
	for _, f := range files {
		if err := os.Remove(f); err != nil {
			r.Fatal(err)
		}
	}
	_ = syscall.Kill(r.pid(), syscall.SIGKILL)
}

// A program that opens no conversation is started again once. When that does not help either, somebody hears why, once, and
// nobody waits for ever. It has taken messages before, and that changes nothing.
func TestItOpensNoConversationAnyMore(t *testing.T) {
	unfit := make(chan error, 5)
	r := newRig(t, func(s *Spec) { s.Unfit = func(why error) { unfit <- why } })
	r.tell("m1", "say 1")
	r.ended("m1")
	r.cannot(1000)
	r.loses()
	r.tell("m2", "say 2")
	select {
	case why := <-unfit:
		if !errors.Is(why, ErrOpensNone) || !strings.Contains(why.Error(), "no space left") {
			t.Errorf("why: %v", why)
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("nobody hears of it: %+v\n%s", r.acp.Now(r.id), show(r.all()))
	}
	if n := len(only(r.all(), Failed)); n != 2 {
		t.Errorf("it was tried %d times\n%s", n, show(r.all()))
	}
	r.term.end() // as whoever starts it in its terminal does
	<-r.acp.Done(r.id)
	back, err := r.acp.TakeBack(t.Context(), r.id)
	if err != nil || len(back) != 1 || back[0].ID != "m2" {
		t.Errorf("what it never got: %+v, %v", back, err)
	}
	time.Sleep(300 * time.Millisecond)
	if len(unfit) > 0 {
		t.Error("it is said twice")
	}
}

// Once can be the moment: the second start opens one, and the message is there.
func TestTheSecondStartOpensOne(t *testing.T) {
	r := newRig(t, func(s *Spec) { s.Unfit = func(why error) { t.Errorf("it does not do: %v", why) } })
	for _, id := range []string{"m1", "m2"} { // each time counts for itself
		r.tell(id+"-before", "say 1")
		r.ended(id + "-before")
		r.cannot(1)
		r.loses()
		r.tell(id, "say 2")
		if got := r.ended(id); got != Done {
			t.Errorf("%s ended with %q", id, got)
		}
	}
}

// The same of a program that an Agenity has found, and which had opened its conversation for the one before: it is started again, and
// does not go into its terminal for one time that it hangs.
func TestItHangsAfterAgenityCameBack(t *testing.T) {
	change(t, &callPatience, 1500*time.Millisecond)
	change(t, &quietTurn, 500*time.Millisecond)
	r := newRig(t, func(s *Spec) { s.Unfit = func(why error) { t.Errorf("it does not do: %v", why) } })
	r.tell("m1", "say 3", "deaf")
	r.until("its words", is(Said, ""))
	r.goes(false)
	r.comes()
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
}

// An Agenity goes just after it has noted that its program is started again, and before the carrier hears so. The next one says it.
func TestItsOrderWasNotHeard(t *testing.T) {
	r := newRig(t, func(s *Spec) { s.Unfit = func(why error) { t.Errorf("it does not do: %v", why) } })
	r.tell("m1", "say 1")
	r.ended("m1")
	before := r.pid()
	r.goes(false)
	one, err := r.log.Get(t.Context(), string(r.id))
	if err != nil {
		t.Fatal(err)
	}
	var st state
	if err := json.Unmarshal(one.State, &st); err != nil || st.Stage != stageOpen {
		t.Fatalf("%s: %v", one.State, err)
	}
	st.Stage = "" // as hangs and shut leave it
	b, _ := json.Marshal(st)
	if _, err := r.log.Append(t.Context(), string(r.id), b, nil); err != nil {
		t.Fatal(err)
	}
	r.comes()
	r.tell("m2", "say 2")
	if got := r.ended("m2"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	if r.pid() == before {
		t.Error("the same program runs")
	}
}

// Its helper has ended, so it says something by itself, while a message waits that it was given and did not take. Its conversation is
// lost then. So nothing says that it had the message, and it comes once more.
func TestWhatItSaysByItselfIsNoAnswer(t *testing.T) {
	for _, c := range []struct {
		name          string
		took, stirs   bool
		busy, isGiven bool
	}{
		{name: "it was not given it", isGiven: true},
		{name: "it can be a turn of its own", took: true, stirs: true, isGiven: true},
		{name: "it did not take it", took: true, busy: true, isGiven: true},
		{name: "it works on it", took: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := &talk{tolds: map[string]*sent{}}
			w.st.Stage, w.st.Run, w.st.Stirs = stageOpen, "run2", c.stirs
			w.st.Owes = []owed{{Message: Message{ID: "m1", Text: "do it"}, Stands: began}}
			w.st.Turn = &turn{ID: "m1", Shown: true, Took: c.took, Busy: c.busy}
			reason := w.begunBefore(nil)
			if (reason == "") != c.isGiven || reason != "" && reason != Cut {
				t.Errorf("it ended with %q", reason)
			}
			if c.isGiven && (len(w.sends) != 1 || !strings.Contains(string(w.sends[0]), "You may have had this message before")) {
				t.Errorf("it is told %q", w.sends)
			}
		})
	}
}

// It hangs while it opens the conversation, although it has opened it before.
func TestItHangsWhileItOpens(t *testing.T) {
	change(t, &callPatience, time.Second)
	unfit := make(chan error, 5)
	r := newRig(t, func(s *Spec) { s.Unfit = func(why error) { unfit <- why } })
	r.tell("m1", "say 1")
	r.ended("m1")
	if err := os.WriteFile(filepath.Join(r.dir, "deaf"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_ = syscall.Kill(r.pid(), syscall.SIGKILL)
	r.tell("m2", "say 2")
	select {
	case why := <-unfit:
		if !errors.Is(why, ErrOpensNone) {
			t.Errorf("why: %v", why)
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("nobody hears of it: %+v\n%s", r.acp.Now(r.id), show(r.all()))
	}
	if n := r.times("hangs"); n != 1 {
		t.Errorf("it was started again %d times\n%s", n, show(r.all()))
	}
}
