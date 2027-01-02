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
	all := connectorJobs([]memory.HomeState{store}, func(string) map[string]string { return map[string]string{"": "dale"} })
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
		for i, part := range connectors.PartsOf(one.ID) {
			if len(one.Parts) != len(connectors.PartsOf(one.ID)) || one.Parts[i].ID != part || one.Parts[i].Now[""] != "dale" || one.called == "" {
				t.Errorf("the parts of the job %s: %+v, and it is called %q", one.ID, one.Parts, one.called)
				break
			}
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
	silent := func(stores ...memory.HomeState) (says []string) {
		for _, one := range connectorJobs(stores, nil) {
			if one.Why != "" {
				says = append(says, one.ID+": "+one.Why)
			}
		}
		return says
	}
	if got := silent(store); len(got) != 0 {
		t.Errorf("with a store that answers: %q", got)
	}
	store.State = memory.Quiet
	wrong := memory.HomeState{Name: "Another", For: memory.Relations, State: memory.Quiet, Why: "The address of Another is missing."}
	if got := silent(store, wrong); !slices.Equal(got, []string{"meaning: A store does not answer.", "relations: The address of Another is missing."}) {
		t.Errorf("with two that do not: %q", got)
	}
	for _, one := range all {
		if one.Of != "" && !slices.ContainsFunc(all, func(j job) bool { return j.ID == one.Of && j.Of == "" }) {
			t.Errorf("the job %s is a part of %s, which has no line", one.ID, one.Of)
		}
	}
}
