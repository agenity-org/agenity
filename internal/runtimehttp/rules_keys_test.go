package runtimehttp

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/steps"
)

func (h *stepTwo) keys(token, project string) (is theKeys) {
	h.t.Helper()
	if all := answer(h.t, h.person, token, "GET", keysAt+"?project="+project, "", 200, &is).Body.String(); strings.Contains(all, stepSecret) {
		h.t.Errorf("the key itself is in %s", all)
	}
	return is
}

// On the page Rules a person sees which steps get a key, says which agents may ask for one and whether they are asked before it runs.
// An agent has none of it, and who lets a step loose reads first what it means.
func TestAPersonSaysWhoStartsAStep(t *testing.T) {
	h := theirSteps(t)
	sends := func(token, path string, a map[string]any, code int, into any) {
		t.Helper()
		b, _ := json.Marshal(a)
		answer(t, h.person, token, "POST", path, string(b), code, into)
	}
	starts := func(who string, more ...any) map[string]any {
		return map[string]any{"repo": stepRepo, "name": "publish", "who": who, "known": len(more) > 0}
	}

	for _, project := range []string{"", "shop"} {
		hers, adas := h.keys(h.grace(), project), h.keys(h.ada(), project)
		if len(hers.Steps) != 1 || len(adas.Steps) != 1 {
			t.Fatalf("%q: Grace sees %+v, and Ada %+v", project, hers.Steps, adas.Steps)
		}
		one, same := hers.Steps[0], adas.Steps[0]
		if one.Project != "shop" || !one.Mine || !one.May || one.Asks != "" || !slices.Equal(one.Keys, []string{"Releases"}) || one.Starts != steps.ByRules || !strings.Contains(one.ByRules, "ann") || one.Last != nil {
			t.Errorf("Grace, whose step it is, sees %+v", one)
		}
		if same.Mine || !same.May || same.Asks != "Grace" || !slices.Equal(same.Keys, []string{"TOKEN"}) {
			t.Errorf("Ada sees %+v", same)
		}
		if len(hers.Projects) != 1 || hers.Projects[0].Repo != stepRepo {
			t.Errorf("she can make one in %+v", hers.Projects)
		}
	}

	sum, yes := h.sum(h.grace()), map[string]any{"a_day": 3, "from": 0, "to": 24, "zone": "UTC"}
	stands := map[string]any{"repo": stepRepo, "name": "publish", "sum": sum, "choices": map[string]string{}, "from": yes}
	for _, agent := range []string{"ann", "eve"} {
		answer(t, h.person, h.own[agent], "GET", keysAt, "", 401, nil)
		sends(h.own[agent], stepStarts, starts(steps.ByEvery, "known"), 401, nil)
		sends(h.own[agent], stepStands, stands, 401, nil)
	}

	var no struct{ Error, Loose string }
	sends(h.grace(), stepStarts, starts(steps.ByEvery), 409, &no)
	if !strings.Contains(no.Error, "Every agent of the project") || !strings.Contains(no.Error, "You are asked before each run") {
		t.Errorf("she reads %q", no.Error)
	}
	if is := h.keys(h.grace(), "shop").Steps[0]; is.Starts != steps.ByRules {
		t.Errorf("nobody has said yes, and it is %q", is.Starts)
	}
	sends(h.grace(), stepStarts, starts(steps.ByEvery, "known"), 200, nil)
	sends(h.grace(), stepStarts, starts(steps.ByLead), 200, nil)
	sends(h.grace(), stepStarts, starts(steps.ByPerson), 200, nil)
	sends(h.grace(), "/api/v1/steps/allow", map[string]any{"repo": stepRepo, "name": "publish", "never": false}, 409, nil)
	sends(h.grace(), stepStarts, starts(steps.ByLead), 409, nil)
	sends(h.grace(), stepStarts, starts(steps.ByLead, "known"), 200, nil)
	sends(h.grace(), stepStarts, starts("anybody"), 409, nil)
	if is := h.keys(h.ada(), "shop").Steps[0]; is.Starts != steps.ByLead {
		t.Errorf("for Ada it is %q", is.Starts)
	}

	// Only whoever has accepted it says yes from now on, and for what they have read.
	sends(h.ada(), stepStands, stands, 409, nil)
	stands["sum"] = "another"
	sends(h.grace(), stepStands, stands, 409, nil)
	stands["sum"] = sum
	sends(h.grace(), stepStands, stands, 200, nil)
	if is := h.keys(h.grace(), "shop").Steps[0]; len(is.Standing) != 1 || is.Standing[0].ADay != 3 {
		t.Errorf("her yes: %+v", is.Standing)
	}
	sends(h.grace(), stepStarts, starts(steps.ByEvery), 409, &no)
	if !strings.Contains(no.Error, "nobody is asked") {
		t.Errorf("with a yes from now on she reads %q", no.Error)
	}
	r, err := h.all.Ask(t.Context(), steps.Wish{Repo: stepRepo, Step: "publish", Values: map[string]string{"APP_VERSION": "1.4.2"}, Agent: "ann"})
	h.works("a run", err)
	h.is(r.ID, steps.Done)
	if is := h.keys(h.grace(), "").Steps[0]; is.Last == nil || is.Last.State != steps.Done {
		t.Errorf("it has run: %+v", is.Last)
	}

	h.works("a proposal", h.all.Propose(steps.Step{Repo: stepRepo, Name: "roll-back", Does: "Goes back.", Program: steps.Program{Text: "echo 1"}, Minutes: 5}, "ann", "We need it."))
	if is := h.keys(h.grace(), "shop").Proposals; len(is) != 1 || is[0].Name != "roll-back" || is[0].Agent != "ann" {
		t.Errorf("what an agent proposes: %+v", is)
	}
	if is := h.rt.ForYou().Waiting(foryou.Task); len(is) != 1 || is[0].Title != "Read the step roll-back and give it its key" || is[0].From != "ann" || is[0].Team != "shop" {
		t.Errorf("the person hears of it: %+v", is)
	}
	h.works("nobody wants it", h.all.Drop(stepRepo, "roll-back", true))
	if is := h.rt.ForYou().Waiting(foryou.Task); len(is) != 0 {
		t.Errorf("it waits all the same: %+v", is)
	}
	answer(t, h.person, h.grace(), "GET", keysAt+"?project=crew", "", 404, nil) // she is not in that one
}

// sum is that of the step as the page shows it to this person.
func (h *stepTwo) sum(token string) string {
	h.t.Helper()
	var is struct{ Sums map[string]string }
	answer(h.t, h.person, token, "GET", fmt.Sprintf("/api/v1/steps?repo=%s", stepRepo), "", 200, &is)
	return is.Sums["publish"]
}
