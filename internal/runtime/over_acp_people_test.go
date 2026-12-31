package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/persistence"
)

// Two people speak with an agent that Agenity talks with. It hears who says what, and what it answers in the chat belongs to the
// one it has heard last. What is typed in its terminal is the message of who typed it, and one that is brought again keeps its writer.
// Who else reads such a message is written down with it: nobody, when it can be the answer to what its writer was asked alone.
func TestASpokenAgentHearsWhoSpeaks(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(theyAre{"": "Ada", "p-1": "Grace"})
	o := h.bob()
	writes := func(person, text string) string {
		task, err := h.d.Deliver(t.Context(), a2a.Message{Role: "user", Kind: "message", From: "operator", Person: person, Talk: "talk-" + person, ContextID: "bob",
			Parts: []a2a.Part{{Kind: "text", Text: text}}})
		ok(t, err)
		return task.ID
	}
	belongs := func(what, message, person string) {
		t.Helper()
		until(t, what+", and what it says belongs to them while they wait for it", func() bool {
			w := h.wanted("bob").wish
			return w.Owes && w.Of == message && w.With == person
		})
	}
	joined := func(message string) { // it can only while the program says something, so each turn below begins with a word
		t.Helper()
		until(t, "the message is in the turn that runs", func() bool {
			all, err := h.store.Conversations().Read(t.Context(), string(o.conv), 0, 100000)
			ok(t, err)
			return slices.ContainsFunc(all, func(e persistence.ConversationEvent) bool { return e.Kind == drive.SteeredNow && e.About == message })
		})
	}
	first := writes("", "wait 1s\nsay 1")
	belongs("Ada has written", "talk-", "")
	h.ended(o, first)
	second := writes("p-1", "say 1\nwait 3s\nsay 1")
	belongs("Grace has written", "talk-p-1", "p-1")
	joined(writes("", "say 1"))
	belongs("Ada joins the same turn", "talk-", "")
	h.ended(o, second)
	fourth := writes("", "say 1\nwait 3s\nsay 1")
	belongs("Ada has written again", "talk-", "")
	joined(writes("p-1", "say 1"))
	belongs("Grace joins the turn of Ada", "talk-p-1", "p-1")
	h.ended(o, fourth)
	until(t, "it is done with all five", func() bool { return len(h.got("bob")) >= 5 && !o.works() })
	if d := h.wanted("bob"); !slices.Contains(d.others, "p-1") {
		t.Error("nobody knows that Grace takes part in the project")
	}
	got := h.got("bob")
	has(t, "Ada's message", got[0], "This is Ada,")
	has(t, "Grace's message", got[1], "This is Grace,")

	wrote := func(message string) (person, private string) {
		t.Helper()
		row, err := h.store.Tasks().Get(t.Context(), message)
		ok(t, err)
		var saved a2a.SavedMessage
		ok(t, json.Unmarshal(row.InputBlob, &saved))
		return saved.Person, saved.Private
	}
	question, _ := h.r.forYou.Ask(foryou.Item{Kind: foryou.Question, ID: "q-1", From: "bob", By: o.by.ID, Team: "crew", Person: "p-1", Text: "Which of the two?", At: time.Now()})
	for _, typed := range []struct{ person, private string }{{"p-1", a2a.AnAnswer}, {"", a2a.ForEverybody}, {"p-1", a2a.ForEverybody}} {
		person := typed.person
		before := len(h.got("bob"))
		h.r.PersonSaid(o.sess.ID, person) // as the terminal does it before the key
		_, err := o.sess.Write([]byte("say 1\r"))
		ok(t, err)
		until(t, "it has heard the terminal", func() bool { return len(h.got("bob")) == before+1 })
		message := strings.Fields(h.got("bob")[before])[1]
		if got, private := wrote(message); got != person || private != typed.private {
			t.Errorf("%q has typed, and it is the message of %q with the mark %q, want %q", person, got, private, typed.private)
		}
		h.ended(o, message)
		if person == "" {
			h.r.forYou.End(question.ID, foryou.Answered, "The first.", time.Now())
		}
	}

	task, err := h.d.Deliver(t.Context(), a2a.Message{Role: "user", Kind: "message", From: "operator", Person: "p-1", Private: a2a.AnAnswer, Talk: "talk", ContextID: "bob",
		Parts: []a2a.Part{{Kind: "text", Text: "say 1"}}})
	ok(t, err)
	h.ended(o, task.ID)
	ok(t, h.d.Again(task.ID))
	if got, private := wrote(task.ID); got != "p-1" || private != a2a.AnAnswer {
		t.Errorf("a message that is brought again is that of %q with the mark %q, want Grace, and that nobody else reads it", got, private)
	}
}

// theyWere are people of whom another one was the first until a moment: "" of before that is "p-0".
type theyWere struct {
	theyAre
	until time.Time
}

