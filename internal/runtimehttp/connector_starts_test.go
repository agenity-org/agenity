package runtimehttp

import (
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Who may change this Agenity chooses what starts the agents on its computer, for every project at once (docs/adr/0105).
func TestWhoStartsTheAgentsOnThisComputer(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	h, _ := connecting(t)
	h.keepsHistory()
	h.begins("shop", "ann", "Sell starfish")
	book, err := rules.Open(t.Context(), h.store.Rules())
	h.works("the rules", err)
	h.rt.KeepRules(book)
	one := places.Engines()[0]

	is := func() (is runtime.StartsHere) {
		t.Helper()
		answer(t, h.person, h.ada(), "GET", "/api/v1/connectors/jobs/place", "", 200, &is)
		return is
	}
	sets := func(token, body string, code int) {
		t.Helper()
		answer(t, h.person, token, "PUT", "/api/v1/connectors/jobs/place", body, code, nil)
	}
	first := is()
	if first.Chosen != "" || len(first.Can) != len(places.Engines()) || !slices.ContainsFunc(first.Can, func(c runtime.CouldStart) bool { return c.ID == one.ID && c.Name == one.Name }) {
		t.Fatalf("before anybody has chosen: %+v", first)
	}
	sets(h.grace(), `{"by":"`+one.ID+`"}`, 403)
	sets(h.ada(), `{"by":"`+one.ID+`","project":"shop"}`, 422)
	sets(h.ada(), `{"by":"nothing-like-it"}`, 404)
	for _, it := range connectors.Here.CanDo(connectors.Place) {
		if places.IsCluster(it.ID) { // a place, and nothing that starts containers on a computer
			sets(h.ada(), `{"by":"`+it.ID+`"}`, 404)
		}
	}
	if now := is().Chosen; now != "" {
		t.Errorf("what was refused is chosen: %q", now)
	}

	sets(h.ada(), `{"by":"`+one.ID+`"}`, 200)
	if now := is().Chosen; now != one.ID {
		t.Errorf("chosen is %q", now)
	}
	if said := strings.Join(h.recordsFor(h.ada(), ""), "\n"); !strings.Contains(said, "has given the agents on this computer to "+one.Name) {
		t.Errorf("the record says:\n%s", said)
	}
	sets(h.ada(), `{"by":""}`, 200)
	if now := is().Chosen; now != "" {
		t.Errorf("after the choice was taken back it is %q", now)
	}
}
