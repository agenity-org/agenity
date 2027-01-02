package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/drive"
)

// What came of a call to which a person had to say yes comes with a message of Agenity itself (internal/toolcalls). Whoever had asked the
// agent for it reads the answer.

// calls lets bob work until his tool runs, and says who waits at that moment, as it is kept with the question.
func (h *spokenHouse) calls(o *spoke, call string, gives func()) (kept []a2a.Waiter) {
	h.t.Helper()
	gives()
	until(h.t, "he calls it", func() bool { return strings.Contains(string(o.sess.RingSnapshot()), "run "+call) })
	b, err := json.Marshal(h.r.WaitersOf(h.as("bob")))
	ok(h.t, err)
	ok(h.t, json.Unmarshal(b, &kept))
	return kept
}

// comes is what came of it. The made-up program does what stands in its second line.
func (h *spokenHouse) comes(does string, waits []a2a.Waiter) {
	h.t.Helper()
	ok(h.t, h.d.TellWaiting("bob", "Your call is over.\n"+does, waits))
}

// once is that the chat has this and no more, also when all is done.
func (h *spokenHouse) once(o *spoke, want ...string) {
	h.t.Helper()
	h.chatHas("the answer is there", want...)
	h.isDone(o)
	h.chatHas("and once", want...)
}

// belongs is under whose message an answer stands.
func (h *spokenHouse) belongs(i int, talk string) {
	h.t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	if of := h.r.forYou.To(h.kept[i].ID); of != talk {
		h.t.Errorf("the answer %d belongs to %q, want %q", i, of, talk)
	}
}

const tillTheYes = "say 3\ntool c1\nwait 1s\nsay 2"

func TestWhoAskedHearsWhatCameAfterTheYes(t *testing.T) {
	for _, person := range []string{"", "p-1"} {
		for _, end := range []string{"", "killed", "told to stop"} {
			t.Run(strings.TrimSpace(bothPeople[person]+" "+end), func(t *testing.T) {
				h := newSpokenHouse(t)
				h.r.KnowPeople(bothPeople)
				o := h.bob()
				waits := h.calls(o, "c1", func() { h.writes(person, tillTheYes) })
				h.once(o, "2 words")
				if end != "" {
					h.again(end)
					h.r.KnowPeople(bothPeople)
					o = h.open("bob")
				}
				h.comes("say 7", waits)
				defer h.tells(o)
				h.once(o, "2 words", "7 words")
				h.belongs(1, "talk-"+person)
				got := h.got("bob")
				has(t, "what he reads", got[len(got)-1], bothPeople[person]+", one of the people here, waits for what comes of it. Your last words in this turn go to them as your answer.")
				if strings.Contains(got[len(got)-1], "Nobody waits") {
					t.Error("he reads that nobody waits")
				}
			})
		}
	}
}

// With one person here nobody has a name.
func TestTheOnlyPersonHearsIt(t *testing.T) {
	h := newSpokenHouse(t)
	o := h.bob()
	waits := h.calls(o, "c1", func() { h.writes("", tillTheYes) })
	h.once(o, "2 words")
	h.comes("say 7", waits)
	h.once(o, "2 words", "7 words")
	got := h.got("bob")
	has(t, "what he reads", got[len(got)-1], "Agenity itself says that. The person waits for what comes of it.")
}

// Agenity ends while the agent works on what came of it. It goes on after that, and what it says then is still hers.
func TestItEndsWhileTheAgentReadsWhatCameOfIt(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	waits := h.calls(o, "c1", func() { h.writes("p-1", tillTheYes) })
	h.once(o, "2 words")
	h.comes("tool c2\nwait 2s\nsay 7", waits)
	until(t, "he works on it", func() bool { return strings.Contains(string(o.sess.RingSnapshot()), "run c2") })
	h.again("killed")
	h.r.KnowPeople(bothPeople)
	o = h.open("bob")
	defer h.tells(o)
	var ends []drive.AnswerData
	until(t, "he has gone on", func() bool {
		ends = nil
		for _, e := range h.events(o) {
			if is := (drive.AnswerData{}); e.Kind == drive.TurnEnded && json.Unmarshal(e.Data, &is) == nil {
				ends = append(ends, is)
			}
		}
		return len(ends) == 3 // hers, the one that was cut off, and the one that goes on
	})
	for _, is := range ends[1:] {
		if len(is.For) != 1 || is.For[0].Talk != "talk-p-1" || is.For[0].Person != "p-1" {
			t.Errorf("one of the two is for %+v", is.For)
		}
	}
}

// In the turn for what came of one call the agent makes another one that needs a yes. She waits for that too.
func TestOneYesAfterTheOther(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	waits := h.calls(o, "c1", func() { h.writes("p-1", tillTheYes) })
	h.once(o, "2 words")
	waits = h.calls(o, "c2", func() { h.comes("tool c2\nwait 1s\nsay 5", waits) })
	h.once(o, "2 words", "5 words")
	h.comes("say 7", waits)
	h.once(o, "2 words", "5 words", "7 words")
	h.belongs(2, "talk-p-1")
}

