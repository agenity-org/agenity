package runtime

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/drive/drivetest"
)

// What becomes of an agent that is spoken with when its program finds nothing of before (docs/adr/0041, 4 and 8).

// loses takes away what the program of bob has kept, and ends the program when it runs.
func (h *spokenHouse) loses() {
	h.t.Helper()
	if is, err := os.ReadFile(filepath.Join(h.program, "bob", "pid")); err == nil {
		pid, err := strconv.Atoi(string(is))
		ok(h.t, err)
		if env, _ := os.ReadFile(filepath.Join("/proc", string(is), "environ")); strings.Contains(string(env), h.program) {
			ok(h.t, syscall.Kill(pid, syscall.SIGSTOP)) // else it writes one more line, and that would be a conversation again
			defer func() { ok(h.t, syscall.Kill(pid, syscall.SIGKILL)) }()
		}
	}
	files, _ := filepath.Glob(filepath.Join(h.program, "bob", "*.kept"))
	for _, f := range files {
		ok(h.t, os.Remove(f))
	}
}

func (h *spokenHouse) times(o *spoke, kind, what string) (n int) {
	for _, e := range h.events(o) {
		if e.Kind == kind && strings.Contains(e.Text, what) {
			n++
		}
	}
	return n
}

// It is stopped and started, and started anew once more, and each time its home is an empty one. What the lead writes then is answered.
func TestASpokenAgentWithANewHome(t *testing.T) {
	h := newSpokenHouse(t)
	o := h.bob()
	defer h.tells(o)
	ok(t, h.r.StopAndKeep(itDoes, "bob"))
	h.loses()
	_, err := h.r.StartNow(itDoes, "bob", true, false)
	ok(t, err)
	_, err = h.r.restart(itDoes, "bob", true, false)
	ok(t, err)
	o = h.open("bob")
	id := h.says("lead", "bob", "say 2", false)
	h.ended(o, id)
	if got := h.got("bob"); len(got) != 1 || !strings.Contains(got[0], id) {
		t.Errorf("it was told %q", got)
	}
	if n := h.times(o, drive.Noted, "begins a new one"); n != 1 {
		t.Errorf("it began a new conversation %d times", n)
	}
}

// Its program begins no conversation any more, and it had taken messages before. The message is brought again in its terminal, and
// the person reads why, once. The next start speaks with it again.
func TestASpokenAgentThatOpensNoConversation(t *testing.T) {
	h := newSpokenHouse(t)
	o := h.bob()
	defer h.tells(o)
	h.ended(o, h.says("lead", "bob", "say 1", false))
	h.isDone(o)
	full := filepath.Join(h.program, "bob", drivetest.Full)
	write(t, full, "1000")
	h.loses()
	id := h.says("lead", "bob", "Read the old code.", false)
	until(t, "it is in its terminal", func() bool {
		s, _ := h.r.Get("bob")
		return s != nil && s != o.sess && h.r.overOf(s.ID) == nil
	})
	h.listens("bob")
	until(t, "it has the message there", func() bool { return strings.Contains(strings.Join(h.heard("bob"), "\n"), id) })
	reads := func() (all []string) {
		for _, line := range h.personReads() {
			if strings.Contains(line, "in its terminal") {
				all = append(all, line)
			}
		}
		return all
	}
	until(t, "the person reads why", func() bool { return len(reads()) > 0 })
	time.Sleep(300 * time.Millisecond)
	if all := reads(); len(all) != 1 {
		t.Errorf("the person reads %q", all)
	}
	has(t, "the person", reads()[0], "bob", "no space left on device")
	hasNot(t, "the person", reads()[0], "ACP", "session", drive.ErrOpensNone.Error()+": ")
	if all := h.heard("bob"); len(all) != 1 || !strings.Contains(all[0], id) {
		t.Errorf("its terminal has got %q", all)
	}

	ok(t, os.Remove(full))
	_, err := h.r.restart(itDoes, "bob", true, false)
	ok(t, err)
	o = h.open("bob")
	h.ended(o, h.says("lead", "bob", "say 2", false))
}

// What a program noted stands in the log of Agenity once. After the next start it would look as if it had happened then.
func TestANoteIsHeard(t *testing.T) {
	h := newSpokenHouse(t)
	if o := h.bob(); !o.reacts(drive.Event{Kind: drive.Noted, Text: "The program has ended."}) {
		t.Error("the next start notes it once more")
	}
}
