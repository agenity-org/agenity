package runtime

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/persistence"
)

// Whoever was started without a map gets none after a restart either, also when an earlier version has saved that.
func TestAnAgentWithoutAMapStaysWithoutOne(t *testing.T) {
	for _, spec := range []string{`{"agent":"claude","team":"shop","no_map":true}`, `{"agent":"claude","team":"shop","no_graphify":true}`, `{"agent":"claude","team":"shop"}`} {
		d, err := desiredOf(&persistence.DesiredAgent{Name: "anna", Spec: json.RawMessage(spec)})
		if err != nil {
			t.Fatal(err)
		}
		if want := spec != `{"agent":"claude","team":"shop"}`; d.spec.NoMap != want {
			t.Errorf("%s: without a map %v, want %v", spec, d.spec.NoMap, want)
		}
	}
}

// Who draws the map is chosen for all projects, and for one of them otherwise.
func TestWhoDrawsTheMap(t *testing.T) {
	r, _ := bareRuntime(t)
	book := ruled(t, r)
	chooses := func(project, connector string) {
		t.Helper()
		if err := book.LetDo(t.Context(), "anna", project, connectors.Map, connector); err != nil {
			t.Fatal(err)
		}
	}
	says := func(project string) string {
		tool, err := r.MapTool(project)
		if err != nil {
			return err.Error()
		}
		return tool.ID
	}
	first, err := connectors.Here.Mapper("")
	usual := first.ID
	if err != nil {
		usual = err.Error() // the image has none
	}
	if got := says("shop"); got != usual {
		t.Errorf("without a choice: %q", got)
	}
	chooses("", builtin.Nobody)
	if got := says("shop"); got != "it is switched off" {
		t.Errorf("off for all: %q", got)
	}
	if first.ID != "" {
		chooses("shop", first.ID)
		if got := []string{says("shop"), says("garden")}; !slices.Equal(got, []string{first.ID, "it is switched off"}) {
			t.Errorf("on for one: %q", got)
		}
		if err := book.ConnectorGone(t.Context(), first.ID); err != nil {
			t.Fatal(err)
		}
		if got := []string{says("shop"), says("garden")}; !slices.Equal(got, []string{"what was chosen for it is not there any more", "it is switched off"}) {
			t.Errorf("after it is gone: %q", got)
		}
	}
	chooses("shop", "")
	if got := says("shop"); got != "it is switched off" {
		t.Errorf("without a choice of its own: %q", got)
	}
}