// Two people have written into the turn that made the call: the answer is for both, and says so.
func TestTwoPeopleWaitForOneYes(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	h.writes("", "say 5\ntool c1\nwait 2s\ntool c2\nwait 2s\nsay 9")
	until(t, "he works", func() bool { return strings.Contains(string(o.sess.RingSnapshot()), "run c1") })
	h.joins(o, h.writes("p-1", "say 7"))
	waits := h.calls(o, "c2", func() {})
	h.isDone(o)
	before := h.chat()
	h.comes("say 11", waits)
	h.once(o, append(before, "For Ada and Grace: 11 words")...)
}

// A turn that nobody of the people has begun: what came of its calls is no message to anybody.
func TestNobodyHearsWhatNobodyAskedFor(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	for i, gives := range []func(does string){
		func(does string) { h.says("lead", "bob", does, false) },
		func(does string) { h.comes(does, nil) },
	} {
		call := fmt.Sprintf("c%d", i+1)
		waits := h.calls(o, call, func() { gives("say 3\ntool " + call + "\nwait 1s\nsay 2") })
		h.isDone(o)
		if len(waits) > 0 {
			t.Errorf("%+v wait for it", waits)
		}
		h.comes("say 7", waits)
		until(t, "he has heard it", func() bool { return len(h.got("bob")) == 2*(i+1) })
		h.isDone(o)
		got := h.got("bob")
		has(t, "what he reads", got[len(got)-1], "Agenity itself says that. Nobody waits for an answer.")
	}
	h.writes("p-1", "say 4")
	h.once(o, "4 words")
	if waits := h.r.WaitersOf(h.as("bob")); len(waits) > 0 { // her turn is over
		t.Errorf("%+v wait for an agent that rests", waits)
	}
}

// Whoever may not read any more what the agent answers, or is gone, gets nothing. What she alone reads stays hers.
func TestOnlyWhoMayReadItHearsIt(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	hers := h.calls(o, "c1", func() { h.writes("p-1", tillTheYes) })
	h.once(o, "2 words")
	his := []a2a.Waiter{{Talk: "talk-", At: time.Now()}}
	ok(t, h.r.Opens(h.as("bob"), []string{"p-1"}))
	h.comes("say 6", his)
	until(t, "he has heard it", func() bool { return len(h.got("bob")) == 2 })
	h.isDone(o)
	h.comes("say 7", append(his, hers...))
	h.once(o, "2 words", "7 words")
	h.belongs(1, "talk-p-1")
	h.mu.Lock()
	if is := h.kept[1].Private; is != a2a.OnlyFor([]string{"p-1"}) {
		t.Errorf("her answer has the mark %q", is)
	}
	h.mu.Unlock()
	h.r.KnowPeople(theyAre{"": "Ada", "p-2": "Mary"})
	h.comes("say 8", hers)
	until(t, "he has heard it", func() bool { return len(h.got("bob")) == 4 })
	h.isDone(o)
	h.chatHas("nobody reads the last one", "2 words", "7 words")
}

// The next one has the place of an agent already, as in the middle of a move, and its program only ends. Nobody tells it anything there any more:
// whoever does hears that, and brings it later.
func TestWhoHasLeftIsToldNothing(t *testing.T) {
	h := newSpokenHouse(t)
	o := h.bob()
	h.r.mu.Lock()
	was := h.r.wantedLocked("bob")
	next := *was
	next.id, next.state = "the-next-one", stateQueued
	delete(h.r.desired, was.id)
	h.r.desired[next.id] = &next
	h.r.mu.Unlock()
	defer func() { // the end of the house finds it by its row, and ends its program
		h.r.mu.Lock()
		defer h.r.mu.Unlock()
		delete(h.r.desired, next.id)
		h.r.desired[was.id] = was
	}()
	for _, from := range []string{"", "operator", "ann"} {
		for _, to := range []string{"bob", o.sess.ID} {
			one := a2a.Message{Role: "user", Kind: "message", From: from, ContextID: to, Parts: []a2a.Part{{Kind: "text", Text: "say 7"}}}
			if _, err := h.d.Deliver(t.Context(), one); !errors.Is(err, ErrBusy) {
				t.Errorf("a message of %q to %s: %v", from, to, err)
			}
		}
	}
	for _, e := range h.events(o) {
		if e.Kind == drive.Told {
			t.Errorf("it is told %q", e.Text)
		}
	}
}

// A message that ends the program each time: who waits for what came of it hears that.
func TestSheHearsThatItWasNotTaken(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	data, _ := json.Marshal(drive.ToldData{From: "daemon", Talk: a2a.AgentAlone, Says: "Your call is over.", For: []drive.ToldData{{From: "operator", Person: "p-1", Talk: "talk-p-1"}}})
	o.reacts(drive.Event{ID: "not.taken:m1", Kind: drive.NotTaken, About: "m1", Text: "My program has ended 3 times when it was given this, so other words can help.", Data: data, At: time.Now()})
	if len(h.kept) != 1 || h.r.forYou.To(h.kept[0].ID) != "talk-p-1" || !strings.HasPrefix(h.kept[0].Body, "[passed] For Grace: I have not answered your message. My program") {
		t.Errorf("Grace reads %+v", h.kept)
	}
}
