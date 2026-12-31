package cmd

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// A run that is over is in the history as an agent that has ended, once, and its page has what it did, called and made.
func TestARunOfAnAutomationIsInTheHistory(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rt, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	at := time.Date(2027, 1, 10, 7, 30, 0, 0, time.UTC)
	a := automations.Automation{ID: "a1", Name: "Morning look", Project: "https://git.example.org/crew/shop", Owner: "grace", Does: "Look whether the search works.", When: automations.When{Event: "round.red"}}
	run := automations.Run{ID: "1", Automation: "a1", State: automations.Done, Began: at, Ended: at.Add(time.Minute), On: "Claude Code with a model", Tokens: 1500,
		Steps: []automations.Step{{At: at.Add(time.Second), What: "search “cakes”"}}, Result: &automations.Result{Kind: automations.Ticket, Title: "The search is broken", Text: "Since yesterday.", Ticket: 7}}
	keepsRun(rt, a, run) // nobody keeps a history yet, and nothing breaks
	if err := rt.KeepHistory(history.Book{Store: store.History()}); err != nil {
		t.Fatal(err)
	}
	keepsRun(rt, a, run)
	keepsRun(rt, a, run) // it is written again when somebody has read its result
	run.ID, run.State, run.Result, run.Says, run.Steps = "2", automations.Stopped, nil, "Grace has stopped it.", nil
	a.When = automations.When{Clock: &automations.Clock{At: "08:00"}}
	keepsRun(rt, a, run)
	rt.RecordsWritten()

	all, _, err := rt.Book().Find(t.Context(), history.Ask{Kinds: []string{history.Event}})
	if err != nil || len(all) != 1 {
		t.Fatalf("on an event there were %d, %v", len(all), err)
	}
	is, talk, err := rt.PastOf(t.Context(), all[0].ID)
	if err != nil || is.Name != "Morning look" || is.Person != "grace" || is.Of != "a1" || is.How != history.Done || is.Tokens != 1500 || is.ProgramName != "Claude Code with a model" || is.Says != "Since yesterday." || is.Made != 1 || !is.Ended.Equal(run.Ended) {
		t.Errorf("it is %+v, %v", is, err)
	}
	if s := talk.Steps; len(s) != 4 || s[0].Title != "Look whether the search works." || s[2].Ticket != 7 {
		t.Errorf("its steps are %+v", s)
	}
	all, _, err = rt.Book().Find(t.Context(), history.Ask{Kinds: []string{history.Scheduled}})
	if err != nil || len(all) != 1 || all[0].How != history.Halted || all[0].Says != "Grace has stopped it." {
		t.Errorf("by the clock there were %+v, %v", all, err)
	}
}
