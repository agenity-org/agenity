package equivalence

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

func automations(t *testing.T, r persistence.AutomationRepository) {
	ctx := context.Background()
	at := time.Date(2027, 1, 10, 16, 0, 0, 123456000, time.UTC)
	of := func(id string) persistence.AutomationRow {
		return persistence.AutomationRow{ID: id, Project: "https://git.example.org/shop", Body: []byte(`{"name": "` + id + `"}`)}
	}
	run := func(id, automation, cause, state string, at time.Time) persistence.AutomationRunRow {
		return persistence.AutomationRunRow{ID: id, Automation: automation, Cause: cause, State: state, At: at, Body: []byte(`{"why": "x"}`)}
	}
	change := func(c persistence.AutomationChange) {
		t.Helper()
		if err := r.Change(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	ids := func(q persistence.AutomationRunQuery) (ids []string) {
		t.Helper()
		all, err := r.Runs(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, one := range all {
			ids = append(ids, one.ID)
		}
		return ids
	}
	change(persistence.AutomationChange{
		Automations: []persistence.AutomationRow{of("b"), of("a")},
		Runs: []persistence.AutomationRunRow{run("1", "a", "clock 1", "done", at), run("3", "a", "clock 3", "waits", at.Add(2*time.Hour)),
			run("2", "a", "clock 2", "runs", at.Add(time.Hour).In(time.FixedZone("", 4*3600))), run("4", "b", "clock 1", "waits", at)},
	})
	all, err := r.Automations(ctx)
	if err != nil || len(all) != 2 || !reflect.DeepEqual(all[0], of("a")) {
		t.Fatalf("the automations: %+v, %v", all, err)
	}
	if got := ids(persistence.AutomationRunQuery{Automation: "a"}); !reflect.DeepEqual(got, []string{"3", "2", "1"}) {
		t.Errorf("the runs of one, the newest first: %v", got)
	}
	if got := ids(persistence.AutomationRunQuery{Automation: "a", Limit: 1}); !reflect.DeepEqual(got, []string{"3"}) {
		t.Errorf("only the newest one: %v", got)
	}
	if got := ids(persistence.AutomationRunQuery{States: []string{"waits", "runs"}}); !reflect.DeepEqual(got, []string{"3", "2", "4"}) {
		t.Errorf("those that are not over, of all: %v", got)
	}
	if got := ids(persistence.AutomationRunQuery{Automation: "a", Causes: []string{"clock 2", "clock 9"}}); !reflect.DeepEqual(got, []string{"2"}) {
		t.Errorf("by its cause: %v", got)
	}
	first, _ := r.Runs(ctx, persistence.AutomationRunQuery{Automation: "a", Causes: []string{"clock 1"}})
	if len(first) != 1 || !reflect.DeepEqual(first[0], run("1", "a", "clock 1", "done", at)) {
		t.Errorf("a run that comes back: %+v", first)
	}

	// A cause counts once, and then nothing of the step is written.
	twice := of("a")
	twice.Body = []byte(`{"name": "new"}`)
	if r.Change(ctx, persistence.AutomationChange{Automations: []persistence.AutomationRow{twice}, Runs: []persistence.AutomationRunRow{run("5", "a", "clock 2", "waits", at)}}) == nil {
		t.Error("the same cause starts a second run")
	}
	if all, _ = r.Automations(ctx); string(all[0].Body) != string(of("a").Body) {
		t.Errorf("a part of a step that failed is there: %s", all[0].Body)
	}

	done := run("3", "a", "clock 3", "done", at)
	done.Body = []byte(`{"why": "y"}`)
	change(persistence.AutomationChange{Runs: []persistence.AutomationRunRow{done}, Forget: []string{"1"}})
	if got := ids(persistence.AutomationRunQuery{Automation: "a", States: []string{"done"}}); !reflect.DeepEqual(got, []string{"3"}) {
		t.Errorf("after one is over and one is forgotten: %v", got)
	}
	change(persistence.AutomationChange{Remove: []string{"a"}})
	if got := ids(persistence.AutomationRunQuery{}); !reflect.DeepEqual(got, []string{"4"}) {
		t.Errorf("after one automation was removed: %v", got)
	}
	if r.Change(ctx, persistence.AutomationChange{Runs: []persistence.AutomationRunRow{done}}) == nil {
		t.Error("a run stays of an automation that is gone")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if r.Change(canceled, persistence.AutomationChange{Remove: []string{"b"}}) == nil {
		t.Error("nothing was removed, and nobody says so")
	}
}
