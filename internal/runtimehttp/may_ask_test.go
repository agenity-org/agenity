package runtimehttp

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
)

// goesOn keeps what Agenity says to agents that would wait.
func (h *talkers) goesOn() (told func() []string) {
	var all []string
	h.rt.KeepWork(runtime.WorkHooks{Tell: func(name, text string) error {
		all = append(all, name+": "+text)
		return nil
	}})
	return func() []string { return slices.Clone(all) }
}

// Where nobody is asked, what came before that ends with one line, and the agent that waited for it goes on. What only the hands of the person can
// do stays. So it is with words that end with a question: they are no question of the Inbox, and the agent is told once that nobody answers.
func TestWhatWaitedGoesOnWhereNobodyIsAsked(t *testing.T) {
	h := aTeam(t)
	told := h.goesOn()
	h.tells("ann", "question", "Blue or red?", "why=It is their taste.", "choices=Blue|Red")
	h.tells("ann", "task", "Sign the contract.", "why=Only they can.")
	h.person.endsWhatIsOver(t.Context())
	if len(told()) != 0 || len(h.rt.ForYou().Waiting(foryou.Question)) != 1 {
		t.Fatalf("with yes: %q", told())
	}
	limitIs(t, h.rt, limits.AgentsAsk, 0)
	h.person.endsWhatIsOver(t.Context())
	h.person.endsWhatIsOver(t.Context())
	if got := told(); len(got) != 1 || !strings.HasPrefix(got[0], "ann: ") || !strings.Contains(got[0], "“Blue or red?”") || !strings.Contains(got[0], "go on") {
		t.Errorf("who waited hears %q", got)
	}
	if open := h.rt.ForYou().All(func(i foryou.Item) bool { return i.Open() }); len(open) != 1 || open[0].Kind != foryou.Task {
		t.Errorf("the question of before waits, or the task does not: %+v", open)
	}
	over, _ := h.lies("?show=done")
	if !slices.ContainsFunc(over, func(line string) bool { return strings.Contains(line, "Blue or red?") }) {
		t.Errorf("nobody can read what it was: %q", over)
	}

	h.says("POST", "/ann/messages", map[string]any{"body": "Make it."}, 201, nil)
	h.turn("ann", "I have two ways. Which one do you want?")
	h.turn("ann", "Again: which one do you want?")
	if got := told(); len(got) != 2 || !strings.HasPrefix(got[1], "ann: ") || len(h.rt.ForYou().Waiting(foryou.Question)) != 0 {
		t.Errorf("after words that end with a question: %q", got)
	}
}

// Whether a ticket works is looked at by a helper where nobody else is there and nobody is asked. Two that were asked in vain are enough: then the
// person, the lead and the ticket say once that nobody has looked, and nothing waits for it.
func TestAHelperLooksWhereNobodyIsAsked(t *testing.T) {
	h := waitsForProof(t, "bob")
	n := h.built("bob", "The door", "a person walks through")
	h.letsItPass(n)
	h.round(0)
	h.wants("with yes", fmt.Sprint("#", n))

	limitIs(t, h.rt, limits.ProofAsk, 0)
	look := fmt.Sprintf("qa-engineer: Look whether ticket #%d “The door” works.", n)
	for _, when := range []string{"what was asked before", "when that one is gone"} {
		h.round(0)
		h.wants(when, "", look)
		h.round(0)
		h.wants("while it can look", "")
		if said, no := h.call("ann", "stop_session", map[string]any{"name": "qa-engineer"}); no {
			t.Fatal(said)
		}
	}
	h.round(0)
	h.wants("after two", "", fmt.Sprintf("ann: Nobody has looked whether ticket #%d", n))
	h.round(time.Hour)
	h.wants("and never again", "")
	news := h.rt.ForYou().All(func(i foryou.Item) bool { return i.Kind == foryou.News && i.Ticket == n })
	if len(news) != 1 || !strings.Contains(news[0].Text, "What builds on it goes on") {
		t.Errorf("the person reads %+v", news)
	}
}

// Who is in the conversation with an agent is asked there, as in every conversation. When they leave it without an answer, it goes on.
func TestAQuestionInTheConversationWhereNobodyIsAsked(t *testing.T) {
	h := aTeam(t)
	told := h.goesOn()
	limitIs(t, h.rt, limits.AgentsAsk, 0)
	h.here("ann")
	h.tells("ann", "question", "Blue or red?", "why=It is their taste.", "choices=Blue|Red")
	h.person.endsWhatIsOver(t.Context())
	if len(told()) != 0 || len(h.rt.ForYou().Waiting(foryou.Question)) != 1 {
		t.Fatalf("they are in the conversation: %q", told())
	}
	h.here("")
	h.person.endsWhatIsOver(t.Context())
	if got := told(); len(got) != 1 || len(h.rt.ForYou().Waiting(foryou.Question)) != 0 {
		t.Errorf("they have left: %q", got)
	}
}