func (p theyWere) WhoIs(id string, at time.Time) string {
	if id == "" && !at.IsZero() && at.Before(p.until) {
		return "p-0"
	}
	return id
}

// Somebody else becomes the first person here, and only then Agenity hears that a turn has begun with a message of the one before:
// the message waited, or Agenity was away. What the agent answers goes to who has written.
func TestTheFirstPersonChangesWhileAMessageWaits(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(theyAre{"": "Ada", "p-1": "Grace"})
	o := h.bob()
	task, err := h.d.Deliver(t.Context(), a2a.Message{Role: "user", Kind: "message", From: "operator", Talk: "talk", ContextID: "bob", Parts: []a2a.Part{{Kind: "text", Text: "say 1"}}})
	ok(t, err)
	h.ended(o, task.ID)
	until(t, "Agenity has heard it all", func() bool { return h.wanted("bob").work.Turn.IsZero() && !o.works() })
	h.r.KnowPeople(theyWere{theyAre{"": "Grace", "p-0": "Ada"}, time.Now()})
	all, err := h.store.Conversations().Read(t.Context(), string(o.conv), 0, 100000)
	ok(t, err)
	for _, e := range all {
		if e.Kind == drive.TurnBegan && e.About == task.ID {
			e.At = time.Now()
			o.reacts(drive.Event{Conversation: o.conv, N: e.N, ID: e.ID, At: e.At, Kind: e.Kind, Turn: e.Turn, About: e.About, Data: e.Data})
		}
	}
	if w := h.wanted("bob").wish; w.With != "p-0" || w.Of != "talk" {
		t.Errorf("what it says goes to %q for %q, and Ada has written it", w.With, w.Of)
	}
}

// What a person wants stands beside the answer of a tool and nowhere else: no program that is spoken with calls one to hear a
// message, so the message says to do so, as long as there is something that it has not read. The words themselves are in no file.
func TestASpokenAgentFetchesWhatThePersonWants(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(theyAre{"": "Ada", "p-1": "Grace"})
	secret := filepath.Join(t.TempDir(), "secret")
	ok(t, os.WriteFile(secret, []byte(strings.Repeat("k", 40)), 0o600))
	h.r.KeepOwn(own.Open(h.r.StateDir(), own.Places(h.r.StateDir(), secret)))
	h.r.OnOwn(OwnHooks{Said: func(string) []SaidByPerson {
		return []SaidByPerson{{ID: "m-1", Text: "In all my projects: no chartreuse buttons, please.", At: time.Now()}}
	}})
	o := h.bob()
	hears := func(what, person string, fetches bool) {
		t.Helper()
		before := len(h.got("bob"))
		task, err := h.d.Deliver(t.Context(), a2a.Message{Role: "user", Kind: "message", From: "operator", Person: person, ContextID: "bob",
			Parts: []a2a.Part{{Kind: "text", Text: "say 1"}}})
		ok(t, err)
		h.ended(o, task.ID)
		all := h.got("bob")
		if len(all) != before+1 {
			t.Fatalf("%s: it was told %d messages, want one", what, len(all)-before)
		}
		has(t, what, all[before], "say 1", task.ID)
		if got := strings.Contains(all[before], "call agenity.get_task with taskID="+task.ID); got != fetches {
			t.Errorf("%s: it is told to fetch what the person wants: %v, want %v\n%s", what, got, fetches, all[before])
		}
	}
	hears("nothing is noted", "", false)
	_, err := h.r.Remember(o.by, "no chartreuse buttons")
	ok(t, err)
	hears("something is noted", "", true)
	hears("it has not fetched it", "", true)
	if h.wanted("bob").knows {
		t.Error("it is written down as one that has read what the person wants, and it has only heard that there is something")
	}
	has(t, "beside the answer of its tool", h.r.CardFor(o.by), "no chartreuse buttons")
	hears("it has fetched it", "", false)
	hears("somebody else writes for the first time", "p-1", true)
	has(t, "beside the answer of its tool", h.r.CardFor(o.by), "Somebody else takes part")
	hears("it has fetched that too", "p-1", false)

	all, err := h.store.Conversations().Read(t.Context(), string(o.conv), 0, 100000)
	ok(t, err)
	log, err := json.Marshal(all)
	ok(t, err)
	hasNot(t, "the log of the conversation", string(log), "chartreuse")
	for _, folder := range []string{h.r.StateDir(), h.program} {
		ok(t, filepath.WalkDir(folder, func(path string, f os.DirEntry, err error) error {
			if err != nil || !f.Type().IsRegular() {
				return nil
			}
			if b, _ := os.ReadFile(path); strings.Contains(string(b), "chartreuse") {
				t.Errorf("what the person wants stands in the clear in %s", path)
			}
			return nil
		}))
	}
}
