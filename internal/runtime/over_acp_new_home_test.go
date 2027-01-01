package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/drive/drivetest"
)

// What becomes of an agent that is spoken with when its program finds nothing of before (docs/adr/0041, 4 and 8).

// loses takes away what the program of bob has kept, and ends the program when it runs.
func (h *spokenHouse) loses() {
	h.t.Helper()
	ok(h.t, drivetest.Forget(filepath.Join(h.program, "bob")))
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
	_, err = h.r.restart(itDoes, "bob", true, false, false)
	ok(t, err)
	o = h.open("bob")
	id := h.says("lead", "bob", "say 2", false)
	h.ended(o, id)
	if got := h.got("bob"); len(got) != 1 || !strings.Contains(got[0], id) {
		t.Errorf("it was told %q", got)
	}
	// The start anew can come before the first new conversation is there. Then it tries the old one too, and says so, once for each start.
	if n, starts := h.times(o, drive.Noted, "begins a new one"), h.times(o, drive.Closed, ""); n < 1 || n > starts {
		t.Errorf("it began a new conversation %d times in %d starts", n, starts)
	}
}

// Its program begins no conversation any more, and it had taken messages before. The message is brought again in its terminal, wherever it was
// just then, and the person reads why, once. When it was in its work, it is told there to go on. The next start speaks with it again, and
// then nobody hears that a message was not answered which its terminal has got.
func TestASpokenAgentThatOpensNoConversation(t *testing.T) {
	for name, is := range map[string]struct{ given, works bool }{
		"the message comes later": {}, "it was given to the program that dies": {given: true}, "its program was working": {works: true},
	} {
		t.Run(name, func(t *testing.T) {
			h := newSpokenHouse(t)
			o := h.bob()
			defer h.tells(o)
			h.ended(o, h.says("lead", "bob", "say 1", false))
			h.isDone(o)
			full, program := filepath.Join(h.program, "bob", drivetest.Full), filepath.Join(h.program, "bob")
			write(t, full, "1000")
			first := ""
			if is.works {
				first = h.says("operator", "bob", "say 3\nstill", false)
				until(t, "it works on that", func() bool { return strings.Contains(string(o.sess.RingSnapshot()), "wörd2") })
			}
			id := ""
			if is.given { // the program is dying, and nobody knows that yet
				_, err := drivetest.Still(program)
				ok(t, err)
				id = h.says("operator", "bob", "Read the old code.", false)
				until(t, "its program is given the message", func() bool { return h.isGiven(o, id) })
			}
			h.loses()
			if !is.given {
				until(t, "it is known that the program has ended", func() bool { return h.times(o, drive.Noted, "has ended") > 0 })
				id = h.says("operator", "bob", "Read the old code.", false)
			}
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
			if is.works {
				until(t, "it is told to go on", func() bool { return len(h.hears("bob")) > 0 })
				if all := h.hears("bob"); len(all) != 1 || !strings.Contains(all[0], "say 3") {
					t.Errorf("it is told %q", all)
				}
			}
			time.Sleep(300 * time.Millisecond)
			if all := reads(); len(all) != 1 {
				t.Errorf("the person reads %q", all)
			}
			has(t, "the person", reads()[0], "bob", "no space left on device")
			hasNot(t, "the person", reads()[0], "ACP", "session", drive.ErrOpensNone.Error()+": ")
			got := slices.DeleteFunc(h.heard("bob"), func(line string) bool { return !strings.Contains(line, id) })
			if len(got) != 1 {
				t.Errorf("its terminal has got the message %d times: %q", len(got), got)
			}
			if !is.works && len(h.hears("bob")) > 0 {
				t.Errorf("it had no work, and is told %q", h.hears("bob"))
			}

			ok(t, os.Remove(full))
			_, err := h.r.restart(itDoes, "bob", true, false, false)
			ok(t, err)
			next := h.open("bob")
			h.ended(next, h.says("lead", "bob", "say 2", false))
			for _, line := range h.personReads() {
				hasNot(t, "the person", line, "not answered")
			}
			if n := h.times(next, drive.TurnBegan, ""); first != "" && n != 3 {
				t.Errorf("%d turns have begun", n)
			}
		})
	}
}

// isGiven is whether the program of an agent has been given a message to begin a turn with.
func (h *spokenHouse) isGiven(o *spoke, message string) bool {
	h.t.Helper()
	one, err := h.store.Conversations().Get(h.t.Context(), string(o.conv))
	ok(h.t, err)
	var is struct {
		Turn struct {
			ID   string `json:"id"`
			Took bool   `json:"took"`
		} `json:"turn"`
	}
	ok(h.t, json.Unmarshal(one.State, &is))
	return is.Turn.ID == message && is.Turn.Took
}

// What a program noted stands in the log of Agenity once. After the next start it would look as if it had happened then.
func TestANoteIsHeard(t *testing.T) {
	h := newSpokenHouse(t)
	if o := h.bob(); !o.reacts(drive.Event{Kind: drive.Noted, Text: "The program has ended."}) {
		t.Error("the next start notes it once more")
	}
}
