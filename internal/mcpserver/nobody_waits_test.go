package mcpserver

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
)

// isAsked says "yes" or "no" under “You are asked” for all projects (docs/adr/0098). It opens the rules when nobody has yet.
func isAsked(t *testing.T, rt *runtime.Runtime, when limits.ID, value int) {
	t.Helper()
	if rt.Rules() == nil {
		store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "agenity.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })
		book, err := rules.Open(t.Context(), store.Rules())
		if err != nil {
			t.Fatal(err)
		}
		rt.KeepRules(book)
	}
	if err := rt.Rules().ChangeLimit(t.Context(), "", "", string(when), value, true); err != nil {
		t.Fatal(err)
	}
}

// An agent that wants a yes or has a question goes on, and the person reads it as its decision. What only their hands can do still waits for them,
// and with "yes" under Limits all of it does.
func TestAnAgentDecidesWhereNobodyIsAsked(t *testing.T) {
	s, rt := newServerWithRuntime(t)
	sends := func(a toPerson) string {
		t.Helper()
		got, no := s.tellsPerson("qa", a)
		if no != nil {
			t.Fatalf("%s: %s", a.Kind, no.Message)
		}
		return fmt.Sprint(got)
	}
	waits := func() (n int) {
		for _, kind := range []foryou.Kind{foryou.Question, foryou.Approval, foryou.Task} {
			n += len(rt.ForYou().Waiting(kind))
		}
		return n
	}
	yes := toPerson{Title: "Send the invitation", Body: "The invitation goes to all customers.", Kind: "approval", Choices: choices{"Yes, send it", "No"}, Facts: facts{{Name: "The way back", Text: "a second letter"}}}
	which := toPerson{Body: "Blue or red?", Kind: "question", Why: "It is their taste", Choices: choices{"Blue", "Red"}}
	hands := toPerson{Body: "Sign the contract.", Kind: "task", Why: "Only they can"}
	for _, a := range []toPerson{yes, which, {Body: "Which way?", Kind: "question"}} {
		if got := sends(a); !strings.Contains(got, "nothing waits") || waits() != 0 {
			t.Fatalf("%s %q waits for the person: %s", a.Kind, a.Body, got)
		}
	}
	sends(toPerson{Title: "Red doors", Body: "All of them are red.", Kind: "decision", Facts: facts{{Name: "The way back", Text: "blue paint"}}})
	made := rt.ForYou().All(func(i foryou.Item) bool { return i.Kind == foryou.Decision })
	for i, want := range []string{
		"I go on with “Yes, send it”: Send the invitation.\n\nThe invitation goes to all customers.\n\nThe way back: a second letter.",
		"I go on with “Blue”: Blue or red?", "I take my own best answer and go on: Which way?", "Red doors.\n\nAll of them are red.\n\nThe way back: blue paint.",
	} {
		if i >= len(made) || made[i].Text != want || made[i].Title != "" {
			t.Errorf("what the person reads on Home and in the chat: %+v, want %q", made, want)
		}
	}
	if got := sends(toPerson{Body: "Shall I go on?"}); !strings.Contains(got, nobodyAsked) || waits() != 0 {
		t.Errorf("a question without a kind: %s", got)
	}
	if sends(hands); waits() != 1 {
		t.Error("what only their hands can do does not wait for them")
	}
	isAsked(t, rt, limits.AgentsAsk, 1)
	sends(yes)
	if sends(which); waits() != 3 {
		t.Errorf("with yes %d wait, want 3", waits())
	}
}
