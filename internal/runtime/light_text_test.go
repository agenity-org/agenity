package runtime

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/texts"
)

// What Agenity tells an agent goes with each of its steps, so it has a size (docs/adr/0093). Whoever needs more room for a new rule says
// another one in fewer words, or has measured what the longer text brings.
func TestTheTextOfAgenityHasASize(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	if _, _, err := r.SpawnFor(lead, SpawnSpec{Name: "back", Team: "x", AgentSlug: "coder", Carries: []string{"backend-developer"}, StatSheet: AgentStatSheet{ModelTier: "house/small"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("back") })
	for name, most := range map[string]int{"lead": 15700, "back": 6900} {
		spec := r.asItIs(SpawnSpec{Name: name, AgentSlug: "coder"})
		text := renderFlavorBriefing(spec, []PeerBrief{{Name: "other", Role: "worker", AgentSlug: "coder"}}, renderTeamCanon("x", "hub", nil), false)
		n := len([]rune(text))
		if t.Logf("%s reads %d letters", name, n); n > most {
			t.Errorf("%s reads %d letters of Agenity at each step, and %d are the most:\n%s", name, n, most, text)
		}
		for _, twice := range []string{"How to coordinate within this team", "name: token-economy", "description:"} {
			if strings.Contains(text, twice) {
				t.Errorf("%s reads %q, which stands there in other words already", name, twice)
			}
		}
	}
	if own := personsCanon("We ship on Fridays."); !strings.Contains(own, "We ship on Fridays.") {
		t.Errorf("what a person has written for the project is %q", own)
	}
	for _, id := range []texts.ID{texts.Everybody, texts.Lead, texts.LeadAsks} {
		if n, most := len([]rune(id.Shipped())), map[bool]int{true: 2400, false: 6400}[id == texts.Everybody]; n > most {
			t.Errorf("the text %s has %d letters, and %d are the most", id, n, most)
		}
	}
}
