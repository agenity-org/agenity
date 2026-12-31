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
	"github.com/agenity-org/agenity/internal/own"
)

// Two people speak with an agent that Agenity talks with. It hears who says what, and what it answers in the chat belongs to the
// one it has heard last. What is typed in its terminal is the message of who typed it, and one that is brought again keeps its writer.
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
	first := writes("", "wait 1s\nsay 1")
	belongs("Ada has written", "talk-", "")
	h.ended(o, first)
	second := writes("p-1", "wait 2s\nsay 1")
	belongs("Grace has written", "talk-p-1", "p-1")
	writes("", "say 1")
	belongs("Ada joins the same turn", "talk-", "")
	h.ended(o, second)
	until(t, "it is done with all three", func() bool { return len(h.got("bob")) >= 3 && !o.works() })
	if d := h.wanted("bob"); !slices.Contains(d.others, "p-1") {
		t.Error("nobody knows that Grace takes part in the project")
	}
	got := h.got("bob")
	has(t, "Ada's message", got[0], "This is Ada,")
	has(t, "Grace's message", got[1], "This is Grace,")

	wrote := func(message string) string {
		t.Helper()
		row, err := h.store.Tasks().Get(t.Context(), message)
		ok(t, err)
		var saved a2a.SavedMessage
		ok(t, json.Unmarshal(row.InputBlob, &saved))
		return saved.Person
	}
	for _, person := range []string{"p-1", ""} {
		before := len(h.got("bob"))
		h.r.PersonSaid(o.sess.ID, person) // as the terminal does it before the key
		_, err := o.sess.Write([]byte("say 1\r"))
		ok(t, err)
		until(t, "it has heard the terminal", func() bool { return len(h.got("bob")) == before+1 })
		message := strings.Fields(h.got("bob")[before])[1]
		if got := wrote(message); got != person {
			t.Errorf("%q has typed, and it is the message of %q", person, got)
		}
		h.ended(o, message)
	}

	again := writes("p-1", "say 1")
	h.ended(o, again)
	ok(t, h.d.Again(again))
	if got := wrote(again); got != "p-1" {
		t.Errorf("a message that is brought again is that of %q, want Grace", got)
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
