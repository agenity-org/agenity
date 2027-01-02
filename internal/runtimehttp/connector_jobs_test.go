package runtimehttp

import (
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/memory"
)

// Each kind of service has its job, so none is without a line on the page. A job that nobody can change says what does it.
func TestEachKindOfConnectorHasItsJob(t *testing.T) {
	store := memory.HomeState{Name: "A store", For: memory.Meaning, State: memory.Connected}
	all := connectorJobs([]memory.HomeState{{Name: "Of something else", For: memory.Relations, State: memory.Connected}, store}, func(string) map[string]string { return map[string]string{"": "dale"} })
	ids, kinds := []string{}, []string{}
	for _, k := range connectors.Kinds {
		kinds = append(kinds, k.ID)
	}
	for _, one := range all {
		if slices.Contains(ids, one.ID) {
			t.Errorf("the job %s is there twice", one.ID)
		}
		ids = append(ids, one.ID)
		isKind := slices.Contains(kinds, one.ID)
		if one.Fixed == (isKind || len(one.By) == 0) {
			t.Errorf("the job %s is fixed (%v), a kind (%v), and done by %q", one.ID, one.Fixed, isKind, one.By)
		}
		if is := connectors.OneDoes(one.ID); is != (one.Now[""] == "dale") || is && one.called == "" {
			t.Errorf("one tool at a time does the job %s (%v), and it says %v and is called %q", one.ID, is, one.Now, one.called)
		}
	}
	for _, k := range kinds {
		if !slices.Contains(ids, k) {
			t.Errorf("the kind %s has no job", k)
		}
	}
	by := func(stores ...memory.HomeState) []string {
		all := connectorJobs(stores, nil)
		return all[slices.IndexFunc(all, func(j job) bool { return j.ID == "meaning" })].By
	}
	if got := by(store); !slices.Equal(got, []string{"A store"}) {
		t.Errorf("with a store the meaning is found by %q", got)
	}
	store.State = memory.Quiet
	if got := by(store); len(got) != 0 {
		t.Errorf("with a store that is silent the meaning is found by %q", got)
	}
}
