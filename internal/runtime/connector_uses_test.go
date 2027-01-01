package runtime

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/register"
)

// Before the connector of its models goes, an agent finishes its step and goes on with the next one of the same kind, which a
// person could read before. An agent that works in a place of it holds the place.
func TestWhatWorkedWithAConnectorGoesOn(t *testing.T) {
	h := newShiftHouse(t)
	h.connects()
	glm := onto("opencode", "glm-plan/glm-5.4", "glm")
	h.continues("helper", glm)
	h.goesOn("helper", glm)
	h.told("helper", true)
	h.answered("helper")
	h.look(61 * time.Second) // who has just begun does not change again at once

	p, is := register.Current().Provider("glm-plan")
	if !is {
		t.Fatal("there is no provider glm-plan")
	}
	gives := register.Entries{Providers: []register.Provider{p}}
	uses := h.r.UsesOf(gives)
	if len(uses) != 1 || uses[0].What != "helper" || uses[0].Agent() != "helper" || uses[0].Kind != connectors.Models || uses[0].Next == "" || strings.Contains(uses[0].Next, "GLM") || uses[0].Holds {
		t.Fatalf("with these models works %+v", uses)
	}
	next := uses[0].onto
	waits, err := h.r.GoOnWithout(t.Context(), gives)
	if err != nil || !slices.Equal(waits, []string{"helper"}) {
		t.Fatalf("it waits for %v, %v", waits, err)
	}
	h.goesOn("helper", next)
	if uses := h.r.UsesOf(gives); len(uses) != 0 {
		t.Errorf("after it %+v still works with it", uses)
	}

	h.r.mu.Lock()
	h.r.wantedLocked("helper").spec.Where = "hills"
	h.r.mu.Unlock()
	place := register.Entries{Places: []register.Place{{ID: "hills", Name: "Hills"}}}
	if uses := h.r.UsesOf(place); len(uses) != 1 || !uses[0].Holds {
		t.Errorf("in this place works %+v", uses)
	}
	if _, err := h.r.GoOnWithout(t.Context(), place); err == nil || !strings.Contains(err.Error(), "helper works there now") {
		t.Errorf("a place goes while somebody works there: %v", err)
	}
}
