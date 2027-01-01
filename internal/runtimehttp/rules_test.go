package runtimehttp

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/rules"
)

func (h *twoPeople) whoDoes(token, project string) (is whoDoesWhat) {
	h.t.Helper()
	answer(h.t, h.person, token, "GET", whoDoesWhatAt+"?project="+project, "", 200, &is)
	return is
}

func (w whoDoesWhat) cell(t *testing.T, work, who string) ruleCell {
	t.Helper()
	i := slices.IndexFunc(w.Rows, func(r ruleRow) bool { return r.ID == work })
	if i < 0 {
		t.Fatalf("there is no work %s", work)
	}
	return w.Rows[i].Cells[who]
}

func (w whoDoesWhat) id(t *testing.T, name string) string {
	t.Helper()
	i := slices.IndexFunc(w.Columns, func(c ruleColumn) bool { return c.Name == name })
	if i < 0 {
		t.Fatalf("%s is not in the table: %+v", name, w.Columns)
	}
	return w.Columns[i].ID
}

// Who does what is seen by everybody in the project, changed by whoever may change it, and never by an agent. What was changed
// holds at once, goes back, and stands in the records with what it was.
func TestAPersonChangesWhoDoesWhat(t *testing.T) {
	h := theTwo(t, "link")
	h.keepsHistory()
	book, err := rules.Open(t.Context(), h.store.Rules())
	h.works("the rules", err)
	h.rt.KeepRules(book)
	h.begins("shop", "ann", "Sell starfish")
	h.itsOwn("ann")
	h.asked("eve", "shop", "code-reviewer")
	h.itsOwn("eve")
	h.rt.StepsUntilNow(t.Context())
	h.lets("shop", h.graceID, rights.Looks)

	// All see the same, with the agents and their roles. Only who may change it is offered to.
	hers, graces := h.whoDoes(h.ada(), "shop"), h.whoDoes(h.grace(), "shop")
	ann, eve := hers.id(t, "ann"), hers.id(t, "eve")
	if !hers.May || graces.May || len(hers.Columns) != 3 || !hers.Columns[1].Leads || !slices.Equal(hers.Columns[2].Roles, []string{"Code Reviewer"}) || hers.Changed != 0 || len(hers.Rows) != len(rules.Works) {
		t.Errorf("Ada sees %+v, and Grace may %v", hers, graces.May)
	}
	if got := hers.cell(t, rules.MergeIt, ann).Part + " " + hers.cell(t, rules.MergeIt, eve).Part; got != "AR C" {
		t.Errorf("as shipped it is %s", got)
	}

	sends := func(way string, a aboutWho) (string, string) {
		b, _ := json.Marshal(a)
		if way == "back" {
			return "POST " + whoDoesWhatAt + "/back", string(b)
		}
		return "PUT " + whoDoesWhatAt, string(b)
	}
	does := func(token, way string, a aboutWho, code int) (got whoDoesWhat) {
		t.Helper()
		route, body := sends(way, a)
		method, at, _ := strings.Cut(route, " ")
		into := any(&got)
		if code != 200 {
			into = nil
		}
		answer(t, h.person, token, method, at, body, code, into)
		return got
	}
	merges := aboutWho{Project: "shop", Work: rules.MergeIt, Who: eve, Part: rules.Both}

	// An agent changes nothing, with its own credential, in no project and in no way. Nor does somebody who only looks.
	for _, agent := range []string{"ann", "eve"} {
		for _, way := range []string{"give", "back"} {
			does(h.own[agent], way, merges, 401)
			does(h.own[agent], way, aboutWho{Work: rules.MergeIt, Who: "code-reviewer", Part: rules.Both}, 401)
		}
	}
	for _, way := range []string{"give", "back"} {
		does(h.grace(), way, merges, 403)
		does(h.grace(), way, aboutWho{Work: rules.MergeIt, Who: "code-reviewer", Part: rules.Both}, 403)
	}
	if got := h.whoDoes(h.ada(), "shop"); got.Changed != 0 {
		t.Fatalf("something was changed: %+v", got)
	}

	// Ada gives it to eve: one has the last word, and that is eve now.
	got := does(h.ada(), "give", merges, 200)
	if is := got.cell(t, rules.MergeIt, eve); is.Part != rules.Both || is.Base != rules.Asked || !is.Set || is.Was != rules.Asked || is.By != "Ada" || is.At == nil {
		t.Errorf("eve has %+v", is)
	}
	if is := got.cell(t, rules.MergeIt, ann); is.Part != rules.Does || !is.Set || got.Changed != 2 {
		t.Errorf("ann has %+v, and %d are changed", is, got.Changed)
	}
	// Without an heir it cannot be taken away, and what does not go says why.
	does(h.ada(), "give", aboutWho{Project: "shop", Work: rules.MergeIt, Who: eve, Part: rules.Asked}, 409)
	does(h.ada(), "give", aboutWho{Project: "shop", Work: rules.PutLive, Who: eve, Part: rules.Last}, 409)
	does(h.ada(), "give", aboutWho{Project: "shop", Work: "nothing", Who: eve, Part: rules.Does}, 409)
	does(h.ada(), "give", aboutWho{Project: "nowhere", Work: rules.MergeIt, Who: eve, Part: rules.Does}, 404)
	does(h.ada(), "give", aboutWho{Project: "shop", Work: rules.MergeIt, Who: eve, Part: rules.Asked, Last: ann}, 200)
	does(h.ada(), "back", aboutWho{Project: "shop"}, 200)
	if got = h.whoDoes(h.grace(), "shop"); got.Changed != 0 || got.cell(t, rules.MergeIt, ann).Part != rules.Both {
		t.Errorf("it went back, and there is %+v", got)
	}

	// For all projects: the columns are the roles, and the shop follows.
	all := h.whoDoes(h.ada(), "")
	if len(all.Columns) < 12 || all.cell(t, "code", "backend-developer").Part != rules.Does || !all.May || h.whoDoes(h.grace(), "").May {
		t.Errorf("for all projects it is %+v", all)
	}
	does(h.ada(), "give", aboutWho{Work: "holes", Who: "code-reviewer", Part: rules.Does}, 200)
	if got = h.whoDoes(h.ada(), "shop"); got.cell(t, "holes", eve).Part != rules.Does || got.Changed != 0 {
		t.Errorf("the shop did not follow: %+v", got.cell(t, "holes", eve))
	}

	want := []string{
		"Ada has changed who does what: “Look for holes” in all projects for Code Reviewer: from “hears of it after” to “does it”",
		"Ada has set back all of who does what in shop to what it was",
		"Ada has changed who does what: “Merge it” in shop for eve: from “does it and has the last word” to “is asked before”, and the last word goes to ann",
		"Ada has changed who does what: “Merge it” in shop for eve: from “is asked before” to “does it and has the last word”, and the last word goes there from ann",
	}
	if got := h.recordsFor(h.ada(), "?kind="+history.OfSettings); !slices.Equal(got, func() (mine []string) {
		for _, one := range want {
			mine = append(mine, "I (Ada)"+strings.TrimPrefix(one, "Ada"))
		}
		return mine
	}()) {
		t.Errorf("the records say\n%s", strings.Join(got, "\n"))
	}
	for _, line := range h.recordsFor(h.grace(), "?kind="+history.OfSettings) {
		if !strings.Contains(line, "in shop") && !strings.Contains(line, "in all projects") {
			t.Errorf("Grace reads %s", line)
		}
	}
}

// Without the book everything is as shipped, and nothing can be changed.
func TestWithoutTheBookTheRulesAreAsShipped(t *testing.T) {
	h := theTwo(t, "link")
	if got := h.whoDoes(h.ada(), ""); got.May || got.cell(t, rules.MergeIt, "tech-lead").Part != rules.Both {
		t.Errorf("%+v", got)
	}
	answer(t, h.person, h.ada(), "PUT", whoDoesWhatAt, `{"work":"merge","who":"code-reviewer","part":"AR"}`, 503, nil)
}
